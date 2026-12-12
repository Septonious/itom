package qualification

import (
	"math"
	"strings"
	"testing"
	"time"
)

func demandFixture(t *testing.T) (Campaign, Evidence, []DemandSample) {
	t.Helper()
	c, e := campaignFixture(t)
	var samples []DemandSample
	phase := 0
	for i, v := range e.Intervals {
		if v.Start >= c.Workloads[phase].Until {
			phase++
		}
		w := c.Workloads[phase]
		makeDir := func(o Offer) DirectionDemand {
			if o.Streams == 0 {
				return DirectionDemand{}
			}
			n := v.Up
			if !o.Saturated {
				n = finiteBudget(o, w.UnitBytes, v.Start+e.Step-w.At) - finiteBudget(o, w.UnitBytes, v.Start-w.At)
			} else {
				n = n / w.UnitBytes * w.UnitBytes
			}
			return DirectionDemand{Generated: n, ReadyThroughout: o.Saturated, Delivered: []OriginDelivery{{phase, n}}}
		}
		up, down := makeDir(w.Up), makeDir(w.Down)
		e.Intervals[i].Up = up.Generated
		e.Intervals[i].Down = down.Generated
		samples = append(samples, DemandSample{v.Start, up, down})
	}
	return c, e, samples
}
func TestObservedCampaignComplete(t *testing.T) {
	c, e, s := demandFixture(t)
	r, err := GateDemand(c, e, s)
	if err != nil || r.Up[1].Generated != 249856 || r.Up[1].ByDeadline != 249856 {
		t.Fatal(r, err)
	}
	if _, err = GateObservedCampaign(c, e, admissionFixture(c, e), s, campaignPolicy); err != nil {
		t.Fatal(err)
	}
}
func TestDemandRejectsMissingFiniteWork(t *testing.T) {
	c, e, s := demandFixture(t)
	s[1].Up = DirectionDemand{}
	e.Intervals[1].Up = 0
	if _, err := GateCampaign(c, e, campaignPolicy); err != nil {
		t.Fatal("metric-only fixture should reproduce old gap", err)
	}
	if _, err := GateDemand(c, e, s); err == nil {
		t.Fatal("missing finite workload accepted")
	}
}
func TestDemandRejectsLateFiniteAndMiscreditedBytes(t *testing.T) {
	c, e, s := demandFixture(t)
	late := s[1].Up.Generated
	s[1].Up.Delivered = nil
	e.Intervals[1].Up = 0
	s[2].Up.Delivered = append([]OriginDelivery{{1, late}}, s[2].Up.Delivered...)
	if _, err := InspectDemand(c, e, s); err != nil {
		t.Fatal("valid late evidence rejected", err)
	}
	if _, err := GateDemand(c, e, s); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatal("late finite workload passed", err)
	}
	e.Intervals[2].Up += late
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("late bytes credited to later phase")
	}
}
func TestDemandRejectsUnreadySourceAndFabricatedSink(t *testing.T) {
	c, e, s := demandFixture(t)
	s[2].Up.ReadyThroughout = false
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("unready saturated source accepted")
	}
	c, e, s = demandFixture(t)
	s[2].Up.Delivered[0].Bytes++
	e.Intervals[2].Up++
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("sink exceeds offered bytes")
	}
}
func TestDemandRejectsDuplicateOriginAndMissingGrid(t *testing.T) {
	c, e, s := demandFixture(t)
	s[2].Up.Delivered = append(s[2].Up.Delivered, s[2].Up.Delivered[0])
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("duplicate origin accepted")
	}
	c, e, s = demandFixture(t)
	if _, err := InspectDemand(c, e, s[:len(s)-1]); err == nil {
		t.Fatal("missing sample accepted")
	}
	c, e, s = demandFixture(t)
	s[2].Start++
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("wrong clock accepted")
	}
}
func TestDemandRejectsOverflowAndUndrainedPayload(t *testing.T) {
	c, e, s := demandFixture(t)
	s[2].Up.Generated = math.MaxUint64 / 65536 * 65536
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("source overflow accepted")
	}
	c, e, s = demandFixture(t)
	s[2].Up.Generated += 65536
	if _, err := GateDemand(c, e, s); err == nil {
		t.Fatal("undrained payload accepted")
	}
}
func TestFiniteBudgetLargeAndFractional(t *testing.T) {
	o := Offer{Streams: 1, OfferedBPS: 100_000_000_000}
	if n := finiteBudget(o, 1, 24*time.Hour); n != 1_080_000_000_000_000 {
		t.Fatal(n)
	}
	o.OfferedBPS = 9
	if finiteBudget(o, 2, time.Second) != 0 || finiteBudget(o, 2, 2*time.Second) != 2 {
		t.Fatal("wrong cumulative rounding")
	}
}

func TestDemandRejectsFiniteOfferBelowOneUnit(t *testing.T) {
	c, e, s := demandFixture(t)
	c.Workloads[1].Up.OfferedBPS = 1
	e.FixtureSHA, _ = c.SHA256()
	s[1].Up = DirectionDemand{}
	e.Intervals[1].Up = 0
	if _, err := InspectDemand(c, e, s); err == nil {
		t.Fatal("empty nominal workload accepted")
	}
}
