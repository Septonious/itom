package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"

	"itom.local/mailstream/v160"
)

const compactMaintenanceRecoverWriter = 4

// The receive owner continues during reclamation. Each provider command
// holds one physical role until the owner joins its result.
type compactAsyncMaintenance struct {
	ctx      context.Context
	cancel   context.CancelFunc
	io       *compactSessionIO
	wake     chan struct{}
	results  chan compactMaintenanceResult
	cleaning map[int]bool
	wg       sync.WaitGroup

	nextWriterCheck time.Time
	writerRetryAt   map[int]time.Time
	reopening       int
}
type compactMaintenanceResult struct {
	lane       int
	writerLane int
	phase      int // 0 prepare, 1 marker, 2 cleanup
	initial    v160.FolderLease
	transition *compactTransition
	err        error
	started    time.Time
}

func newCompactAsyncMaintenance(ctx context.Context, io *compactSessionIO, wake chan struct{}) *compactAsyncMaintenance {
	ctx, cancel := context.WithCancel(ctx)
	if io.writerBusy == nil {
		io.writerBusy = make(map[int]compactWriterWork)
	}
	return &compactAsyncMaintenance{ctx: ctx, cancel: cancel, io: io, wake: wake, results: make(chan compactMaintenanceResult, cap(io.lanes)), cleaning: make(map[int]bool), writerRetryAt: make(map[int]time.Time)}
}

// DATA writers may receive no commands for an entire idle period or a
// one-way transfer. Restore a dead socket before the next APPEND needs it.
// The owner fences the physical role until the replacement finishes logging in.
func (m *compactAsyncMaintenance) recoverDataWriters(now time.Time) {
	if m.io.roster == nil || m.reopening >= 2 || now.Before(m.nextWriterCheck) {
		return
	}
	m.nextWriterCheck = now.Add(250 * time.Millisecond)
	for i := 1; i < len(m.io.lanes) && m.reopening < 2; i += 2 {
		lane := &m.io.lanes[i]
		if lane.standby || m.io.writerBusy[i] != compactWriterIdle || now.Before(m.writerRetryAt[i]) {
			continue
		}
		writer := lane.writer
		pipe := writer.currentPipe()
		if !compactDataWriterDisconnected(pipe) {
			continue
		}
		cfg, ok := m.io.roster.configs[writer.id]
		if !ok {
			continue
		}
		m.io.writerBusy[i] = compactWriterMaintenance
		m.reopening++
		m.io.traceEvent(i, 0, "data_writer_reopen_started", now, 0)
		m.wg.Go(func() {
			err := writer.rebind(m.ctx, m.ctx, cfg, pipe)
			m.results <- compactMaintenanceResult{lane: i, writerLane: i, phase: compactMaintenanceRecoverWriter, err: err, started: now}
			select {
			case m.wake <- struct{}{}:
			default:
			}
		})
	}
}

func compactDataWriterDisconnected(pipe *mailPipe) bool {
	// A UID or mailbox identity conflict must follow the existing terminal path.
	return !pipe.invalid.Load() && !compactPipeReady(pipe)
}
func (m *compactAsyncMaintenance) launch(i, writerLane, phase int, op func() (*compactTransition, error)) {
	m.io.writerBusy[writerLane] = compactWriterMaintenance
	tr := m.io.lanes[i].trace
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		start := time.Now()
		t, err := op()
		switch phase {
		case 0:
			tr.rotatePrepare.observe(time.Since(start), 0, 1, err != nil)
		case 1:
			tr.rotateMarker.observe(time.Since(start), 0, 1, err != nil)
		case 2:
			tr.rotateCleanup.observe(time.Since(start), 0, 1, err != nil)
		}
		m.results <- compactMaintenanceResult{lane: i, writerLane: writerLane, phase: phase, transition: t, err: err}
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}()
}

// Allocation may require multiple IMAP commands. Until completion the writer
// is fenced exactly like rotation, while the session owner services other lanes.
func (m *compactAsyncMaintenance) openInitial(i int) {
	l := &m.io.lanes[i]
	writer, lease, kind := l.writer, m.io.candidate.lease, l.out.Folder.Type
	m.io.writerBusy[i] = compactWriterMaintenance
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		fl, err := writer.create(m.ctx, lease, kind, 0)
		m.results <- compactMaintenanceResult{lane: i, writerLane: i, phase: 3, initial: fl, err: err}
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}()
}

func (m *compactAsyncMaintenance) prepare(i int) {
	l := &m.io.lanes[i]
	writer, lease := l.writer, l.out
	m.launch(i, i, 0, func() (*compactTransition, error) { return prepareCompactTransition(m.ctx, writer, lease) })
}
func (m *compactAsyncMaintenance) announce(i int) error {
	t := m.io.lanes[i].transition
	if t.wire == nil {
		w, seq, err := m.io.channel.Send([]v160.Frame{t.marker.frame()})
		if err != nil {
			return err
		}
		t.wire, t.sequence = w, seq
	}
	body, err := v160.Pack([][]byte{t.wire})
	if err != nil {
		return err
	}
	// Permit a valid early SlotAck before the APPEND tag is returned. The busy
	// bit fences the successor from application writes until confirmation.
	t.announced = true
	m.launch(i, i, 1, func() (*compactTransition, error) {
		_, e := t.owner.publish(m.ctx, t.next, [][]byte{body}, true)
		return t, e
	})
	return nil
}
func (m *compactAsyncMaintenance) cleanup(i int) {
	lane := &m.io.lanes[i]
	t := lane.transition
	if t == nil || !t.acknowledged || m.cleaning[i] || lane.out != t.next {
		return
	}
	writerLane := i
	if i%2 == 0 && m.io.tuning.reference == nil {
		// Once the marker is confirmed, the old slot is owned by this
		// account and can be verified on its idle DATA writer. Keep the
		// live CONTROL writer free for small requests and probe replies.
		data := &m.io.lanes[i+1]
		if m.io.writerBusy[i+1] == compactWriterIdle && data.flight == 0 && compactRoleReady(data.writer) {
			writerLane = i + 1
		}
	}
	if m.io.writerBusy[writerLane] != compactWriterIdle ||
		writerLane%2 == 1 && m.io.roster != nil && compactDataWriterDisconnected(m.io.lanes[writerLane].writer.currentPipe()) {
		return
	}
	m.cleaning[i] = true
	cleanup := *t
	cleanup.owner = m.io.lanes[writerLane].writer
	m.launch(i, writerLane, 2, func() (*compactTransition, error) { return &cleanup, cleanup.finish(m.ctx) })
}
func (m *compactAsyncMaintenance) collect() (bool, error) {
	progress := false
	for {
		select {
		case r := <-m.results:
			delete(m.io.writerBusy, r.writerLane)
			if r.phase == compactMaintenanceRecoverWriter {
				m.reopening--
				now := time.Now()
				if r.err == nil {
					delete(m.writerRetryAt, r.lane)
					m.io.traceEvent(r.lane, 0, "data_writer_reopened", now, now.Sub(r.started))
				} else {
					m.io.traceEvent(r.lane, 0, "data_writer_reopen_failed", now, now.Sub(r.started))
					if errors.Is(r.err, v160.ErrConflict) || errors.Is(r.err, v160.ErrProtocol) {
						return progress, r.err
					}
					m.writerRetryAt[r.lane] = now.Add(15 * time.Second)
				}
				progress = true
				continue
			}
			if r.err != nil {
				return progress, r.err
			}
			switch r.phase {
			case 0:
				m.io.lanes[r.lane].transition = r.transition
			case 1:
				m.io.lanes[r.lane].out = r.transition.next
			case 2:
				delete(m.cleaning, r.lane)
				m.io.lanes[r.lane].transition = nil
			case 3:
				m.io.lanes[r.lane].out = r.initial
			default:
				return progress, v160.ErrState
			}
			progress = true
		default:
			return progress, nil
		}
	}
}
func (m *compactAsyncMaintenance) stop() { m.cancel(); m.wg.Wait() }
