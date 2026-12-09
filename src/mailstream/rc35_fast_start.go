package mailstream

import "time"

// A small cold-start probe is allowed only on fresh paired command and
// publication observations with a healthy independent mail control receipt.
// Low idle RTT alone is not evidence of bandwidth. The probe never seeds a
// rate, never increases the physical grant and is bounded to one second and
// four MiB of receipt-funded flight.
func (c *rc35DeliveryController) fastStartupEvidence(now time.Time) bool {
 if !rc35FastStartEnabled || !rc35StartupEnabled || c.draining {return false}
 o:=c.provider
 l:=&c.lanes[0]
 return rc35Fresh(o.at,now,750*time.Millisecond) && o.accounts>=4 &&
  o.command>0 && o.command<=35*time.Millisecond &&
  o.tagged>0 && o.tagged<=100*time.Millisecond &&
  rc35Fresh(l.controlAt,now,750*time.Millisecond) &&
  l.controlBase>0 && l.controlMean>0 && l.controlMean<=150*time.Millisecond &&
  l.controlMean<=l.controlBase+max(35*time.Millisecond,l.controlBase/3)
}
func (c *rc35DeliveryController) fastStartupActive(now time.Time) bool {
 return !c.fastStartupUntil.IsZero() && now.Before(c.fastStartupUntil) &&
  c.evidenceAt.IsZero() && c.fastStartupEvidence(now)
}
