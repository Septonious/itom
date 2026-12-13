package imap

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
)

func TestBoundedInventory(t *testing.T) {
	last := ^protocol.UID(0)
	for _, c := range []struct {
		count uint32
		next  protocol.UID
		set   protocol.NumSet
		want  []uint32
		err   error
	}{
		{0, 1, protocol.UIDSet{}, nil, nil},
		{3, 20, protocol.UIDSetNum(7, 8, 19), []uint32{7, 8, 19}, nil},
		{2, 0, protocol.UIDSetNum(last-1, last), []uint32{uint32(last) - 1, uint32(last)}, nil},
		{0, 2, protocol.UIDSetNum(1), nil, ErrUnverified},
		{1, 2, protocol.UIDSetNum(2), nil, ErrUnverified},
		{2, 3, protocol.UIDSetNum(2), nil, ErrUnverified},
		{1, 2, protocol.SeqSetNum(1), nil, ErrUnverified},
		{1, 2, protocol.UIDSet{{Start: 1, Stop: last}}, nil, ErrSize},
		{129, 200, protocol.UIDSet{}, nil, ErrSize},
	} {
		got, err := boundedInventory(&protocol.SelectData{NumMessages: c.count, UIDNext: c.next}, &protocol.SearchData{All: c.set})
		if err != c.err || !slices.Equal(got, c.want) {
			t.Fatalf("inventory %+v: %v %v", c, got, err)
		}
	}
}

// Hold the writer reply until after independent readback. The APPEND commits
// in both runs. The local receipt either survives on disk or is recovered
// after restart from the exact expected body. No terminal UID is fabricated.
func TestReviewReceiptAcrossRestart(t *testing.T) {
	for _, persist := range []bool{false, true} {
		name := "before-receipt"
		if persist {
			name = "after-receipt"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			visible, release := make(chan struct{}), make(chan struct{})
			var appends atomic.Int32
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
				return appendFault{s, &appends, func() bool {
					if appends.Load() == 1 {
						close(visible)
					}
					select {
					case <-release:
					case <-ctx.Done():
					}
					return true
				}}
			})
			writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
			slot := fixtureSlot(t, reader)
			text := fixtureText(55, bodyBytes)
			n := uint64(len(text))
			limits := retention.Limits{Bytes: n, Slots: 1, Records: retention.GenerationMessages}
			file := filepath.Join(t.TempDir(), "receipt.db")
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			open := func(create bool) *retention.DiskStore {
				t.Helper()
				store, err := retention.OpenDiskStore(file, "fixture", limits, create, time.Second)
				check(err)
				t.Cleanup(func() { _ = store.Close() })
				return store
			}
			store := open(true)
			l := store.Ledger()
			check(l.Open(slot))
			f, err := conductor.NewWriterFlight(1, 0, conductor.Config{Accounts: 1, Unit: bodyBytes, Ceiling: bodyBytes, Target: 200 * time.Millisecond})
			check(err)
			w, err := f.BindWriter(1, estimate.Upload, 0, 0)
			check(err)
			check(w.SetReady(true, 0))
			ticket, _, err := f.BeginAvailable(1, estimate.Upload, 0, bodyBytes, 0)
			check(err)
			id, err := l.Reserve(slot, n, false)
			check(err)
			done := make(chan error, 1)
			start := time.Now()
			go func() {
				_, err := writer.Append(ctx, slot.Folder, text)
				done <- err
			}()
			defer func() {
				if done != nil {
					cancel()
					<-done
				}
			}()
			select {
			case <-visible:
			case err := <-done:
				done = nil
				t.Fatal("no publication", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			cursor := Reference{slot.Folder, slot.Validity, 0}
			ref, body, err := reader.ReadNext(ctx, cursor)
			check(err)
			if !bytes.Equal(body, text) {
				t.Fatal("mismatched fixture")
			}
			if persist {
				check(l.Receive(slot, id, uint32(ref.UID)))
			}
			check(f.Finish(ticket, time.Since(start), estimate.Measured))
			if _, _, err = f.BeginAvailable(1, estimate.Upload, 0, bodyBytes, time.Since(start)); err != conductor.ErrBusy {
				t.Fatal("command owner lost", err)
			}
			close(release)
			err = <-done
			done = nil
			if !errors.Is(err, ErrAppendUncertain) {
				t.Fatal("missing APPENDUID", err)
			}
			check(f.WriterDone(ticket, false, time.Since(start)))
			check(reader.Close())
			check(writer.Close())
			check(store.Close())

			fresh := fixtureOwner(t, cfg)
			if _, err = fresh.ReviewRetention(ctx, l, "fixture", slot); err != retention.ErrState {
				t.Fatal("closed store produced evidence", err)
			}
			restored := open(false)
			live := restored.Ledger()
			review := func(want retention.Review) {
				t.Helper()
				got, err := fresh.ReviewRetention(ctx, live, "fixture", slot)
				check(err)
				if got != want {
					t.Fatalf("got %+v, want %+v", got, want)
				}
			}
			charge := retention.Charge{Records: 1, Bytes: n}
			seen := retention.Review{Received: charge, Visible: 1}
			if persist {
				review(seen)
			} else {
				review(retention.Review{Reserved: charge, Visible: 1, Unmatched: 1})
			}
			// Only a trusted local oracle can bind this body to the reservation.
			recovered, got, err := fresh.ReadNext(ctx, cursor)
			check(err)
			if recovered != ref || !bytes.Equal(got, text) {
				t.Fatal("incorrect observation")
			}
			check(live.Receive(slot, id, uint32(recovered.UID)))
			review(seen)
			if _, err := live.Reserve(slot, 1, false); err != retention.ErrCapacity {
				t.Fatal("refunded uncertain charge", err)
			}
			if appends.Load() != 1 {
				t.Fatal("ambiguous APPEND retried")
			}
			check(restored.Close())
			final := open(false)
			live = final.Ledger()
			review(seen)
		})
	}
}

func reviewLedger(t *testing.T, slot retention.Slot) *retention.Ledger {
	t.Helper()
	l, err := retention.New("fixture", retention.Limits{Bytes: 65536, Slots: 1, Records: retention.GenerationMessages}, func(retention.Snapshot) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = l.Open(slot); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestReviewRejectsStaleMailbox(t *testing.T) {
	var calls readCommands
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return selectedInventory{s, &calls, nil} })
	m := fixtureOwner(t, cfg)
	slot := fixtureSlot(t, m)
	// The disk can still refer to an older generation of this folder.
	slot.Validity++
	l := reviewLedger(t, slot)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := m.ReviewRetention(ctx, nil, "fixture", slot); err != retention.ErrState {
		t.Fatal(err)
	}
	if _, err := m.ReviewRetention(ctx, l, "other", slot); err != retention.ErrEvidence || calls.selects.Load() != 0 {
		t.Fatal("unowned folder touched", err)
	}
	if got, err := m.ReviewRetention(ctx, l, "fixture", slot); !errors.Is(err, ErrUnverified) || got != (retention.Review{}) || calls.selects.Load() != 1 || calls.searches.Load() != 0 {
		t.Fatal("stale inventory", got, err)
	}
}

func TestReviewUnrelatedPublicationUnmatched(t *testing.T) {
	cfg, _ := tlsFixture(t)
	writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	slot := fixtureSlot(t, reader)
	l := reviewLedger(t, slot)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if empty, err := reader.ReviewRetention(ctx, l, "fixture", slot); err != nil || empty != (retention.Review{}) {
		t.Fatal("empty inventory", empty, err)
	}
	text := fixtureText(231, bodyBytes)
	if _, err := l.Reserve(slot, uint64(len(text)), false); err != nil {
		t.Fatal(err)
	}
	// A different message with the same length cannot establish ownership.
	other := fixtureText(232, bodyBytes)
	if len(text) != len(other) || bytes.Equal(text, other) {
		t.Fatal("bad fixture")
	}
	if _, err := writer.Append(ctx, slot.Folder, other); err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReviewRetention(ctx, l, "fixture", slot)
	want := retention.Review{Reserved: retention.Charge{Records: 1, Bytes: uint64(len(text))}, Visible: 1, Unmatched: 1}
	if err != nil || got != want {
		t.Fatal("inferred identity", got, err)
	}
}

type holdInventory struct {
	imapserver.Session
	first   *atomic.Bool
	started chan struct{}
	release <-chan struct{}
}

func (s holdInventory) Search(kind imapserver.NumKind, criteria *protocol.SearchCriteria, options *protocol.SearchOptions) (*protocol.SearchData, error) {
	if s.first.CompareAndSwap(false, true) {
		close(s.started)
		<-s.release
	}
	return s.Session.Search(kind, criteria, options)
}

func TestReviewInterruptedRead(t *testing.T) {
	var first atomic.Bool
	started, release := make(chan struct{}), make(chan struct{})
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return holdInventory{s, &first, started, release} })
	defer close(release)
	m := fixtureOwner(t, cfg)
	slot := fixtureSlot(t, m)
	l := reviewLedger(t, slot)
	if _, err := l.Reserve(slot, 71, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	type result struct {
		review retention.Review
		err    error
	}
	done := make(chan result, 1)
	go func() {
		review, err := m.ReviewRetention(ctx, l, "fixture", slot)
		done <- result{review, err}
	}()
	select {
	case <-started:
	case r := <-done:
		t.Fatal("inventory ended before search", r)
	case <-ctx.Done():
		t.Fatal("no search", ctx.Err())
	}
	cancel()
	select {
	case r := <-done:
		if !errors.Is(r.err, context.Canceled) || r.review != (retention.Review{}) {
			t.Fatal("interrupted evidence", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not join interrupted read")
	}
	// The old server response is still withheld. Only a fresh connection
	// may obtain a comparison, and the unknown write is still charged.
	fresh := fixtureOwner(t, cfg)
	next, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	got, err := fresh.ReviewRetention(next, l, "fixture", slot)
	want := retention.Review{Reserved: retention.Charge{Records: 1, Bytes: 71}}
	if err != nil || got != want {
		t.Fatal("partial result or charge loss", got, err)
	}
}
