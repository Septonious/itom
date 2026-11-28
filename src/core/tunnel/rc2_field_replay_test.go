package tunnel

import (
	"itom.local/mailstream"
	"testing"
	"time"
)

// RC2 ingress capture 19:05:35–43 UTC on 2026-11-28. All eight paths
// were productive and fresh, while the sender held 21–24 MB of unsent
// records and up to 6.76 MB in writer queues. Retries were a small fraction
// of newly delivered bytes. A binary "any retry" veto prevented all spare
// capacity probes. This is a controller replay, not a throughput simulator.
func TestRC2FieldReplayProductiveDownloadCanProbeSpare(t *testing.T) {
	a, _ := storageFixture(t)
	at := time.Unix(1000, 0)
	rows := []struct {
		delivered, received, retries uint64
		outstanding, unsent, queued  int
		rtt                          int64
	}{
		{20942178, 109242, 23, 39025920, 24717440, 1927494, 319},
		{68323898, 111100, 51, 44960608, 21103388, 6621018, 214},
		{116823444, 111938, 71, 47200332, 23377464, 6757119, 163},
		{166702254, 112658, 88, 48069296, 23910676, 5616315, 206},
	}
	for i, row := range rows {
		m := adaptiveSnapshot(a, "one", 0)
		for j := range m.Lines {
			if m.Lines[j].Allocated {
				m.Lines[j].QueuedMIMEBytes = row.queued / 8
				m.Lines[j].IMAPLatencyMillis = 4
			}
		}
		s := mailstream.Snapshot{BulkDelivered: row.delivered, ReceivedPayload: row.received, Retransmissions: row.retries, BulkOutstanding: uint64(row.outstanding), UnsentBulkBytes: row.unsent, InteractiveReceiptRTTMS: row.rtt, InteractiveReceiptMinRTTMS: 115}
		changed := a.observeDemand("one", m, s, at.Add(time.Duration(i)*2*time.Second))
		if i < 3 && changed {
			t.Fatal("expansion before sustained evidence")
		}
	}
	if got := len(a.grant("one")); got != 9 {
		t.Fatalf("productive field download never probed spare capacity: %d", got)
	}
}

func TestRC2FieldReplayRetryDominanceStillBlocksExpansion(t *testing.T) {
	for _, tc := range []struct {
		name           string
		bytes, retries uint64
		rtt            int64
	}{{"retry amplification", 200000, 10, 180}, {"shared control congestion", 50000000, 1, 800}, {"no forward progress", 0, 1, 180}} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := storageFixture(t)
			at := time.Unix(1000, 0)
			for i := 0; i < 5; i++ {
				m := adaptiveSnapshot(a, "one", 200000)
				s := mailstream.Snapshot{BulkDelivered: uint64(i) * tc.bytes, Retransmissions: uint64(i) * tc.retries, BulkOutstanding: 32 << 20, UnsentBulkBytes: 16 << 20, InteractiveReceiptRTTMS: tc.rtt, InteractiveReceiptMinRTTMS: 115}
				a.observeDemand("one", m, s, at.Add(time.Duration(i)*2*time.Second))
			}
			if got := len(a.grant("one")); got != 8 {
				t.Fatal("unsafe expansion", got)
			}
		})
	}
}
