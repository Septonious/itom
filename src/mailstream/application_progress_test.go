package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestApplicationProgressSeparatesReceiptsAbandonAndProbes(t *testing.T) {
	s := &Session{ctx: context.Background(), streams: map[uint32]*Stream{}, pending: map[uint64]*pendingPacket{}, changed: make(chan struct{})}
	if got := s.ApplicationProgress(); got != (ApplicationProgress{}) {
		t.Fatal(got)
	}
	for i, target := range []string{"example.com:443", mailLatencyProbeTarget, "path.mailstream.itom.invalid:1", "itom-admin.internal:1"} {
		id := uint32(i + 1)
		st := newStream(s, id)
		defer st.cancel()
		st.internal = internalTarget(target)
		s.streams[id] = st
		f := frame{kind: frameData, data: []byte("body")}
		for range 2 {
			if err := st.accept(f); err != nil {
				t.Fatal(err)
			}
		}
		p := &pendingPacket{kind: frameData, stream: id, wire: f.data, priority: true, attempts: 1}
		s.addPendingLocked(uint64(id), p, st)
		if i != 0 {
			s.removePendingLocked(uint64(id), p, true)
		}
	}
	p := s.pending[1]
	p.appQueued = time.Now().Add(-20 * time.Second)
	s.app.first = p.appQueued
	got := s.ApplicationProgress()
	if got.Streams != 1 || got.PendingPackets != 1 || got.AckedPackets != 0 || got.PayloadBytes != 4 || got.OldestPendingMS < 20000 || got.AckAgeMS < 20000 || s.interactivePending != 1 {
		t.Fatal(got)
	}
	s.delivery.flight = len(p.wire)
	s.abandonStream(1)
	if got := s.ApplicationProgress(); got.PendingPackets != 0 || got.AckedPackets != 0 || s.interactivePending != 0 || s.pendingBytes != 0 || s.delivery.flight != 0 {
		t.Fatal(got)
	}
	for i, kind := range []byte{frameOpen, frameData, frameWindow} {
		p := &pendingPacket{kind: kind, stream: 1, attempts: 2, priority: true}
		s.addPendingLocked(uint64(i), p, s.streams[1])
		s.removePendingLocked(uint64(i), p, true)
	}
	if got := s.ApplicationProgress(); got.AckedPackets != 2 || got.PendingPackets != 0 || s.interactivePending != 0 {
		t.Fatal(got)
	}
}

func BenchmarkInteractivePending(b *testing.B) {
	s := &Session{pending: map[uint64]*pendingPacket{}}
	for i := range 960 {
		s.addPendingLocked(uint64(i), &pendingPacket{kind: frameData, priority: i%32 == 0}, nil)
	}
	b.Run("scan", func(b *testing.B) {
		for b.Loop() {
			n := 0
			for _, p := range s.pending {
				if p.priority && p.kind == frameData {
					n++
				}
			}
			if n != 30 {
				b.Fatal(n)
			}
		}
	})
	b.Run("counter", func(b *testing.B) {
		for b.Loop() {
			if s.interactivePending != 30 {
				b.Fatal(s.interactivePending)
			}
		}
	})
}
