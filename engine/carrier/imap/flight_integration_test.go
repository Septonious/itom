package imap

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/qualification"
)

// Local TLS fixtures only. Each path has its own server, ledger and pair
// of connections. References go over a bounded local channel. This exercises
// mailbox service and scheduling, not peer authentication or a wire format.
type fixturePair struct {
	writer, reader *Mailbox
	slot           retention.Slot
	ledger         *retention.Ledger
}

func flightPair(t *testing.T, cfg TLSConfig) fixturePair {
	t.Helper()
	p := fixturePair{writer: fixtureOwner(t, cfg), reader: fixtureOwner(t, cfg)}
	p.slot = fixtureSlot(t, p.reader)
	var err error
	p.ledger, err = retention.New("fixture-account", retention.Limits{Bytes: 1 << 20, Slots: 1, Records: 128}, func(retention.Snapshot) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = p.ledger.Open(p.slot); err != nil {
		t.Fatal(err)
	}
	return p
}

type mailJob struct {
	path                   int
	id                     uint64
	ticket                 conductor.Ticket
	started                time.Time
	messageID              int
	appendStart, appendEnd time.Time
	readStart, readEnd     time.Time
	verified               time.Time
	literal                uint64
	ref                    Reference
	err                    error
}

// On cancellation, join both workers. Every reservation remains charged
// even if acknowledgement or readback could not be collected.
func (p fixturePair) workers(ctx context.Context, wg *sync.WaitGroup, jobs <-chan mailJob, done chan<- mailJob) {
	reads := make(chan mailJob, 1)
	wg.Go(func() {
		defer close(reads)
		for {
			var j mailJob
			select {
			case <-ctx.Done():
				return
			case j = <-jobs:
			}
			msg := fixtureText(j.messageID, bodyBytes)
			j.appendStart = time.Now()
			j.ref, j.err = p.writer.Append(ctx, p.slot.Folder, msg)
			j.appendEnd = time.Now()
			if j.err == nil && (j.ref.Validity != p.slot.Validity || j.ref.Mailbox != p.slot.Folder) {
				j.err = ErrUnverified
			}
			if j.err == nil {
				j.err = p.ledger.Confirm(p.slot, j.id, uint32(j.ref.UID))
			}
			if j.err != nil {
				select {
				case done <- j:
				case <-ctx.Done():
				}
				return
			}
			select {
			case reads <- j:
			case <-ctx.Done():
				return
			}
		}
	})
	wg.Go(func() {
		for j := range reads {
			j.readStart = time.Now()
			got, err := p.reader.Read(ctx, j.ref)
			j.readEnd = time.Now()
			if err == nil && !bytes.Equal(got, fixtureText(j.messageID, bodyBytes)) {
				err = ErrUnverified
			}
			if err == nil {
				err = p.ledger.Receive(p.slot, j.id, uint32(j.ref.UID))
			}
			j.verified = time.Now()
			j.err = err
			select {
			case done <- j:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	})
}

const bodyBytes = 1024
const depth = 4

type mailStats struct {
	delivered []int
	elapsed   []time.Duration
	cuts      int
	timing    *estimate.Timing
	origin    time.Time
}

// The single scheduler folds completed local events. Failed writes never
// fabricate read timings or verified bytes. No timestamps cross hosts.
func (j mailJob) observe(timing *estimate.Timing, start time.Time) error {
	fold := func(k estimate.Kind, begin, end time.Time, outcome estimate.Outcome) error {
		o := estimate.Observation{Generation: 1, Path: j.path, Direction: estimate.Upload,
			Kind: k, Phase: estimate.Loaded, Sequence: j.id, LiteralBytes: j.literal,
			At: end.Sub(start), Outcome: outcome}
		if outcome == estimate.Measured {
			o.Duration = end.Sub(begin)
		}
		accepted, err := timing.Fold(o)
		if err != nil {
			return err
		}
		if !accepted {
			return errors.New("duplicate or stale local observation")
		}
		return nil
	}
	if j.readStart.IsZero() {
		return fold(estimate.AppendCompletion, j.appendStart, j.appendEnd, estimate.Ambiguous)
	}
	if err := fold(estimate.AppendCompletion, j.appendStart, j.appendEnd, estimate.Measured); err != nil {
		return err
	}
	if j.err != nil {
		return fold(estimate.ReadCompletion, j.readStart, j.readEnd, estimate.Ambiguous)
	}
	if err := fold(estimate.ReadCompletion, j.readStart, j.readEnd, estimate.Measured); err != nil {
		return err
	}
	return fold(estimate.VerifiedDelivery, j.started, j.verified, estimate.Measured)
}

func runMailFlight(parent context.Context, pairs []fixturePair, count int, target time.Duration, paced bool) (mailStats, error) {
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	timing, err := estimate.NewTiming(1, len(pairs), time.Minute)
	if err != nil {
		return mailStats{}, err
	}
	stats := mailStats{delivered: make([]int, len(pairs)), timing: timing}
	f, err := conductor.NewFlight(1, 0, conductor.Config{Accounts: len(pairs), Unit: bodyBytes, Ceiling: uint64(len(pairs) * depth * bodyBytes), Target: target})
	if err != nil {
		return stats, err
	}
	jobs := make([]chan mailJob, len(pairs))
	done := make(chan mailJob, len(pairs)*depth)
	for i, p := range pairs {
		jobs[i] = make(chan mailJob, depth)
		p.workers(ctx, &wg, jobs[i], done)
	}
	started := time.Now()
	stats.origin = started
	nextTick := conductor.MinTick
	clock := time.NewTimer(nextTick)
	defer clock.Stop()
	issued := make([]int, len(pairs))
	next := 0
	for len(stats.elapsed) < count*len(pairs) {
		// Fill in round-robin order. No work is dispatched beyond a denied
		// reservation. One timer covers both policy and pacing deadlines.
		wake := nextTick
		for misses := 0; misses < len(pairs); {
			if err := ctx.Err(); err != nil {
				return stats, err
			}
			i := next
			next = (next + 1) % len(pairs)
			if issued[i] >= count || issued[i]-stats.delivered[i] >= depth {
				misses++
				continue
			}
			at := time.Now()
			var ticket conductor.Ticket
			var retry time.Duration
			var e error
			if paced {
				ticket, retry, e = f.BeginPaced(1, estimate.Upload, i, bodyBytes, at.Sub(started))
			} else {
				ticket, e = f.Begin(1, estimate.Upload, i, bodyBytes, at.Sub(started))
			}
			if e == conductor.ErrBusy {
				next = i
				if retry != 0 {
					wake = min(wake, retry)
				}
				break
			}
			if e != nil {
				return stats, e
			}
			messageID := i*count + issued[i]
			msg := fixtureText(messageID, bodyBytes)
			id, e := pairs[i].ledger.Reserve(pairs[i].slot, uint64(len(msg)), false)
			if e != nil {
				return stats, e
			}
			jobs[i] <- mailJob{path: i, id: id, ticket: ticket, started: at, messageID: messageID, literal: uint64(len(msg))}
			issued[i]++
			misses = 0
		}
		clock.Reset(wake - time.Since(started))
		select {
		case <-ctx.Done():
			return stats, ctx.Err()
		case <-clock.C:
			now := time.Since(started)
			if now < nextTick {
				continue
			}
			plan, e := f.Tick(1, now)
			if e != nil {
				return stats, e
			}
			nextTick = now + conductor.MinTick
			if plan.Directions[estimate.Upload].Reason == conductor.Protect {
				stats.cuts++
			}
		case j := <-done:
			now := time.Now()
			outcome := estimate.Measured
			if j.err != nil {
				outcome = estimate.Ambiguous
			}
			if e := f.Finish(j.ticket, now.Sub(started), outcome); e != nil {
				return stats, e
			}
			if e := j.observe(stats.timing, started); e != nil {
				return stats, e
			}
			if j.err != nil {
				return stats, j.err
			}
			stats.delivered[j.path]++
			stats.elapsed = append(stats.elapsed, j.verified.Sub(j.started))
		}
	}
	return stats, nil
}

func TestFlightTLSIndependentReceivers(t *testing.T) {
	if testing.Short() {
		t.Skip("timed local fixture")
	}
	t.Run("budget", func(t *testing.T) { checkLocalFlight(t, false) })
	t.Run("paced", func(t *testing.T) { checkLocalFlight(t, true) })
}

func checkLocalFlight(t *testing.T, paced bool) {
	var pairs []fixturePair
	const count = 32
	for i := 0; i < 3; i++ {
		cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return sizeFixtureSession{s, 20 * time.Millisecond} })
		pairs = append(pairs, flightPair(t, cfg))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	stats, err := runMailFlight(ctx, pairs, count, 40*time.Millisecond, paced)
	if err != nil {
		t.Fatal(err)
	}
	model, err := stats.timing.Model(time.Since(stats.origin))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range pairs {
		for _, k := range []estimate.Kind{estimate.AppendCompletion, estimate.ReadCompletion, estimate.VerifiedDelivery} {
			path := &model.Paths[i]
			d := path.Measurements[estimate.Upload][k][estimate.Loaded]
			if d.State != estimate.Fresh || d.Count != count || d.KnownSizes != count || d.MinLiteralBytes <= bodyBytes || d != path.BySize[estimate.Upload][k][estimate.SizeLE4K][estimate.Loaded] {
				t.Fatal("missing or misclassified observations", i, k, d)
			}
			t.Logf("LOCAL path=%d kind=%d %+v", i, k, d)
		}
		snap := p.ledger.Snapshot()
		records := snap.Generations[0].Records
		status, err := p.reader.Inspect(ctx, p.slot.Folder)
		if err != nil || stats.delivered[i] != count || len(records) != count || status.Messages != count || status.Validity != p.slot.Validity {
			t.Fatal(i, status, err)
		}
		for _, r := range records {
			if !r.Terminal || !r.Received || r.UID != r.ReceiptUID || r.Bytes <= bodyBytes {
				t.Fatal("unverified literal", r)
			}
		}
	}
	d, err := qualification.RTT(stats.elapsed)
	if err != nil || d.Count != len(pairs)*count {
		t.Fatal(d, err)
	}
	t.Logf("TLS_SERVICE verified=%d bytes=%d cuts=%d min=%v median=%v p95=%v p99=%v max=%v samples=%v", d.Count, d.Count*bodyBytes, stats.cuts, d.Min, d.Median, d.P95, d.P99, d.Max, stats.elapsed)
}

func TestFlightTLSAmbiguousCommitStopsWithoutRetry(t *testing.T) {
	var commits atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &commits, func() bool { return true }}
	})
	pair := flightPair(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stats, err := runMailFlight(ctx, []fixturePair{pair}, 16, 200*time.Millisecond, false)
	if !errors.Is(err, ErrAppendUncertain) || commits.Load() != 1 || len(stats.elapsed) != 0 {
		t.Fatal(stats, err, commits.Load())
	}
	model, e := stats.timing.Model(time.Since(stats.origin))
	if e != nil {
		t.Fatal(e)
	}
	measured := model.Paths[0].Measurements[estimate.Upload]
	if measured[estimate.AppendCompletion][estimate.Loaded].Ambiguous != 1 || measured[estimate.VerifiedDelivery][estimate.Loaded].Count != 0 || measured[estimate.ReadCompletion][estimate.Loaded].Count != 0 {
		t.Fatal("uncertain write credited")
	}
	records := pair.ledger.Snapshot().Generations[0].Records
	if len(records) != depth {
		t.Fatal("reservation count", len(records))
	}
	for _, r := range records {
		if r.Terminal || r.Received || r.Bytes == 0 {
			t.Fatal(r)
		}
	}
}

func TestFlightTLSCancelAfterCommitJoinsWorkers(t *testing.T) {
	var commits atomic.Int32
	stored, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &commits, func() bool {
			if commits.Load() == 1 {
				close(stored)
				<-release
			}
			return false
		}}
	})
	pair := flightPair(t, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		stats, err := runMailFlight(ctx, []fixturePair{pair}, 16, 200*time.Millisecond, true)
		if len(stats.elapsed) != 0 {
			err = errors.New("cancelled work credited")
		}
		done <- err
	}()
	select {
	case <-stored:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("commit not reached")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("workers waited for stalled provider")
	}
	records := pair.ledger.Snapshot().Generations[0].Records
	if commits.Load() != 1 || len(records) == 0 || records[0].Received || records[0].Terminal || records[0].Bytes == 0 {
		t.Fatal("missing or inconsistent charge", records)
	}
}

func TestFlightReadFailureKeepsAppendTiming(t *testing.T) {
	timing, err := estimate.NewTiming(1, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	job := mailJob{
		id: 1, literal: 1024, started: start, appendStart: start, appendEnd: start.Add(time.Millisecond),
		readStart: start.Add(2 * time.Millisecond), readEnd: start.Add(3 * time.Millisecond), err: ErrUnverified,
	}
	if err := job.observe(timing, start); err != nil {
		t.Fatal(err)
	}
	model, err := timing.Model(4 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	m := model.Paths[0].Measurements[estimate.Upload]
	if m[estimate.AppendCompletion][estimate.Loaded].Count != 1 || m[estimate.ReadCompletion][estimate.Loaded].Ambiguous != 1 || m[estimate.VerifiedDelivery][estimate.Loaded].Count != 0 {
		t.Fatal("failed read misclassified", m)
	}
}
