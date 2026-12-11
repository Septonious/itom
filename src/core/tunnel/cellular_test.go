package tunnel

import (
	mailstream "itom.local/mailstream"
	"testing"
	"time"
)

func TestRC12ObserverRelativeQuality(t *testing.T) {
	var o capacityObserver
	now := time.Unix(1000, 0)
	mail := mailstream.MailSnapshot{Lines: []mailstream.MailAccountSnapshot{{Allocated: true, Ready: true, Data: true, Writer: true, ControlWriter: true, IMAPLatencyFresh: true, IMAPLatencyMillis: 40}, {Allocated: true, Ready: true, Data: true, Writer: true, ControlWriter: true, IMAPLatencyFresh: true, IMAPLatencyMillis: 40}}}
	for i := 0; i < 5; i++ {
		now = now.Add(time.Second)
		for j := range mail.Lines {
			mail.Lines[j].IMAPLatencyAtMS = now.UnixMilli()
		}
		got := o.observe(now, mail, mailstream.Snapshot{}, 260, now.UnixMilli())
		if got.Healthy != (i == 4) {
			t.Fatalf("window %d: %+v", i, got)
		}
	}
	got := o.observe(now.Add(4*time.Second), mail, mailstream.Snapshot{}, 260, now.UnixMilli())
	if got.Fresh || got.Healthy {
		t.Fatal(got)
	}
}

// RC13's sustained fixture exposed a recovery with no pending carrier data
// but several MiB of unadvertised stream consumption credit. That credit is
// NOT an outstanding APPEND and must not block idle return forever.
func TestRC13ObserverResidualCreditAndDrain(t *testing.T) {
	now := time.Unix(1000, 0)
	mail := mailstream.MailSnapshot{}
	cases := []struct {
		name          string
		snap          mailstream.Snapshot
		demand, quiet bool
	}{
		{"residual-credit", mailstream.Snapshot{BulkOutstanding: 3 << 20, PendingBytes: 174, DeliveryFlight: 105}, false, true},
		{"actual-backlog", mailstream.Snapshot{BulkOutstanding: 5 << 20, PendingBytes: 3 << 20, DeliveryFlight: 1 << 20}, true, false},
		{"window-constrained-backlog", mailstream.Snapshot{BulkOutstanding: 3 << 20, PendingBytes: 1 << 20, DeliveryFlight: 768 << 10, BulkWindowLimited: true}, true, false},
		{"draining-flight", mailstream.Snapshot{BulkOutstanding: 3 << 20, PendingBytes: 1 << 20, DeliveryFlight: 1 << 20, BulkWindowLimited: true}, false, false},
		{"unread-data", mailstream.Snapshot{BulkOutstanding: 3 << 20, ReceiveBuffered: 64 << 10}, false, false},
	}
	for _, x := range cases {
		t.Run(x.name, func(t *testing.T) {
			var o capacityObserver
			got := o.observe(now, mail, x.snap, 0, 0)
			if got.Demand != x.demand || got.Quiet != x.quiet {
				t.Fatalf("want demand/quiet %v/%v, got %+v", x.demand, x.quiet, got)
			}
		})
	}
	var o capacityObserver
	o.observe(now, mail, mailstream.Snapshot{BulkDeliveredBytes: 1000}, 0, 0)
	got := o.observe(now.Add(time.Second), mail, mailstream.Snapshot{BulkDeliveredBytes: 9_000_000, BulkOutstanding: 3 << 20}, 0, 0)
	if got.Demand || got.Quiet || !got.Progress {
		t.Fatal("draining delivery incorrectly demands expansion or is quiet", got)
	}
}

// Mode debounce: switch away from Hybrid fast (protect a congested client),
// return to Hybrid only after the improvement holds.
func TestCarrierModeHysteresis(t *testing.T) {
	var st capacityState
	now := time.Unix(5000, 0)
	// Default is Hybrid.
	if m := st.updateMode(now, mailstream.CarrierHybrid); m != mailstream.CarrierHybrid {
		t.Fatalf("default mode should be hybrid, got %d", m)
	}
	// Leaving Hybrid: first tick arms, second tick within the 1s hold confirms.
	if m := st.updateMode(now, mailstream.CarrierDNSOnly); m != mailstream.CarrierHybrid {
		t.Fatalf("first observation must not switch yet, got %d", m)
	}
	now = now.Add(1200 * time.Millisecond)
	if m := st.updateMode(now, mailstream.CarrierDNSOnly); m != mailstream.CarrierDNSOnly {
		t.Fatalf("sustained target should switch away from hybrid, got %d", m)
	}
	// Returning to Hybrid waits the longer 3s hold.
	now = now.Add(time.Second)
	st.updateMode(now, mailstream.CarrierHybrid) // arm
	now = now.Add(1500 * time.Millisecond)
	if m := st.updateMode(now, mailstream.CarrierHybrid); m != mailstream.CarrierDNSOnly {
		t.Fatalf("recovery must not flip back before the hold, got %d", m)
	}
	now = now.Add(2 * time.Second)
	if m := st.updateMode(now, mailstream.CarrierHybrid); m != mailstream.CarrierHybrid {
		t.Fatalf("sustained recovery should return to hybrid, got %d", m)
	}
	// A target that does not persist is dropped (no flap).
	now = now.Add(time.Second)
	st.updateMode(now, mailstream.CarrierIMAPOnly) // arm
	now = now.Add(200 * time.Millisecond)
	if m := st.updateMode(now, mailstream.CarrierHybrid); m != mailstream.CarrierHybrid {
		t.Fatalf("transient target must not switch, got %d", m)
	}
}
