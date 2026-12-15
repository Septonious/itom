package main

import (
	"sync"
	"testing"
	"time"
)

func TestCellularDirectionAndTransitionAccounting(t *testing.T) {
	origin := time.Unix(1, 0)
	cell := cellularCycle{origin: origin}
	for _, tc := range []struct {
		name   string
		offset time.Duration
		bytes  int
		down   bool
		want   time.Duration // finish relative to origin, before propagation
	}{
		{"uplink-before", 0, 1000, false, 800 * time.Microsecond},
		{"downlink-before", 0, 1000, true, 400 * time.Microsecond},
		{"exact-boundary", 2999 * time.Millisecond, 2500, true, 3 * time.Second},
		{"start-at-boundary", 3 * time.Second, 1000, true, 3008 * time.Millisecond},
		{"both-boundaries-down", 2500 * time.Millisecond, 2_000_000, true, 6150 * time.Millisecond},
		{"both-boundaries-up", 2500 * time.Millisecond, 2_000_000, false, 6800 * time.Millisecond},
		{"sub-bit-boundary", 6*time.Second - time.Nanosecond, 1, true, 6*time.Second + 400*time.Nanosecond},
		{"cycle-wrap", 8999 * time.Millisecond, 5000, true, 9001 * time.Millisecond},
	} {
		if got := cell.finish(origin.Add(tc.offset), tc.bytes, tc.down).Sub(origin); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// 20 ns at 1 Mbps serves 0.02 bit. At 20 Mbps the remaining
	// 7.98 bits take exactly 399 ns; discarding the fraction costs 1 ns.
	begin := origin.Add(6*time.Second - 20*time.Nanosecond)
	if got := cell.finish(begin, 1, true).Sub(origin); got != 6*time.Second+399*time.Nanosecond {
		t.Errorf("lost fractional bit at recovery: %v", got)
	}
}

func TestCellularCycleStartsOnceAfterSetupAndPreservesDebt(t *testing.T) {
	now := time.Unix(1, 0)
	n := network{cell: &cellularCycle{}}
	n.startCellularCycle("idle", now)
	if !n.cell.origin.IsZero() {
		t.Fatal("cycle started during idle")
	}
	if got := n.scheduleCellular(1000, false, now).Sub(now); got != 15*time.Millisecond+800*time.Microsecond {
		t.Fatal("wrong pre-load RTT or rate", got)
	}
	n.startCellularCycle("download", now)
	origin := n.cell.origin
	if origin != n.readNext {
		t.Fatal("moved outstanding reservation", origin, n.readNext)
	}
	for _, tc := range []struct {
		offset    time.Duration
		rttMillis int64
	}{{0, 30}, {3 * time.Second, 200}, {6 * time.Second, 50}, {9 * time.Second, 30}, {12 * time.Second, 200}} {
		at := origin.Add(tc.offset)
		if got := n.scheduleCellular(0, true, at).Sub(at); got != time.Duration(tc.rttMillis)*time.Millisecond/2 {
			t.Fatalf("offset %v added %v, want half raw RTT %dms", tc.offset, got, tc.rttMillis)
		}
	}
	n.startCellularCycle("upload", origin.Add(10*time.Second))
	if n.cell.origin != origin {
		t.Fatal("phase marker restarted capacity cycle")
	}
}

func TestCellularConcurrentSocketReservationsShareEachDirection(t *testing.T) {
	// Reserve ahead of wall time to make simultaneous schedule calls independent
	// of test-host timing. This uses exactly the callback shared by all sockets.
	origin := time.Now().Add(time.Hour)
	n := network{cell: &cellularCycle{origin: origin}, readNext: origin, writeNext: origin}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n.schedule(1000, false)
			n.schedule(1000, true)
		}()
	}
	wg.Wait()
	if got, want := n.readNext.Sub(origin), 16*800*time.Microsecond; got != want {
		t.Errorf("uplink %v, want %v", got, want)
	}
	if got, want := n.writeNext.Sub(origin), 16*400*time.Microsecond; got != want {
		t.Errorf("downlink %v, want %v", got, want)
	}
}
