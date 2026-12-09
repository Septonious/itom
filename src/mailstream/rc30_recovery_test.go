package mailstream

import (
	"testing"
	"time"
	md "github.com/Septonious/multidns/core"
)

func TestDNSFeedbackAuthorityBoundedJitterBurst(t *testing.T) {
	now:=time.Now()
	var next time.Time
	for range 3 {
		if !md.AdmitEmbeddedWire(now,&next,md.EmbeddedMaxResponseCharge,md.EmbeddedUploadBPS) {t.Fatal("resolver arrival jitter rejected")}
	}
	if md.AdmitEmbeddedWire(now,&next,md.EmbeddedMaxResponseCharge,md.EmbeddedUploadBPS) {t.Fatal("unbounded instantaneous burst")}
	for _,bps:=range []int{md.EmbeddedUploadBPS,md.EmbeddedDownloadBPS} {
		var budget time.Time
		var bytes int64
		for i:=range 10000 {
			at:=now.Add(time.Duration(i)*100*time.Microsecond)
			for _,charge:=range []int{160,384,608,256} {
				if md.AdmitEmbeddedWire(at,&budget,charge,bps){bytes+=int64(charge)}
			}
		}
		if bytes*8>int64(bps)+3*md.EmbeddedMaxResponseCharge*8 || bytes*8<int64(bps)*95/100 {t.Fatal("incorrect directional byte budget",bps,bytes)}
	}
}
