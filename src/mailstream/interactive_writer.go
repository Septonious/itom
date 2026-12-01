package mailstream

import "time"

// The companion APPEND connection already belongs to this account. One
// independent publisher lets interactive traffic progress during DATA literal
// continuation, rollover and cleanup. Each writer has two bounded tag slots.
func (a *mailAccountState) publishInteractive() {
	var carry *mailWork
	for {
		var work mailWork
		if carry != nil {
			work, carry = *carry, nil
		} else {
			select {
			case <-a.ctx.Done():
				return
			case work = <-a.interactive:
			}
		}
		// Coalesce already queued small records rather than issuing one APPEND
		// per OPEN, TLS fragment, or response. No waiting for a new packet:
		// an isolated request still publishes immediately.
		var err error
		carry, err = a.writeInteractiveQueued(work, a.interactive)
		if err != nil && a.ctx.Err() == nil {
			a.failedStage("interactive_append", err)
			// Leave the charge for an uncertain publication intact. Closing
			// this socket wakes the ordinary writer's recovery owner.
			work.target.conn.NetConn().Close()
		}
	}
}

// Keep small interactive bundles bounded and preserve the order of records
// on each writer. Never mix sessions, physical writers or recovery traffic.
// Feedback and ordinary records share the same publisher and bounded FIFO
// container. The first packet determines the batch bound.
func collectInteractiveBatch(first mailWork, queue <-chan mailWork) ([]mailWork, *mailWork) {
	batch := []mailWork{first}
	kind, id, _, err := parseHeader(first.body)
	if err != nil || kind != sealed || first.recovery {
		return batch, nil
	}
	limit, byteLimit := 8, 32<<10
	if first.feedback {
		limit, byteLimit = maxContainerPackets, maxMailPlain
	}
	size := containerHeaderSize + containerPacketSize(first.body)
	for len(batch) < limit {
		select {
		case next, ok := <-queue:
			if !ok {
				return batch, nil
			}
			nextKind, nextID, _, err := parseHeader(next.body)
			if err != nil || nextKind != sealed || nextID != id || next.target != first.target || next.recovery || size+containerPacketSize(next.body) > byteLimit {
				return batch, &next
			}
			batch = append(batch, next)
			size += containerPacketSize(next.body)
		default:
			return batch, nil
		}
	}
	return batch, nil
}

func (a *mailAccountState) writeInteractiveQueued(work mailWork, queue <-chan mailWork) (carry *mailWork, err error) {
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
		a.dropInteractive(work)
		return nil, nil
	case <-a.ctx.Done():
		a.dropInteractive(work)
		return nil, nil
	}
	a.interactiveTagUS.Store(time.Since(dequeued).Microseconds())
	// Form the container only after obtaining a real tag; include arrivals
	// during the tag wait without adding delay to a free writer.
	batch, carry := collectInteractiveBatch(work, queue)
	inFlight := false
	defer func() {
		if !inFlight {
			<-p.interactiveTags
		}
	}()
	_, id, _, err := parseHeader(work.body)
	if err != nil {
		return carry, err
	}
	packets := make([][]byte, 0, len(batch))
	charge, total := 0, 0
	for _, w := range batch {
		_, packetID, _, err := parseHeader(w.body)
		if err != nil || packetID != id {
			return carry, ErrProtocol
		}
		packets = append(packets, w.body)
		charge += w.charge
		total += len(w.body)
	}
	encoded := encodeMail(work.body)
	if len(packets) > 1 {
		encoded = encodeMail(packMail(packets))
	}
	a.mu.Lock()
	a.queuedBytes -= charge
	if a.id != id || a.controlWriter != p || a.parking.Load() || a.ctx.Err() != nil {
		a.controlQueued -= len(batch)
		a.mu.Unlock()
		return carry, nil
	}
	select {
	case <-p.done:
		a.controlQueued -= len(batch)
		a.mu.Unlock()
		return carry, nil
	default:
	}
	a.reserveControlPublicationLocked(len(batch))
	err = a.chargeLocked(len(encoded))
	a.mu.Unlock()
	if err != nil {
		return carry, err
	}
	for _, packet := range packets {
		a.link.note("append", a.config.ID, packet, 0, true)
	}
	started := time.Now()
	cmd, err := p.startAppend(a.link.controlFolder(true), encoded)
	if err != nil {
		return carry, err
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
		a.upBytes.Add(uint64(total))
	}()
	return carry, nil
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
