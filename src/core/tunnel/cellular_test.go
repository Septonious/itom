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
