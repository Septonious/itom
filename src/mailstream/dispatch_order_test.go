package mailstream

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// Independent reference retains the previous map-and-sort dispatch rule.
func referenceDispatch(s *Session, out []*pendingPacket, now time.Time, rto time.Duration) []*pendingPacket {
	for _, p := range s.pending {
		if p.dnsFirst {
			if !s.dnsFeedbackFresh() || !now.Before(p.dnsDeadline) {
				out = append(out, p)
			}
		} else if p.sent.IsZero() || now.Sub(p.sent) >= retryAfter(p, rto) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *pendingPacket) int {
		if storageControl(a.kind) != storageControl(b.kind) {
			if storageControl(a.kind) {
				return -1
			}
			return 1
		}
		if negotiationControl(a.kind) != negotiationControl(b.kind) {
			if negotiationControl(a.kind) {
				return -1
			}
			return 1
		}
		if a.priority != b.priority {
			if a.priority {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.sequence, b.sequence)
	})
	return out
}

func TestDispatchOrderMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(1234, 5678))
	s := &Session{pending: make(map[uint64]*pendingPacket)}
	now := time.Unix(77, 0)
	var got, want []*pendingPacket
	kinds := []byte{frameData, frameOpen, frameControlRead, frameGrantUpdate, frameAccountSet, frameSegment, frameReset}
	for i := uint64(1); i <= 6000; i++ {
		now = now.Add(time.Millisecond)
		p := &pendingPacket{kind: kinds[rng.IntN(len(kinds))], priority: rng.IntN(2) == 0}
		if i%2 == 0 {
			p.sent = now.Add(-time.Duration(rng.IntN(10000)) * time.Millisecond)
			p.attempts = 1 + rng.IntN(4)
		}
		p.dnsFirst = i%31 == 0
		p.dnsDeadline = now.Add(time.Hour)
		s.addPendingLocked(i, p, nil)
		if i%5 != 0 {
			seq := uint64(rng.IntN(int(i)) + 1)
			if old := s.pending[seq]; old != nil {
				s.removePendingLocked(seq, old, true)
			}
		}
		if i > 900 {
			if old := s.pending[i-900]; old != nil {
				s.removePendingLocked(i-900, old, false)
			}
		}
		if i%17 == 0 {
			rto := time.Duration(750+rng.IntN(7250)) * time.Millisecond
			got = s.dueLocked(got[:0], now, rto)
			want = referenceDispatch(s, want[:0], now, rto)
			if !slices.Equal(got, want) {
				t.Fatalf("dispatch order changed at %d", i)
			}
		}
	}
	for seq, p := range s.pending {
		s.removePendingLocked(seq, p, false)
		if p.prev != nil || p.next != nil {
			t.Fatal("detached packet retained links")
		}
	}
	if s.order != (dispatchOrder{}) {
		t.Fatal("stale dispatch entries after drain")
	}
}

func BenchmarkDispatchOrder(b *testing.B) {
	now := time.Unix(200, 0)
	s := &Session{pending: make(map[uint64]*pendingPacket)}
	for i := range 960 {
		p := &pendingPacket{kind: frameData, priority: i%20 == 0}
		if i%2 == 0 {
			p.sent = now.Add(-200 * time.Millisecond)
			p.attempts = 1
		}
		s.addPendingLocked(uint64(i+1), p, nil)
	}
	for _, mode := range []string{"sort", "ordered"} {
		b.Run(mode, func(b *testing.B) {
			buf := make([]*pendingPacket, 0, len(s.pending))
			b.ReportAllocs()
			for b.Loop() {
				if mode == "sort" {
					buf = referenceDispatch(s, buf[:0], now, time.Second)
				} else {
					buf = s.dueLocked(buf[:0], now, time.Second)
				}
				if len(buf) != 480 {
					b.Fatal(len(buf))
				}
			}
		})
	}
}
