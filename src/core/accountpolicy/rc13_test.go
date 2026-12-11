package accountpolicy

import (
	"testing"
	"time"
)

func rc13Observation(now time.Time, ready int, healthy bool) Observation {
	return Observation{Fresh: true, Ready: ready, BaselineSamples: 6, QualityAtMS: now.UnixMilli(), Healthy: healthy, Congested: !healthy, ExcessMS: 20}
}

// The endpoints need not be simultaneously healthy. The trial is limited to
// two accounts and starts only on actual demand/progress and fresh evidence.
func TestRC13IndependentPreloadHealth(t *testing.T) {
	now := time.Unix(1000, 0)
	var p Controller
	l, r := rc13Observation(now, 8, true), rc13Observation(now, 8, false)
	p.Decide(now, 8, 8, 15, l, r, false)
	now = now.Add(time.Second)
	l, r = rc13Observation(now, 8, false), rc13Observation(now, 8, true)
	p.Decide(now, 8, 8, 15, l, r, false)
	now = now.Add(12 * time.Second)
	l, r = rc13Observation(now, 8, false), rc13Observation(now, 8, false)
	l.Demand, l.Progress, l.Rate, l.Queue = true, true, 10_000_000, 10_000_000
	if d := p.Decide(now, 8, 8, 15, l, r, false); d.Target != 8 {
		t.Fatal(d)
	}
	now = now.Add(time.Second)
	l.QualityAtMS, r.QualityAtMS = now.UnixMilli(), now.UnixMilli()
	if d := p.Decide(now, 8, 8, 15, l, r, false); d.Target != 10 || d.Reason != "EXPLORE_TRIAL" {
		t.Fatal(d)
	}
	// Never initiate another enlargement during a prepared but uncommitted grant.
	if d := p.Decide(now.Add(time.Second), 8, 8, 15, l, r, true); d.Target != 8 || d.Reason != "TRANSITION" {
		t.Fatal(d)
	}
	l.Ready, r.Ready = 10, 10
	l.Rate, l.Queue = 12_000_000, 8_000_000
	for i := 2; i <= 5; i++ {
		at := now.Add(time.Duration(i) * time.Second)
		l.QualityAtMS, r.QualityAtMS = at.UnixMilli(), at.UnixMilli()
		d := p.Decide(at, 10, 8, 15, l, r, false)
		if d.Target != 10 || (i == 5 && d.Reason != "TRIAL_RETAINED") {
			t.Fatal(i, d)
		}
	}
}

func TestRC13TrialRejectsStaleAndResourceFaults(t *testing.T) {
	for _, mode := range []string{"expired", "unchanged", "no-new-quality", "severe", "latency", "no-gain"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Unix(2000, 0)
			var p Controller
			l := rc13Observation(now, 8, true)
			l.Demand, l.Progress, l.Rate, l.Queue = true, true, 10_000_000, 10_000_000
			r := l
			p.Decide(now, 8, 8, 15, l, r, false)
			now = now.Add(time.Second)
			l.QualityAtMS, r.QualityAtMS = now.UnixMilli(), now.UnixMilli()
			if d := p.Decide(now, 8, 8, 15, l, r, false); d.Target != 12 {
				t.Fatal(d)
			}
			now = now.Add(time.Second)
			l.Ready, r.Ready = 12, 12
			l.QualityAtMS, r.QualityAtMS = now.UnixMilli(), now.UnixMilli()
			if d := p.Decide(now, 12, 8, 15, l, r, false); d.Reason != "TRIAL_LEARN" {
				t.Fatal(d)
			}
			if mode != "no-gain" {
				l.Rate, r.Rate = 12_000_000, 12_000_000
			}
			if mode == "severe" {
				l.Severe = true
			}
			if mode == "latency" {
				r.ExcessMS = 55
			}
			var d Decision
			for i := 1; i <= 9; i++ {
				at := now.Add(time.Duration(i) * time.Second)
				if mode == "expired" || mode == "unchanged" {
					d = p.NoNewPeer(at, 12, 15, mode == "expired", l)
				} else {
					if mode != "no-new-quality" {
						l.QualityAtMS, r.QualityAtMS = at.UnixMilli(), at.UnixMilli()
					}
					d = p.Decide(at, 12, 8, 15, l, r, false)
				}
				if d.Target == 8 {
					break
				}
			}
			if d.Target != 8 {
				t.Fatal("trial not rolled back", d)
			}
			if d := p.Decide(now.Add(10*time.Second), 8, 8, 15, l, r, false); d.Target != 8 {
				t.Fatal("cooldown bypass", d)
			}
		})
	}
}

func TestRC13NoExpansionOnStaleOrUnsafeObservations(t *testing.T) {
	now := time.Unix(3000, 0)
	for _, mode := range []string{"old-health", "severe", "partial-ready", "stale", "no-progress", "ceiling"} {
		t.Run(mode, func(t *testing.T) {
			var p Controller
			l := rc13Observation(now, 8, true)
			r := l
			p.Decide(now, 8, 8, 15, l, r, false)
			at := now.Add(time.Second)
			if mode == "old-health" {
				at = now.Add(22 * time.Second)
			}
			l = rc13Observation(at, 8, false)
			r = l
			l.Demand, l.Progress, l.Rate, l.Queue = true, true, 2_000_000, 2_000_000
			switch mode {
			case "severe":
				r.Severe = true
			case "partial-ready":
				r.Ready = 7
			case "stale":
				r.Fresh = false
			case "no-progress":
				l.Progress = false
			}
			limit := 15
			if mode == "ceiling" {
				limit = 8
			}
			for i := 0; i < 5; i++ {
				stamp := at.Add(time.Duration(i) * time.Second)
				l.QualityAtMS, r.QualityAtMS = stamp.UnixMilli(), stamp.UnixMilli()
				if d := p.Decide(stamp, 8, 8, limit, l, r, false); d.Target != 8 {
					t.Fatal(d)
				}
			}
		})
	}
}

func TestRC13UnknownBaselineBoundedTrial(t *testing.T) {
	now := time.Unix(4000, 0)
	var p Controller
	l := Observation{Fresh: true, Ready: 8, Progress: true, Demand: true, Rate: 10000, Queue: 1 << 20, QualityAtMS: now.UnixMilli()}
	r := l
	if d := p.Decide(now, 8, 8, 15, l, r, false); d.Target != 8 {
		t.Fatal(d)
	}
	now = now.Add(time.Second)
	l.QualityAtMS, r.QualityAtMS = now.UnixMilli(), now.UnixMilli()
	if d := p.Decide(now, 8, 8, 15, l, r, false); d.Target != 10 || d.Reason != "EXPLORE_TRIAL" {
		t.Fatal(d)
	}
}
