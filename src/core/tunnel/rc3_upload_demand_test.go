package tunnel

import (
	"itom.local/mailstream"
	"testing"
	"time"
)

// Client capture from 19:05:50–19:06:02 UTC. This replay verifies the
// directional admission logic, not a prediction of real-world throughput.
// Retries are a conservative interval upper bound: measured early-repair
// wire bytes plus max-record charges for all remaining retries, including
// possible control retries. RC3 reports actual retransmitted bulk bytes.
func TestRC3FieldUploadGrantRequiresFreshProductivePeer(t *testing.T) {
	rows := []mailstream.SenderDemand{
		{Sequence: 1, Delivered: 10162427, Retries: 0, Unsent: 26994584, Queued: 3435914},
		{Sequence: 2, Delivered: 46080724, Retries: 426738, Unsent: 26950146, Queued: 6785851},
		{Sequence: 3, Delivered: 59843420, Retries: 1148910 + 4*mailstream.MaxRecordWireBytes, Unsent: 18546690, Queued: 4654198},
		{Sequence: 4, Delivered: 87745520, Retries: 1280214 + 27*mailstream.MaxRecordWireBytes, Unsent: 29334572, Queued: 5956054},
		{Sequence: 5, Delivered: 108581774, Retries: 1706952 + 31*mailstream.MaxRecordWireBytes, Unsent: 13811234, Queued: 4017437},
		{Sequence: 6, Delivered: 129886662, Retries: 1772604 + 33*mailstream.MaxRecordWireBytes, Unsent: 17618662, Queued: 5116407},
	}
	for _, tc := range []struct {
		name                         string
		stale, idle, empty, dominant bool
		want                         bool
	}{
		{name: "productive upload", want: true}, {name: "stale report", stale: true}, {name: "no observed inbound progress", idle: true}, {name: "no writer pressure", empty: true}, {name: "retry dominated", dominant: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := storageFixture(t)
			at := time.Unix(100, 0)
			for i, d := range rows {
				m := adaptiveSnapshot(a, "one", 0)
				rx := d.Delivered
				if tc.stale {
					d = rows[0]
				}
				if tc.idle {
					rx = 0
				}
				if tc.empty {
					d.Queued = 0
				}
				if tc.dominant {
					d.Retries = uint64(i) * 100000000
				}
				s := mailstream.Snapshot{PeerUpload: d, PeerUploadFresh: true, ReceivedPayload: rx, InteractiveReceiptRTTMS: 180, InteractiveReceiptMinRTTMS: 111}
				if a.observeDemand("one", m, s, at.Add(time.Duration(i)*2*time.Second)) {
					break
				}
			}
			if got := len(a.grant("one")) > 8; got != tc.want {
				t.Fatalf("expansion=%v want=%v", got, tc.want)
			}
		})
	}
}
