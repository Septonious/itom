package mailstream

import (
	"testing"
	"time"
)

func TestDNSFeedbackAuthorityBoundedJitterBurst(t *testing.T) {
	now:=time.Now()
	var next time.Time
	for range 3 {
		if !admitFeedbackWire(now,&next) {t.Fatal("resolver arrival jitter rejected")}
	}
	if admitFeedbackWire(now,&next) {t.Fatal("unbounded instantaneous burst")}
	if !admitFeedbackWire(now.Add(feedbackAuthorityInterval),&next) {t.Fatal("budget did not recover")}
	var budget time.Time
	count:=0
	for i:=range 1000 {
		at:=now.Add(time.Duration(i)*time.Millisecond)
		for range 5 {if admitFeedbackWire(at,&budget){count++}}
	}
	if count<48 || count>51 {t.Fatal("incorrect one-second aggregate envelope",count)}
	if count*2*(512+96)*8>500000 {t.Fatal("estimated authority budget exceeded",count)}
}
