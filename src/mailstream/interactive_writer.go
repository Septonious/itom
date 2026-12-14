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
	var urgentCarry *mailWork
	publish := func(works []mailWork, collect func(mailWork) []mailWork) {
		if err := a.publishWithSlot(works, collect); err != nil && a.ctx.Err() == nil {
			a.failedStage("interactive_append", err)
			// Uncertain attempts retain their durable charge.
			works[0].target.conn.NetConn().Close()
		}
	}
	collectUrgent := func(work mailWork) []mailWork {
		// Admission may have seen a busy tag. Re-evaluate the *actual*
		// backlog after winning the slot. Continuous urgent traffic must
		// not require an idle writer before DATA receipts can advance.
		share := work.joinFeedback || a.link.adaptiveAccounts.Load() &&
			(len(pending) > 0 || carry != nil || len(a.feedbackQueue) > 0)
		limit := 16
		if share {
			limit-- // leave room for at least one compatible receipt
		}
		batch, next := collectReadyLimit(work, a.interactive, limit)
		urgentCarry = next
		if share {
			pending, carry = readyFeedback(pending, carry, a.feedbackQueue)
			batch, pending = foldFeedback(batch, pending)
		}
		return batch
	}
	publishUrgent := func(work mailWork) {
		a.waitBurst(work)
		publish([]mailWork{work}, collectUrgent)
	}
	for {
		// A dequeued incompatible item must precede all later urgent work.
		if urgentCarry != nil {
			work := *urgentCarry
			urgentCarry = nil
			publishUrgent(work)
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		case work := <-a.interactive:
			publishUrgent(work)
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
					publishUrgent(work)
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
			select {
			case <-a.ctx.Done():
				return
			case <-p.done:
			case work := <-a.interactive:
				publishUrgent(work)
			case <-p.controlReleased:
			}
			continue
		}
		// Coalesce a short bounded feedback interval on the independent
		// owner, never on the DATA actor; urgent work preempts this wait.
		// An expired timer and a buffered channel are both ready. Drain
		// accepted records first so a zero wait does not randomly turn
		// a full queue into a sequence of one-record publications.
		pending, carry = readyFeedback(pending, carry, a.feedbackQueue)
		timer := time.NewTimer(a.feedbackWait(pending[0], time.Now()))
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
				publishUrgent(urgent)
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
		if len(pending) == 0 || urgentCarry != nil || len(a.interactive) != 0 || len(p.interactiveTags) >= cap(p.interactiveTags)-1 {
			continue
		}
		publish(pending, nil)
		pending = pending[:0]
	}
}

// Coalesce only already queued compatible urgent records; the slow-link deadline
// belongs to the publisher, never this collector. The first incompatible work is held by the sole
// publisher so later records cannot overtake it across a writer/session change.
func collectReadyInteractive(first mailWork, queue <-chan mailWork) ([]mailWork, *mailWork) {
	return collectReadyLimit(first, queue, 16)
}

func collectReadyLimit(first mailWork, queue <-chan mailWork, limit int) ([]mailWork, *mailWork) {
	batch := []mailWork{first}
	_, id, _, err := parseHeader(first.body)
	if err != nil {
		return batch, nil
	}
	bytes := 6 + 4 + len(first.body)
	for len(batch) < limit {
		select {
		case next := <-queue:
			_, nextID, _, parseErr := parseHeader(next.body)
			if parseErr != nil || nextID != id || next.target != first.target || bytes+4+len(next.body) > maxMailPlain {
				return batch, &next
			}
			batch = append(batch, next)
			bytes += 4 + len(next.body)
		default:
			return batch, nil
		}
	}
	return batch, nil
}

func (a *mailAccountState) writeInteractive(work mailWork) error {
	return a.writeInteractiveBatch([]mailWork{work})
}

func (a *mailAccountState) writeInteractiveBatch(works []mailWork) error {
	return a.publishWithSlot(works, nil)
}

// Only the CONTROL owner can collect. A blocked publisher keeps the head
// record and takes compatible successors once the slot becomes usable.
// Slow serial publishers keep the next literal open for coalescing.
func (a *mailAccountState) publishWithSlot(works []mailWork, collect func(mailWork) []mailWork) error {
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
	// A second literal sent to a serial provider cannot become visible
	// earlier than the first. Keep it collectable until the first tag
	// arrives, bounded by eight normal service turns and at most one second.
	if collect != nil && len(p.interactiveTags) > 0 && p.controlStarted.Load() > 0 {
		p.waitControlTurn(a, dequeued)
	}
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
	if collect != nil {
		works = collect(work)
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
	obs := a.fieldAppend(p, true, started, work.queuedAt, len(encoded))
	cmd, err := p.startAppend(a.link.controlFolder(true), encoded)
	obs.row()
	if err != nil {
		obs.finish(err)
		return err
	}
	// Measure the oldest included receipt, including time held outside
	// the channel. Queue lengths alone miss a publisher waiting for a tag.
	for i, w := range works {
		if w.feedback && !w.queuedAt.IsZero() {
			wait := max(0, started.Sub(w.queuedAt).Microseconds())
			a.feedbackWaitUS.Store(wait)
			if old := a.feedbackPeakUS.Load(); wait > old {
				a.feedbackPeakUS.Store(wait)
			}
			if i > 0 {
				a.feedbackShared.Add(uint64(len(works) - i))
			}
			break
		}
	}
	p.interactiveWait.Add(1)
	inFlight = true
	p.controlStarted.Store(started.UnixNano())
	go func() {
		defer p.interactiveWait.Done()
		defer p.releaseControlTag()
		result, err := cmd.Wait()
		obs.finish(err)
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
		p.interactiveAckAt.Store(time.Now().UnixNano())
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

// Caller holds the account mutex. These are placement hints only. Ordinary
// admission still checks grant, debt, generation and queue reservations.
func (a *mailAccountState) preferredControlWriterLocked(empty bool) bool {
	p := a.controlWriter
	if empty && (a.controlQueued > 0 || p.actorControlActive.Load() != 0 || len(a.feedbackQueue) != 0 || a.reclaiming.Load()) {
		return false
	}
	if !empty && len(p.interactiveTags) > 0 && a.link != nil && a.link.adaptiveAccounts.Load() {
		now := time.Now()
		if a.canJoinTurnLocked(p, now) {
			return true
		}
		if service := time.Duration(a.controlServiceMean.Load()); service >= 60*time.Millisecond {
			if at := p.controlStarted.Load(); at > 0 && now.Sub(time.Unix(0, at)) > service*3/2 {
				return false
			}
		}
	}
	return rc35UrgentWriterAvailable(len(a.interactive), p.rc35WriterUsed(), cap(p.interactiveTags), empty)
}

// A tagged APPEND proves service on the same connection. The DATA actor's
// last-write time excludes the independent publisher. Only count a real
// completion on this pipe, never a submission or an account-wide score.
func (p *mailPipe) keepaliveNeeded(lastWrite, now time.Time) bool {
	const interval = 30 * time.Second
	if now.Sub(lastWrite) < interval {
		return false
	}
	ack := p.interactiveAckAt.Load()
	return ack <= 0 || ack > now.UnixNano() || now.Sub(time.Unix(0, ack)) >= interval
}

// Wake-ups are hints, not tag ownership. Only the publisher receives
// them and always checks the real occupancy after consuming a stale hint.
func (p *mailPipe) releaseControlTag() {
	<-p.interactiveTags
	select {
	case p.controlReleased <- struct{}{}:
	default:
	}
}

func (p *mailPipe) waitControlTurn(a *mailAccountState, now time.Time) {
	service := a.hedgeAfter(now)
	if service < 60*time.Millisecond {
		return
	}
	// One slow tag can outlive several normal service turns. Sending
	// a second command during that stall makes its contents immutable
	// and doubles the queue delay for all subsequent work. Keep one
	// collectable turn while the provider catches up, with a hard bound.
	timer := time.NewTimer(8 * service)
	defer timer.Stop()
	for len(p.interactiveTags) > 0 {
		select {
		case <-p.controlReleased:
		case <-timer.C:
			return
		case <-p.done:
			return
		case <-a.ctx.Done():
			return
		}
	}
}

// A busy writer with an almost-ready batch can be earlier than an
// unqueued writer with a freshly submitted or overdue literal.
func (a *mailAccountState) canJoinTurnLocked(p *mailPipe, now time.Time) bool {
	if a.link == nil || !a.link.adaptiveAccounts.Load() || len(p.interactiveTags) != 1 || p.actorControlActive.Load() != 0 || len(a.interactive) >= 12 || a.reclaiming.Load() {
		return false
	}
	service := time.Duration(a.controlServiceMean.Load())
	at := a.controlServiceAt.Load()
	start := p.controlStarted.Load()
	return service >= 60*time.Millisecond && at > 0 && start > 0 && rc35Fresh(time.Unix(0, at), now, 3*time.Second) && rc35Fresh(time.Unix(0, start), now, service*3/2)
}
