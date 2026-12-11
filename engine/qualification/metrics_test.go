package qualification

import (
	"testing"
	"time"
)

func ms(i int) time.Duration { return time.Duration(i) * time.Millisecond }
func limits() Limits         { return Limits{150, ms(150), ms(200), ms(200), 5 * time.Second, 3} }
func trial(seed int64) Trial {
	return Trial{Source: "fixture-source", Fixture: "home-v1", Seed: seed, Window: 10 * time.Second, Upload: 200000000, Download: 200000000, RTTs: []time.Duration{ms(80), ms(100), ms(120)}, ExpectedProbes: 3, Ramp: 2 * time.Second}
}
func TestRTTNearestRank(t *testing.T) {
	a := make([]time.Duration, 100)
	for i := range a {
		a[i] = ms(100 - i)
	}
	d, e := RTT(a)
	if e != nil || d.Min != ms(1) || d.Median != ms(50) || d.P95 != ms(95) || d.P99 != ms(99) || d.Max != ms(100) {
		t.Fatalf("%+v %v", d, e)
	}
	if a[0] != ms(100) {
		t.Fatal("input mutated")
	}
}
func TestQualificationReceiverRate(t *testing.T) {
	v := Evaluate(trial(1), limits())
	if len(v.Failures) != 0 || v.UpMbps != 160 || v.DownMbps != 160 {
		t.Fatalf("%+v", v)
	}
}
func TestQualificationRejectsIncompleteEvidence(t *testing.T) {
	cases := map[string]func(*Trial){"missing": func(x *Trial) { x.RTTs = nil }, "timeout": func(x *Trial) { x.ExpectedProbes++ }, "tail": func(x *Trial) { x.RTTs[2] = ms(201) }, "direction": func(x *Trial) { x.Upload = 1 }, "integrity": func(x *Trial) { x.IntegrityErrors = 1 }, "ramp": func(x *Trial) { x.Ramp = 6 * time.Second }, "provenance": func(x *Trial) { x.Source = "" }}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			x := trial(1)
			modify(&x)
			if v := Evaluate(x, limits()); len(v.Failures) == 0 {
				t.Fatal("invalid trial passed")
			}
		})
	}
}
func TestAllRepeatsMustPass(t *testing.T) {
	ts := []Trial{trial(1), trial(2), trial(3)}
	if e := Repeated(ts, limits()); e != nil {
		t.Fatal(e)
	}
	ts[1].Download = 1
	if Repeated(ts, limits()) == nil {
		t.Fatal("bad trial averaged away")
	}
	ts[1] = trial(1)
	if Repeated(ts, limits()) == nil {
		t.Fatal("duplicate seed accepted")
	}
	ts[1] = trial(2)
	ts[1].Fixture = "other"
	if Repeated(ts, limits()) == nil {
		t.Fatal("unmatched fixture accepted")
	}
}

func TestMatchedComparison(t *testing.T) {
	a, b := trial(1), trial(1)
	a.Source = "old"
	b.Source = "new"
	a.Upload = 100000000
	if e := MatchedPair(a, b); e != nil {
		t.Fatal(e)
	} // slow baseline is not an evidence failure
	b.Seed = 2
	if MatchedPair(a, b) == nil {
		t.Fatal("different seeds accepted")
	}
	b.Seed = 1
	b.RTTs = nil
	if MatchedPair(a, b) == nil {
		t.Fatal("missing samples accepted")
	}
}
