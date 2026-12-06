package mailstream

import "time"

// The companion APPEND connection already belongs to this account. One
// independent publisher lets interactive traffic progress during DATA literal
// continuation, rollover and cleanup. Each writer has two bounded tag slots.
func (a *mailAccountState) publishInteractive() {
	// The CONTROL publisher owns both queues. Interactive work always gets
	// the next available dispatch opportunity; feedback waits with at least
	// one tag slot unused and batches only already accepted records.
	var pending []mailWork
	var carry *mailWork
	publish := func(works []mailWork) {
		if err := a.writeInteractiveBatch(works); err != nil && a.ctx.Err() == nil {
			a.failedStage("interactive_append", err)
			// Uncertain attempts retain their durable charge.
			works[0].target.conn.NetConn().Close()
		}
	}
	for {
		select {
		case <-a.ctx.Done():
			return
		case work := <-a.interactive:
			publish([]mailWork{work})
			continue
		default:
		}
		if len(pending) == 0 {
			if carry != nil {
				pending, carry = append(pending, *carry), nil
			} else {
				select {
				case <-a.ctx.Done():
					return
				case work := <-a.interactive:
					publish([]mailWork{work})
					continue
				case work := <-a.feedbackQueue:
					pending = append(pending, work)
				}
			}
		}
		// Never wait for a feedback tag while urgent work could use it.
		p := pending[0].target
		select {
		case <-p.done:
			for _, w := range pending {
				a.dropInteractive(w)
			}
			pending = pending[:0]
			continue
		default:
		}
		if len(p.interactiveTags) >= cap(p.interactiveTags)-1 {
			timer := time.NewTimer(time.Millisecond)
			select {
			case <-a.ctx.Done():
				timer.Stop()
				return
			case work := <-a.interactive:
				timer.Stop()
				publish([]mailWork{work})
			case <-timer.C:
			}
			continue
		}
		// Coalesce a short bounded feedback interval on the independent
		// owner, never on the DATA actor; urgent work preempts this wait.
		// Account-local service determines feedback-only coalescing. Keep
		// an absolute deadline from admission, including waits for spare tags.
		// The urgent queue can still preempt at any point.
		timer := time.NewTimer(feedbackCollectionRemaining(pending[0].queuedAt, time.Now(), a.controlServiceMean.Load()))
		bytes := 6
		for _, w := range pending {
			bytes += 4 + len(w.body)
		}
		_, id, _, _ := parseHeader(pending[0].body)
	collect:
		for len(pending) < 16 && carry == nil {
			select {
			case <-a.ctx.Done():
				timer.Stop()
				return
			case urgent := <-a.interactive:
				timer.Stop()
				publish([]mailWork{urgent})
				break collect
			case w := <-a.feedbackQueue:
				_, nextID, _, err := parseHeader(w.body)
				if err != nil || nextID != id || w.target != p || bytes+4+len(w.body) > maxMailPlain {
					carry = &w
					break collect
				}
				pending = append(pending, w)
				bytes += 4 + len(w.body)
			case <-timer.C:
				break collect
			}
		}
		timer.Stop()
		// Urgent publication may have used the last spare tag. Preserve
		// the immutable accepted batch until one independent slot is free.
		if len(p.interactiveTags) >= cap(p.interactiveTags)-1 {
			continue
		}
		publish(pending)
		pending = pending[:0]
	}
}

// A slow tagged APPEND consumes an expensive publication opportunity.
// A short measured delay can fill more receipt records in that opportunity.
// Never wait more than 8ms from initial admission; no delay for aged work.
func feedbackCollectionRemaining(queued, now time.Time, serviceNS int64) time.Duration {
	delay := max(2*time.Millisecond, min(8*time.Millisecond, time.Duration(serviceNS)/10))
	if queued.IsZero() || queued.After(now) {
		return delay
	}
	return max(0, delay-now.Sub(queued))
}

func (a *mailAccountState) writeInteractive(work mailWork) error {
	return a.writeInteractiveBatch([]mailWork{work})
}

func (a *mailAccountState) writeInteractiveBatch(works []mailWork) error {
	if len(works) == 0 || len(works) > 16 {
		return ErrProtocol
	}
	work := works[0]
	p := work.target
	dequeued := time.Now()
	if !work.queuedAt.IsZero() {
		a.interactiveQueueUS.Store(dequeued.Sub(work.queuedAt).Microseconds())
	}
	p.interactiveMu.Lock()
	defer p.interactiveMu.Unlock()
	select {
	case p.interactiveTags <- struct{}{}:
	case <-p.done:
		for _, w := range works {
			a.dropInteractive(w)
		}
		return nil
	case <-a.ctx.Done():
		for _, w := range works {
			a.dropInteractive(w)
		}
		return nil
	}
	a.interactiveTagUS.Store(time.Since(dequeued).Microseconds())
	inFlight := false
	defer func() {
		if !inFlight {
			<-p.interactiveTags
		}
	}()
	_, id, _, err := parseHeader(work.body)
	if err != nil {
		for _, w := range works {
			a.dropInteractive(w)
		}
		return err
	}
	packets := make([][]byte, 0, len(works))
	charge := 0
	for _, w := range works {
		_, packetID, _, parseErr := parseHeader(w.body)
		if parseErr != nil || packetID != id || w.target != p {
			for _, unsent := range works {
				a.dropInteractive(unsent)
			}
			return ErrProtocol
		}
		packets = append(packets, w.body)
		charge += w.charge
	}
	body := work.body
	if len(packets) > 1 {
		body = packMail(packets)
	}
	encoded := encodeMail(body)
	a.mu.Lock()
	a.queuedBytes -= charge
	if a.id != id || a.controlWriter != p || a.parking.Load() || a.ctx.Err() != nil {
		a.controlQueued -= len(works)
		a.mu.Unlock()
		return nil
	}
	select {
	case <-p.done:
		a.controlQueued -= len(works)
		a.mu.Unlock()
		return nil
	default:
	}
	a.reserveControlPublicationLocked(len(works))
	err = a.chargeLocked(len(encoded))
	a.mu.Unlock()
	if err != nil {
		return err
	}
	for _, packet := range packets {
		a.link.note("append", a.config.ID, packet, 0, true)
	}
	started := time.Now()
	cmd, err := p.startAppend(a.link.controlFolder(true), encoded)
	if err != nil {
		return err
	}
	// Once the literal is written, the next small request can be submitted
	// without waiting a provider round trip for this command's tagged result.
	p.interactiveWait.Add(1)
	inFlight = true
	go func() {
		defer p.interactiveWait.Done()
		defer func() { <-p.interactiveTags }()
		result, err := cmd.Wait()
		if err != nil {
			select {
			case <-p.done:
				return
			default:
			}
			if a.ctx.Err() == nil {
				a.failedStage("interactive_append", err)
				p.conn.NetConn().Close()
			}
			return
		}
		a.interactiveAppendUS.Store(time.Since(started).Microseconds())
		a.observeControlPublication(time.Since(started))
		a.controlAppended(result, len(encoded))
		a.appendCompleted(true, len(encoded), started)
		for _, packet := range packets {
			a.upBytes.Add(uint64(len(packet)))
		}
	}()
	return nil
}

func (a *mailAccountState) dropInteractive(work mailWork) {
	a.mu.Lock()
	a.controlQueued--
	a.queuedBytes -= work.charge
	a.mu.Unlock()
}

func (p *mailPipe) closeInteractiveWriter() {
	p.close()
	p.interactiveMu.Lock()
	p.interactiveWait.Wait()
	p.interactiveMu.Unlock()
}
