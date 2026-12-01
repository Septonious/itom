package mailstream

import (
	"context"
	"itom.local/mailstream/v160"
	"sync"
	"time"
)

// Cleanup of an acknowledged predecessor is independent of the receive
// owner. The lane remains exclusively busy until its verified deletion
// result is joined. No other operation may use its mutation socket.
type compactAsyncMaintenance struct {
	ctx     context.Context
	cancel  context.CancelFunc
	io      *compactSessionIO
	wake    chan struct{}
	results chan compactMaintenanceResult
	wg      sync.WaitGroup
}
type compactMaintenanceResult struct {
	lane       int
	phase      int // 0 prepare, 1 marker, 2 cleanup
	initial    v160.FolderLease
	transition *compactTransition
	err        error
}

func newCompactAsyncMaintenance(ctx context.Context, io *compactSessionIO, wake chan struct{}) *compactAsyncMaintenance {
	ctx, cancel := context.WithCancel(ctx)
	if io.writerBusy == nil {
		io.writerBusy = make(map[int]bool)
	}
	return &compactAsyncMaintenance{ctx: ctx, cancel: cancel, io: io, wake: wake, results: make(chan compactMaintenanceResult, len(io.lanes))}
}
func (m *compactAsyncMaintenance) launch(i, phase int, op func() (*compactTransition, error)) {
	m.io.writerBusy[i] = true
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		start := time.Now()
		t, err := op()
		tr := m.io.lanes[i].trace
		switch phase {
		case 0:
			tr.rotatePrepare.observe(time.Since(start), 0, 1, err != nil)
		case 1:
			tr.rotateMarker.observe(time.Since(start), 0, 1, err != nil)
		case 2:
			tr.rotateCleanup.observe(time.Since(start), 0, 1, err != nil)
		}
		m.results <- compactMaintenanceResult{lane: i, phase: phase, transition: t, err: err}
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
	m.io.writerBusy[i] = true
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		fl, err := writer.create(m.ctx, lease, kind, 0)
		m.results <- compactMaintenanceResult{lane: i, phase: 3, initial: fl, err: err}
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}()
}

func (m *compactAsyncMaintenance) prepare(i int) {
	l := &m.io.lanes[i]
	writer, lease := l.writer, l.out
	m.launch(i, 0, func() (*compactTransition, error) { return prepareCompactTransition(m.ctx, writer, lease) })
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
	m.launch(i, 1, func() (*compactTransition, error) {
		_, e := t.owner.publish(m.ctx, t.next, [][]byte{body}, true)
		return t, e
	})
	return nil
}
func (m *compactAsyncMaintenance) cleanup(i int) {
	t := m.io.lanes[i].transition
	if t == nil || !t.acknowledged || m.io.writerBusy[i] {
		return
	}
	m.launch(i, 2, func() (*compactTransition, error) { return t, t.finish(m.ctx) })
}
func (m *compactAsyncMaintenance) collect() (bool, error) {
	progress := false
	for {
		select {
		case r := <-m.results:
			delete(m.io.writerBusy, r.lane)
			if r.err != nil {
				return progress, r.err
			}
			switch r.phase {
			case 0:
				m.io.lanes[r.lane].transition = r.transition
			case 1:
				m.io.lanes[r.lane].out = r.transition.next
			case 2:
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
