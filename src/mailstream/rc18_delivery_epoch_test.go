package mailstream

import (
 "testing"
 "time"
)

func TestRC18DelayedReceiptDoesNotRestartActiveFlight(t *testing.T) {
 now := time.Unix(100, 0)
 w := deliveryWindow{adaptive: true, last: now, start: now, base: 100*time.Millisecond, limit: 4<<20, rate: 4_000_000, ratePeak: 4_000_000, ratePeakAt: now, bulkFlight: 2<<20, flight: 2<<20}
 mark := w.sent(64<<10, now.Add(100*time.Millisecond), true)
 w.delivered(64<<10, 1100*time.Millisecond, now.Add(1200*time.Millisecond), true, mark)
 if w.bulkEpochResets != 0 { t.Fatal("active flight mistaken for idle") }
 if w.bulkFlight == 0 { t.Fatal("fixture did not retain active flight") }
 w.bulkFlight, w.flight = 0, 0
 at := now.Add(10*time.Second)
 mark = w.sent(64<<10, at, true)
 w.delivered(64<<10, 120*time.Millisecond, at.Add(120*time.Millisecond), true, mark)
 if w.bulkEpochResets != 1 || w.newBulkEpoch { t.Fatal("genuine idle failed to reset once") }
}

func TestRC18IdleProviderTailDoesNotEraseLearnedWindow(t *testing.T) {
 now := time.Unix(100, 0)
 w := deliveryWindow{adaptive: true, last: now, limit: 8<<20, rate: 4_000_000, base: 150*time.Millisecond, saturatedBase: 350*time.Millisecond, bulkRTT: 900*time.Millisecond, controlBase: 100*time.Millisecond}
 w.observeInteractive(990*time.Millisecond, now)
 if w.idleControlTails != 1 || w.pacer.guarded || w.limit != 8<<20 { t.Fatalf("idle control stall erased capacity: %+v", w) }
 if w.allowanceAt(now) >= w.limit { t.Fatal("temporary safety protection missing") }
 if w.allowanceAt(now.Add(3*time.Second)) != w.limit { t.Fatal("expired guard waited for another receipt") }
}

func TestRC18RelativeGuardExpiryUsesCurrentTime(t *testing.T) {
 now := time.Unix(100, 0)
 w := deliveryWindow{adaptive:true, last:now, controlAt:now, limit:8<<20, rate:5_000_000, base:200*time.Millisecond, saturatedBase:400*time.Millisecond, queueGuardUntil:now.Add(time.Second)}
 if w.allowanceAt(now) >= w.limit { t.Fatal("relative flight cap missing") }
 if w.allowanceAt(now.Add(2*time.Second)) != w.limit { t.Fatal("expired relative cap stuck on sample clock") }
}
