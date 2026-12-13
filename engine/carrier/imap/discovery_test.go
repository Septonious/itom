package imap

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/qualification"
)

// Local fixtures only. Search a fresh, bounded folder and request the exact
// bodies through Mailbox.Read. No writer result or server hook supplies UIDs.
// The generated text is an oracle, not authentication for a real peer.
func discoverText(ctx context.Context, reader *Mailbox, slot retention.Slot, after protocol.UID) (Reference, []byte, int, error) {
	var ref Reference
	polls := 0
	err := reader.operate(ctx, func() error {
		selected, err := reader.client.Select(slot.Folder, &protocol.SelectOptions{ReadOnly: true}).Wait()
		if err != nil {
			return err
		}
		if selected.UIDValidity != slot.Validity || slot.Validity == 0 {
			return ErrUnverified
		}
		// Polling is a measurement instrument, never a runtime estimator.
		tick := time.NewTicker(2 * time.Millisecond)
		defer tick.Stop()
		for {
			polls++
			inventory, err := reader.client.UIDSearch(&protocol.SearchCriteria{}, nil).Wait()
			if err != nil {
				return err
			}
			for _, uid := range inventory.AllUIDs() {
				if uid > after && (ref.UID == 0 || uid < ref.UID) {
					ref = Reference{Mailbox: slot.Folder, Validity: slot.Validity, UID: uid}
				}
			}
			if ref.UID != 0 {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
		}
	})
	if err != nil {
		return Reference{}, nil, polls, err
	}
	data, err := reader.Read(ctx, ref)
	return ref, data, polls, err
}

func TestDiscoveryBeforeWriterReply(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &calls, func() bool { <-release; return false }}
	})
	cfg.Timeout = 4 * time.Second
	writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	slot := fixtureSlot(t, reader)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	type reply struct {
		ref Reference
		err error
	}
	done := make(chan reply, 1)
	go func() {
		ref, err := writer.Append(ctx, slot.Folder, fixtureText(1, bodyBytes))
		done <- reply{ref, err}
	}()
	found, data, _, err := discoverText(ctx, reader, slot, 0)
	// Keep the command response behind a barrier until verification completes.
	verified := err == nil && bytes.Equal(data, fixtureText(1, bodyBytes))
	close(release)
	tag := <-done
	if !verified || calls.Load() != 1 || tag.err != nil || tag.ref != found {
		t.Fatalf("discovery %v, writer %v, match %t, calls %d", err, tag.err, tag.ref == found, calls.Load())
	}
}

func TestDiscoveryAfterAmbiguousReopen(t *testing.T) {
	var calls atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &calls, func() bool { return true }}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	writer := fixtureOwner(t, cfg)
	slot := fixtureSlot(t, writer)
	want := fixtureText(7, bodyBytes)
	limits := retention.Limits{Bytes: uint64(len(want)), Slots: 1, Records: retention.GenerationMessages}
	file := filepath.Join(t.TempDir(), "discovery.db")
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
		t.Cleanup(func() { store.Close() })
		return store
	}
	store := open(true)
	check(store.Ledger().Open(slot))
	id, err := store.Ledger().Reserve(slot, uint64(len(want)), false)
	check(err)
	if ref, err := writer.Append(ctx, slot.Folder, want); !errors.Is(err, ErrAppendUncertain) || ref != (Reference{}) {
		t.Fatal("missing APPENDUID must stay uncertain", err)
	}
	check(store.Close())
	restored := open(false)
	ledger := restored.Ledger()
	g := ledger.Snapshot().Generations[0]
	if g.Slot != slot || len(g.Records) != 1 || g.Records[0].ID != id {
		t.Fatal("missing durable inventory")
	}
	wrong := g.Slot
	wrong.Validity++
	if _, _, _, err := discoverText(ctx, fixtureOwner(t, cfg), wrong, 0); !errors.Is(err, ErrUnverified) {
		t.Fatal("stale generation accepted", err)
	}
	for i := 0; i < 2; i++ {
		reader := fixtureOwner(t, cfg)
		found, body, _, err := discoverText(ctx, reader, g.Slot, 0)
		check(err)
		if !bytes.Equal(body, fixtureText(7, bodyBytes)) {
			t.Fatal("wrong stored text")
		}
		// The harness supplies a trusted local receipt after exact verification.
		check(ledger.Receive(g.Slot, id, uint32(found.UID)))
		reader.Close()
	}
	check(restored.Close())
	final := open(false).Ledger()
	record := final.Snapshot().Generations[0].Records[0]
	if !record.Received || record.ReceiptUID == 0 || record.Terminal || record.UID != 0 || record.Bytes != limits.Bytes || calls.Load() != 1 {
		t.Fatalf("receipt changed terminal evidence or repeated the write: %+v", record)
	}
	if _, err := final.Reserve(slot, 1, false); !errors.Is(err, retention.ErrCapacity) {
		t.Fatal("unconfirmed storage refunded", err)
	}
}

type publicationDelay struct {
	imapserver.Session
	before, after time.Duration
}

func (s publicationDelay) Append(folder string, r protocol.LiteralReader, options *protocol.AppendOptions) (*protocol.AppendData, error) {
	time.Sleep(s.before)
	d, err := s.Session.Append(folder, r, options)
	time.Sleep(s.after)
	return d, err
}

// Compare two read paths on the same APPEND. Only the reference reader sees
// the tagged UID. Move the same delay from after storage to before it.
// Elapsed times include local scheduling, search, repeated EXAMINE and FETCH.
func TestDiscoveryOverlap(t *testing.T) {
	if testing.Short() {
		t.Skip("timed loopback study")
	}
	for _, lag := range []struct {
		name          string
		before, after time.Duration
	}{
		{"instant", 0, 0},
		{"reply6", 0, 6 * time.Millisecond},
		{"reply20", 0, 20 * time.Millisecond},
		{"store20", 20 * time.Millisecond, 0},
	} {
		t.Run(lag.name, func(t *testing.T) {
			const samples = 40
			const size = 64 << 10
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return publicationDelay{s, lag.before, lag.after} })
			cfg.MaxMessageBytes = 128 << 10
			cfg.Timeout = 3 * time.Second
			writer, independent, serial := fixtureOwner(t, cfg), fixtureOwner(t, cfg), fixtureOwner(t, cfg)
			slot := fixtureSlot(t, independent)
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			var previous protocol.UID
			var times [3][]time.Duration
			var early, queries int
			for i := 0; i < samples; i++ {
				type observation struct {
					ref      Reference
					verified time.Time
					polls    int
					err      error
				}
				done := make(chan observation, 1)
				msg := fixtureText(i, size)
				start := time.Now()
				go func() {
					found, body, polls, err := discoverText(ctx, independent, slot, previous)
					if err == nil && !bytes.Equal(body, msg) {
						err = ErrUnverified
					}
					done <- observation{found, time.Now(), polls, err}
				}()
				ref, err := writer.Append(ctx, slot.Folder, msg)
				tag := time.Now()
				var got []byte
				if err == nil {
					got, err = serial.Read(ctx, ref)
				}
				valid := bytes.Equal(got, msg)
				finish := time.Now()
				obs := <-done
				if err != nil || !valid || obs.err != nil || obs.ref != ref || ref.UID <= previous {
					t.Fatalf("sample %d, reference %v, discovery %v, same UID %t", i, err, obs.err, obs.ref == ref)
				}
				previous = ref.UID
				if obs.verified.Before(tag) {
					early++
				}
				queries += obs.polls
				for j, end := range []time.Time{tag, obs.verified, finish} {
					times[j] = append(times[j], end.Sub(start))
				}
			}
			t.Logf("DISCOVERY lag=%v count=%d before_tag=%d searches=%d", lag.name, samples, early, queries)
			for i, label := range []string{"append", "independent", "serial"} {
				dist, err := qualification.RTT(times[i])
				if err != nil || dist.Count != samples {
					t.Fatal("incomplete samples", err)
				}
				late := 0
				for _, d := range times[i] {
					if d > 200*time.Millisecond {
						late++
					}
				}
				t.Logf("TIMING lag=%v path=%s attempts=%d lost=0 late=%d distribution=%+v", lag.name, label, samples, late, dist)
				t.Logf("RAW lag=%v path=%s ns=%d", lag.name, label, times[i])
			}
		})
	}
}
