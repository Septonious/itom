package imap

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"sync"
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/qualification"
	"itom.local/engine/session"
)

// Ordinary synthetic text in isolated loopback stores. A fixture wakeup
// conveys no UID, index or body. Receivers identify expected text from an
// independently generated corpus. This is a local oracle, not authentication.
const (
	pairBulk  = 64 << 10
	pairLimit = 4 << 20
	pairCount = 80
)

type pairMessage struct {
	path, size                              int
	stream                                  *pairStream
	literal                                 uint64
	offset, record                          uint64
	ticket                                  conductor.Ticket
	release, grant, verified, tag, consumed time.Duration
}

type pairStream struct {
	send     *session.SendCredit
	receive  *session.ReceiveBuffer
	pending  []int
	unissued []int
	total    uint64
}

type pairPolicy uint8

const (
	pairFIFO pairPolicy = iota
	pairRotate
	pairTimed
)

type pairLane struct {
	messages        [pairCount]pairMessage
	writers         []*pairWorker
	corpus          map[[32]byte]int
	streams         []*pairStream
	policy          pairPolicy
	budget          *session.ReceiveBudget
	issued, ordered int
	total           uint64
	retry           time.Duration
}

func pairSize(index int) int {
	size := pairBulk
	if index%8 == 0 {
		size = bodyBytes
	}
	return size
}

func pairText(d estimate.Direction, index int) []byte {
	return fixtureText(int(d)*pairCount+index, pairSize(index))
}

func newPairLane(t *testing.T, d estimate.Direction, accounts int, split bool) *pairLane {
	t.Helper()
	l := &pairLane{writers: make([]*pairWorker, accounts), corpus: make(map[[32]byte]int)}
	limit := min(uint64(pairLimit), uint64(accounts*16*pairBulk))
	var err error
	l.budget, err = session.NewReceiveBudget(limit)
	if err != nil {
		t.Fatal(err)
	}
	windows := []uint64{limit}
	if split {
		windows = []uint64{pairBulk, limit - pairBulk}
	}
	for _, window := range windows {
		s := new(pairStream)
		s.send, err = session.NewSendCredit(window)
		if err != nil {
			t.Fatal(err)
		}
		s.receive, err = session.NewReceiveBuffer(window, pairCount, l.budget)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.receive.Reset)
		l.streams = append(l.streams, s)
	}
	if l.budget.Committed() != limit {
		t.Fatal("incorrect combined windows")
	}
	for i := range l.messages {
		text := pairText(d, i)
		l.corpus[sha256.Sum256(text)] = i
		stream := l.streams[0]
		size := pairSize(i)
		if size == pairBulk && split {
			stream = l.streams[1]
		}

		stream.pending = append(stream.pending, i)
		l.messages[i] = pairMessage{
			stream: stream, literal: uint64(len(text)), size: size, offset: stream.total,
			release: time.Duration(i/8) * 10 * time.Millisecond, path: -1,
		}
		stream.total += uint64(size)
		l.total += uint64(size)
	}
	// Reservation and consumption maintain separate cursors over immutable
	// per-stream indices. They cannot skip offsets within an application.
	for _, stream := range l.streams {
		stream.unissued = stream.pending
	}
	return l
}

// Application acceptance follows original order regardless of physical path.
// The fixture advances cumulative publication only on confirmed visibility.
func (l *pairLane) accept(t *testing.T, e pairEvent, start time.Time) {
	t.Helper()
	m := &l.messages[e.index]
	if len(e.body) < m.size {
		t.Fatal("short body")
	}
	s := m.stream
	n, err := s.receive.Insert(m.offset, e.body[len(e.body)-m.size:])
	if err != nil || n != uint64(m.size) {
		t.Fatal("non-unique body", n, err)
	}
	for len(s.pending) > 0 {
		i := s.pending[0]
		next := &l.messages[i]
		if next.verified == 0 {
			break
		}
		s.pending = s.pending[1:]
		end := next.offset + uint64(next.size)
		if s.send.Published(end) != nil || s.send.Received(end) != nil {
			t.Fatal("unconfirmed progress")
		}
		got := make([]byte, next.size)
		expected := pairText(e.dir, i)
		n, err := s.receive.Read(got)
		if err != nil || n != next.size || !bytes.Equal(got, expected[len(expected)-next.size:]) {
			t.Fatal("delivery mismatch", err)
		}
		if s.send.Consumed(end) != nil {
			t.Fatal("credit failed")
		}
		next.consumed = time.Since(start)
		l.ordered++
	}
}

// Keep one fixture message per command so the comparison changes only
// the selection policy. Charge each head from its original release.
func (l *pairLane) admit(f *conductor.Flight, d estimate.Direction, heads []conductor.WriteHead, now time.Duration) (int, conductor.Ticket, time.Duration, error) {
	if l.policy != pairTimed {
		return f.BeginReady(1, d, heads, now)
	}
	var offered [2]conductor.StreamHead
	var since [2]time.Duration
	for i, h := range heads {
		if h.Bytes == 0 {
			continue
		}
		offered[i] = conductor.StreamHead{Preferred: h.Preferred, Lengths: []uint64{h.Bytes}}
		since[i] = l.messages[l.streams[i].unissued[0]].release
	}
	i, g, retry, err := f.BeginTimedStreams(1, d, offered[:len(heads)], since[:len(heads)], now)
	if err == nil && (g.Writes != 1 || g.Bytes != heads[i].Bytes) {
		return -1, conductor.Ticket{}, 0, conductor.ErrInput
	}
	return i, g.Ticket, retry, err
}

func (l *pairLane) dispatch(t *testing.T, f *conductor.Flight, d estimate.Direction, start time.Time, until time.Duration) time.Duration {
	t.Helper()
	for l.issued < pairCount {
		now := time.Since(start)
		if l.retry > now {
			return min(until, l.retry)
		}
		var heads [2]conductor.WriteHead

		for slot, stream := range l.streams {
			if len(stream.unissued) == 0 {
				continue
			}
			i := stream.unissued[0]
			if l.policy == pairFIFO && i != l.issued {
				continue
			}
			m := &l.messages[i]
			if m.release > now {
				until = min(until, m.release)
				continue
			}
			if stream.send.Status().Available < uint64(m.size) {
				continue
			}

			heads[slot] = conductor.WriteHead{Preferred: (i / 2) % len(l.writers), Bytes: uint64(m.size)}
		}
		selectIndex, k, retry, err := l.admit(f, d, heads[:len(l.streams)], now)
		l.retry = retry
		if err == conductor.ErrBusy {
			if retry > now {
				return min(until, retry)
			}
			return until
		}
		if err != nil {
			t.Fatal(err)
		}
		s := l.streams[selectIndex]
		i := s.unissued[0]
		s.unissued = s.unissued[1:]
		m := &l.messages[i]
		m.path, m.ticket, m.grant = k.Path(), k, now
		w := l.writers[m.path]
		off, err := m.stream.send.Reserve(uint64(m.size))
		if err != nil || off != m.offset {
			t.Fatal("application reservation", err)
		}
		m.record, err = w.ledger.Reserve(w.slot, m.literal, false)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case w.jobs <- i:
		default:
			t.Fatal("a command was queued behind an occupied owner")
		}
		l.issued++
	}
	return until
}

func (l *pairLane) observe(t *testing.T, f *conductor.Flight, timing *estimate.Timing, start time.Time, e pairEvent) {
	t.Helper()
	if e.err != nil {
		t.Fatal("operation", e.err)
	}
	w := l.writers[e.path]
	m := &l.messages[e.index]
	if m.path != e.path || m.grant == 0 || e.ref.Validity != w.slot.Validity || e.ref.Mailbox != w.slot.Folder || e.ref.UID == 0 {
		t.Fatal("wrong owner")
	}
	now := time.Since(start)
	fold := func(kind estimate.Kind, begin time.Time) {
		ok, err := timing.Fold(estimate.Observation{
			Generation: 1, Path: e.path, Direction: e.dir, Kind: kind, Phase: estimate.Loaded,
			Sequence: m.record, At: e.ended.Sub(start), Duration: e.ended.Sub(begin),
			Outcome: estimate.Measured, LiteralBytes: m.literal,
		})
		if err != nil || !ok {
			t.Fatal("missing timing", err)
		}
	}
	if !e.read {
		if m.tag != 0 {
			t.Fatal("duplicate completion")
		}
		if err := w.ledger.Confirm(w.slot, m.record, uint32(e.ref.UID)); err != nil {
			t.Fatal(err)
		}
		if err := f.WriterDone(m.ticket, true, now); err != nil {
			t.Fatal(err)
		}
		m.tag = e.ended.Sub(start)
		fold(estimate.AppendCompletion, e.started)
		return
	}
	if m.verified != 0 {
		t.Fatal("duplicate receipt")
	}
	m.verified = e.ended.Sub(start)
	if err := w.ledger.Receive(w.slot, m.record, uint32(e.ref.UID)); err != nil {
		t.Fatal(err)
	}
	l.accept(t, e, start)
	if err := f.Finish(m.ticket, now, estimate.Measured); err != nil {
		t.Fatal(err)
	}
	fold(estimate.ReadCompletion, e.started)
	fold(estimate.VerifiedDelivery, start.Add(m.grant))
	w.accepted <- struct{}{}
}

func (l *pairLane) verify(t *testing.T, d estimate.Direction, model estimate.Model, modelTime time.Duration) {
	t.Helper()
	if l.ordered != pairCount || l.budget.Used() != 0 {
		t.Fatal("partial application consumption")
	}
	for _, s := range l.streams {
		if s.send.Status().Consumed != s.total || len(s.pending) != 0 || len(s.unissued) != 0 {
			t.Fatal("incomplete stream")
		}
	}
	if len(l.writers) > 1 && l.messages[1].path != 1 {
		t.Fatal("second grant did not use an available writer")
	}
	var beforeTag int
	for p, w := range l.writers {
		t.Logf("READER d=%d path=%d calls=%d empty=%d", d, p, w.reads, w.empty)
		if err := w.handle.Retire(modelTime); err != nil {
			t.Fatal(err)
		}
		records := w.ledger.Snapshot().Generations[0].Records
		if w.reads != w.empty+len(records) {
			t.Fatal("unaccounted reader operation", d, p, w.reads, w.empty, len(records))
		}
		for _, r := range records {
			if !r.Received || !r.Terminal || r.UID != r.ReceiptUID || r.UID == 0 {
				t.Fatal("inconsistent retention evidence")
			}
		}
		for kind := estimate.AppendCompletion; kind <= estimate.VerifiedDelivery; kind++ {
			if model.Paths[p].Measurements[d][kind][estimate.Loaded].Count != len(records) {
				t.Fatal("timing coverage")
			}
		}
	}
	for _, size := range []int{bodyBytes, pairBulk} {
		var samples []time.Duration
		var late int
		for i, m := range l.messages {
			if m.size != size {
				continue
			}
			if m.consumed < m.verified || m.verified < m.grant || m.tag < m.grant || m.grant < m.release {
				t.Fatal("invalid timeline")
			}
			if m.tag > m.verified {
				beforeTag++
			}
			elapsed := m.consumed - m.release
			if elapsed > 200*time.Millisecond {
				late++
			}
			samples = append(samples, elapsed)
			t.Logf("PAIR d=%d index=%d path=%d bytes=%d release=%d grant=%d tag=%d verified=%d consumed=%d", d, i, m.path, size, m.release, m.grant, m.tag, m.verified, m.consumed)
		}
		dist, err := qualification.RTT(samples)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("ORDERED d=%d bytes=%d attempts=%d lost=0 late=%d distribution=%+v", d, size, len(samples), late, dist)
	}
	if beforeTag == 0 || l.messages[0].tag <= l.messages[0].verified {
		t.Fatal("held writer did not overlap")
	}
	t.Logf("DELIVERY d=%d verified=%d early=%d useful=%d", d, l.ordered, beforeTag, l.total)
}

// This is an offline scheduling and ordering check. The two-stream variant
// uses distinct ordered byte streams specified by the workload, never a
// bypass for data from the same stream. Both share the original byte cap.
// Real-time timings are descriptive and include local scheduler contention.
func TestIndependentWriterPair(t *testing.T) { runWriterPair(t, pairFIFO) }

// TestRotatingWriterPair changes only the admission order across independent
// streams. Preserve the release times, preferred paths and byte windows.
func TestRotatingWriterPair(t *testing.T) { runWriterPair(t, pairRotate) }

// TestTimedWriterPair isolates the age option from grouping. A slower
// single light write is a real cost even if every message is on time.
func TestTimedWriterPair(t *testing.T) { runWriterPair(t, pairTimed) }

func runWriterPair(t *testing.T, policy pairPolicy) {
	if testing.Short() {
		t.Skip("full local TLS pair")
	}
	for _, c := range []struct {
		accounts      int
		silent, split bool
	}{
		{1, false, false}, {4, true, false},
		{8, false, false}, {8, false, true}, {8, true, false}, {8, true, true},
	} {
		if policy != pairFIFO && !c.split {
			continue
		}
		accounts := c.accounts
		t.Run(fmt.Sprintf("accounts%d/silent=%t/split=%t", accounts, c.silent, c.split), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			var wg sync.WaitGroup
			defer func() { cancel(); wg.Wait() }()
			f, err := conductor.NewWriterFlight(1, 0, conductor.Config{
				Accounts: accounts, Unit: pairBulk, Ceiling: min(pairLimit, uint64(accounts*16*pairBulk)),
				Target: 200 * time.Millisecond,
			})
			if err != nil {
				t.Fatal(err)
			}
			timing, err := estimate.NewTiming(1, accounts, 20*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			ends := newPairEndpoints(t, ctx, accounts)
			var lanes [2]*pairLane
			var gates [2]chan struct{}
			events := make(chan pairEvent, 4*accounts)
			for d := estimate.Upload; d <= estimate.Download; d++ {
				l := newPairLane(t, d, accounts, c.split)
				l.policy = policy
				lanes[d] = l
				gates[d] = make(chan struct{})
				for p := range accounts {
					var barrier chan struct{}
					if p == 0 {
						barrier = gates[d]
					}
					l.writers[p] = ends.worker(t, ctx, f, d, p, barrier, c.silent && p == accounts-1)
				}
			}
			for _, s := range ends {
				if s.Status().Owners != 2*accounts {
					t.Fatal("unexpected socket count")
				}
			}
			// Stop the wait loops separately from the leased connections.
			// A tail inventory already in progress must finish or fail
			// under the command and case deadlines before leases close.
			workers, stop := context.WithCancel(ctx)
			defer stop()
			start := time.Now()
			for d, l := range lanes {
				for p, w := range l.writers {
					w.run(workers, &wg, events, estimate.Direction(d), p, l.corpus)
				}
			}
			var tick time.Duration
			timer := time.NewTimer(conductor.MinTick)
			defer timer.Stop()
			for n := 0; n < 4*pairCount; {
				now := time.Since(start)
				if now-tick >= conductor.MinTick {
					if _, err := f.Tick(1, now); err != nil {
						t.Fatal(err)
					}
					tick = now
				}
				wake := tick + conductor.MinTick
				for d, l := range lanes {
					wake = l.dispatch(t, f, estimate.Direction(d), start, wake)
				}
				timer.Reset(max(0, wake-time.Since(start)))
				select {
				case <-ctx.Done():
					t.Fatalf("incomplete pair %d/%d: %v", n, 4*pairCount, ctx.Err())
				case <-timer.C:
				case e := <-events:
					lanes[e.dir].observe(t, f, timing, start, e)
					if e.read && e.index == 0 {
						close(gates[e.dir])
					}
					n++
				}
			}
			stop()
			wg.Wait()
			if ctx.Err() != nil || len(events) != 0 {
				t.Fatal("incomplete pair shutdown", ctx.Err(), len(events))
			}
			model, err := timing.Model(time.Since(start))
			if err != nil {
				t.Fatal(err)
			}
			for d, l := range lanes {
				l.verify(t, estimate.Direction(d), model, time.Since(start))
			}
		})
	}
}
