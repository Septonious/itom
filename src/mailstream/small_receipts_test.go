package mailstream

import (
	"testing"
	"time"
)

func TestSmallReceiptCollisionAndRetry(t *testing.T) {
	var r smallReceipts
	now := time.Unix(42, 0)
	if !r.needed(1, false, now) || r.needed(1, true, now.Add(249*time.Millisecond)) || !r.needed(1, true, now.Add(250*time.Millisecond)) {
		t.Fatal("duplicate stretched the suppression window")
	}
	if !r.needed(1, true, now.Add(1000*time.Millisecond)) {
		t.Fatal("real retry lost its receipt")
	}
	if !r.needed(1+uint64(len(r)), true, now.Add(time.Second)) || !r.needed(1, true, now.Add(time.Second)) {
		t.Fatal("collision discarded a receipt")
	}
	if !r.needed(1, false, now.Add(time.Second)) || !r.needed(1, true, now) {
		t.Fatal("unseen record or clock reversal")
	}
}
