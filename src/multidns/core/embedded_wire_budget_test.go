package core

import (
	"testing"
	"time"
)

func TestEmbeddedDirectionalQueryBudget(t *testing.T) {
	for _, tc := range []struct{ up, down, want int }{
		{160, 608, 2055}, {256, 608, 2055}, {384, 608, 1627}, {608, 608, 1027},
		{160, 256, 3906}, {0, 608, 0}, {608, 0, 0},
	} {
		got := EmbeddedQueryRate(tc.up, tc.down)
		if got != tc.want {
			t.Fatalf("rate %d/%d = %d, want %d", tc.up, tc.down, got, tc.want)
		}
		if got*tc.up*8 > EmbeddedUploadBPS || got*tc.down*8 > EmbeddedDownloadBPS {
			t.Fatal("directional ceiling")
		}
	}
}

func TestEmbeddedFastDataReservation(t *testing.T) {
	for _, tc := range []struct{ capacity, now, mean, hard, reserve, data int64 }{
		{800000, 200000, 200000, EmbeddedUploadBPS, 500000, 300000},
		{800000, 600000, 200000, EmbeddedUploadBPS, 800000, 0},
		{400000, 100000, 100000, EmbeddedUploadBPS, 400000, 0},
		{0, 100000, 100000, EmbeddedUploadBPS, 0, 0},
		{3000000, 200000, 200000, EmbeddedUploadBPS, 500000, 2050000},
		{9000000, 200000, 200000, EmbeddedDownloadBPS, 500000, 6550000},
	} {
		reserve, data := EmbeddedFastDataAllowance(tc.capacity, tc.now, tc.mean, tc.hard)
		if reserve != tc.reserve || data != tc.data {
			t.Fatalf("%+v got reserve %d data %d", tc, reserve, data)
		}
	}
}

func TestEmbeddedWireBudgetNoHeap(t *testing.T) {
	now := time.Now()
	var next time.Time
	if n := testing.AllocsPerRun(1000, func() {
		now = now.Add(2 * time.Millisecond)
		_ = EmbeddedQueryRate(288, EmbeddedMaxResponseCharge)
		_ = AdmitEmbeddedWire(now, &next, 288, EmbeddedUploadBPS)
		_, _ = EmbeddedFastDataAllowance(800000, 200000, 200000, EmbeddedUploadBPS)
	}); n != 0 {
		t.Fatal("budget allocations", n)
	}
}

func BenchmarkEmbeddedWireBudget(b *testing.B) {
	now := time.Now()
	var next time.Time
	b.ReportAllocs()
	for range b.N {
		now = now.Add(2 * time.Millisecond)
		_ = EmbeddedQueryRate(288, EmbeddedMaxResponseCharge)
		_ = AdmitEmbeddedWire(now, &next, 288, EmbeddedUploadBPS)
		_, _ = EmbeddedFastDataAllowance(800000, 200000, 200000, EmbeddedUploadBPS)
	}
}
