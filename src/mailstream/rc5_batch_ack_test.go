package mailstream

import (
	"testing"
	"time"
)

// A receipt is delivery evidence, not deletion proof. Batching may release
// only matching delivery records and must not refund physical storage.
func TestRC5BatchAcknowledgementPreservesOwnershipAndDebt(t *testing.T) {
	id, other := SessionID{1}, SessionID{2}
	now := time.Now().Add(-time.Second)
	a := &mailAccountState{spent: 4096, segments: map[segmentKey]*segmentRecord{
		{session: id, generation: 1}:    {bytes: 2048, awaiting: map[uint64]bool{7: true, 8: true, 9: true}},
		{session: other, generation: 1}: {bytes: 2048, awaiting: map[uint64]bool{7: true, 8: true}},
	}}
	a.delivery[7%replaySlots] = deliverySample{id: id, sequence: 7, started: now}
	a.delivery[8%replaySlots] = deliverySample{id: other, sequence: 8, started: now}
	a.delivery[9%replaySlots] = deliverySample{id: id, sequence: 9, started: now, retried: true}
	l := &IMAPLink{accounts: []*mailAccountState{a}}
	for i := 0; i < 2; i++ {
		if err := l.AcknowledgeBatch(id, []uint64{7, 8, 7}); err != nil {
			t.Fatal(err)
		}
	}
	if a.delivery[7%replaySlots] != (deliverySample{}) || a.delivery[8%replaySlots].id != other || a.delivery[9%replaySlots].id != id {
		t.Fatal("wrong delivery ownership")
	}
	if len(a.segments[segmentKey{id, 1}].awaiting) != 1 || !a.segments[segmentKey{id, 1}].awaiting[9] || len(a.segments[segmentKey{other, 1}].awaiting) != 2 {
		t.Fatal("incorrect receipt accounting")
	}
	if a.spent != 4096 || a.segments[segmentKey{id, 1}].bytes != 2048 {
		t.Fatal("receipt refunded storage")
	}
	if a.rtt <= 0 {
		t.Fatal("missing measured RTT")
	}
	measured := a.rtt
	if err := l.AcknowledgeBatch(id, []uint64{9}); err != nil {
		t.Fatal(err)
	}
	if a.rtt != measured || a.spent != 4096 {
		t.Fatal("retry trained RTT or released debt")
	}
}
