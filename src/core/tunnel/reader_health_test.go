package tunnel

import (
	"testing"
	"time"

	"itom.local/mailstream"
)

func TestServiceSplitCannotShrinkOrExpandWholeGrant(t *testing.T) {
	var o capacityObserver
	now := time.Unix(100, 0)
	observe := func(cmd, pub []int64, app int64, pressure bool) (bool, bool, int64) {
		now = now.Add(time.Second)
		var m mailstream.MailSnapshot
		for i, d := range cmd {
			l := mailstream.MailAccountSnapshot{Allocated: true, Ready: true, Data: true, Writer: true, ControlWriter: true,
				IMAPLatencyFresh: true, IMAPLatencyMillis: d, IMAPLatencyAtMS: now.UnixMilli(),
				ControlPublicationMeanUS: pub[i] * 1000, ControlPublicationAtMS: now.UnixMilli(), PeerStoragePressure: pressure}
			m.Lines = append(m.Lines, l)
		}
		got := o.observe(now, m, mailstream.Snapshot{}, app, now.UnixMilli())
		return got.Healthy, got.Congested, got.CommandP95
	}
	fast := []int64{6, 7, 7, 6, 6, 7, 6, 7}
	pub := []int64{65, 65, 65, 65, 65, 65, 65, 65}
	for range 6 {
		observe(fast, pub, 155, false)
	}
	split := []int64{6, 135, 7, 6, 187, 108, 6, 142}
	if healthy, bad, p95 := observe(split, pub, 155, false); healthy || bad || p95 != 187 {
		t.Fatal("split misclassified", healthy, bad, p95)
	}
	if healthy, bad, _ := observe(fast, []int64{65, 65, 65, 410, 65, 65, 65, 65}, 155, false); healthy || bad {
		t.Fatal("writer split")
	}
	if _, bad, _ := observe(split, pub, 260, false); !bad {
		t.Fatal("application congestion missed")
	}
	if _, bad, _ := observe(split, pub, 155, true); !bad {
		t.Fatal("pressure masked")
	}
	if _, bad, _ := observe([]int64{100, 92, 91, 97, 96, 102, 111, 120}, pub, 155, false); !bad {
		t.Fatal("shared rise missed")
	}
	if healthy, bad, _ := observe(fast, pub, 155, false); !healthy || bad {
		t.Fatal("recovery missed")
	}
}
