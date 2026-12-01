package mailstream

import (
	"context"
	"errors"
	"testing"
	"time"
)

// At 19:05:39 all eight writers had ~0.84 MB queued. A gap can be
// visible before its original record has even begun APPEND. Do not spend
// a repair publication on ordinary local queue delay.
func TestRC2FieldRepairWaitsForOriginalPublication(t *testing.T) {
	ctx := context.Background()
	id := SessionID{1}
	now := time.Now()
	l := &IMAPLink{ctx: ctx, attached: id}
	for i := range 2 {
		a := &mailAccountState{ctx: ctx, link: l, id: id, ready: true, writer: &mailPipe{}, bulk: make(chan mailWork, 16)}
		a.bulkService.observe(100000, 85*time.Millisecond, now)
		l.accounts = append(l.accounts, a)
		_ = i
	}
	a, b := l.accounts[0], l.accounts[1]
	wire := header(sealed, id, 9)
	a.delivery[9] = deliverySample{id: id, sequence: 9, started: now.Add(-300 * time.Millisecond), bulk: true}
	if err := l.SendRepair(ctx, wire); !errors.Is(err, ErrCapacity) || len(b.bulk) != 0 {
		t.Fatal("repair duplicated an unpublished original", err)
	}
	// A newly started APPEND should also receive its bounded service time.
	a.markBulkPublicationLocked([][]byte{wire}, now, false)
	if err := l.SendRepair(ctx, wire); !errors.Is(err, ErrCapacity) || len(b.bulk) != 0 {
		t.Fatal("repair duplicated an APPEND still within service budget", err)
	}
	a.markBulkPublicationLocked([][]byte{wire}, time.Now(), true)
	if err := l.SendRepair(ctx, wire); err != nil || len(b.bulk) != 1 {
		t.Fatal("published overdue record did not repair", err)
	}
}
