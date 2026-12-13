package accountpolicy

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestRC12Baselines(t *testing.T) {
	for _, c := range []struct{ n, w int }{{0, 0}, {1, 0}, {2, 2}, {3, 2}, {9, 5}, {15, 8}} {
		if g := Baseline(c.n, 0, 0); g != c.w {
			t.Fatalf("%d: %d != %d", c.n, g, c.w)
		}
	}
	a := []string{}
	for i := 1; i <= 15; i++ {
		a = append(a, fmt.Sprintf("a%02d", i))
	}
	users := []string{"first", "second"}
	p := AdaptiveBaselines(a, users, nil, nil)
	if !reflect.DeepEqual(p["first"], a[:8]) || !reflect.DeepEqual(p["second"], a[8:]) {
		t.Fatal(p)
	}
	q := AdaptiveBaselines(a, append(users, "third"), p, nil)
	if !reflect.DeepEqual(p["first"], q["first"]) || !reflect.DeepEqual(p["second"], q["second"]) || len(q["third"]) != 5 {
		t.Fatal(q)
	}
	if q := AdaptiveBaselines(a, users, p, map[string]int{"first": 2, "second": 5}); len(q["first"]) != 2 || len(q["second"]) != 5 {
		t.Fatal(q)
	}
	for n := 0; n <= 20; n++ {
		for u := 1; u < 20; u++ {
			accounts, people := ids("a", n), ids("u", u)
			p := AdaptiveBaselines(accounts, people, nil, nil)
			for _, v := range p {
				seen := map[string]bool{}
				for _, a := range v {
					if seen[a] {
						t.Fatal(p)
					}
					seen[a] = true
				}
				if n >= 2 && (len(v) < 2 || len(v) > n) || n < 2 && len(v) != 0 {
					t.Fatal(n, u, p)
				}
			}
		}
	}
}
func TestRC12GrowthAndQuietHold(t *testing.T) {
	now := time.Unix(1000, 0)
	p := Controller{}
	o := Observation{Fresh: true, Healthy: true, Ready: 8, Quiet: true}
	for i := 0; i < 60; i++ {
		now = now.Add(time.Second)
		if d := p.Decide(now, 8, 8, 15, o, o, false); d.Target != 8 {
			t.Fatal(d)
		}
	}
	o.Demand = true
	o.Quiet = false
	o.Progress = true
	o.Rate = 1 << 20
	o.Queue = 1 << 20
	d := p.Decide(now.Add(time.Second), 8, 8, 15, o, o, false)
	if d.Target != 12 {
		t.Fatal(d)
	}
	o.Ready = 12
	o.Rate = 2 << 20
	for i := 2; i < 10; i++ {
		d = p.Decide(now.Add(time.Duration(i)*time.Second), 12, 8, 15, o, o, false)
		if d.Target == 15 {
			break
		}
	}
	if d.Target != 15 {
		t.Fatal(d)
	}
}
func TestRC12StaleAndNoProgress(t *testing.T) {
	now := time.Unix(1000, 0)
	p := Controller{}
	o := Observation{Demand: true, Fresh: true, Healthy: true, Ready: 2}
	peer := o
	for i := 0; i < 20; i++ {
		if d := p.Decide(now.Add(time.Duration(i)*time.Second), 2, 2, 15, o, peer, false); d.Target != 2 {
			t.Fatal(d)
		}
	}
	o.Progress = true
	peer.Fresh = false
	for i := 20; i < 40; i++ {
		if d := p.Decide(now.Add(time.Duration(i)*time.Second), 2, 2, 15, o, peer, false); d.Target != 2 {
			t.Fatal(d)
		}
	}
	peer.Fresh = true
	peer.Congested = true
	for i := 40; i < 60; i++ {
		if d := p.Decide(now.Add(time.Duration(i)*time.Second), 2, 2, 15, o, peer, false); d.Target != 2 {
			t.Fatal(d)
		}
	}
}
func TestRC12TrialRollback(t *testing.T) {
	now := time.Unix(1000, 0)
	p := Controller{}
	o := Observation{Demand: true, Progress: true, Fresh: true, Healthy: true, Ready: 8, Rate: 1000, Queue: 1000}
	p.Decide(now, 8, 8, 15, o, o, false)
	d := p.Decide(now.Add(time.Second), 8, 8, 15, o, o, false)
	if d.Target != 12 {
		t.Fatal(d)
	}
	o.Ready = 12
	o.Congested = true
	o.Healthy = false
	for i := 2; i <= 5; i++ {
		d = p.Decide(now.Add(time.Duration(i)*time.Second), 12, 8, 15, o, o, false)
	}
	if d.Target != 8 {
		t.Fatal(d)
	}
}

func TestRC12ProfileScope(t *testing.T) {
	a := ids("a", 15)
	scope := map[string][]string{"first": a[7:], "second": a[:7]}
	g := AdaptiveBaselinesForScope(a, []string{"first", "second"}, nil, nil, scope)
	if !reflect.DeepEqual(g["first"], a[7:11]) || !reflect.DeepEqual(g["second"], a[:3]) {
		t.Fatal(g)
	}
}

func TestRC12SupersededTrialAndIdleReturn(t *testing.T) {
	now := time.Unix(1000, 0)
	p := Controller{}
	o := Observation{Fresh: true, Healthy: true, Demand: true, Progress: true, Ready: 8, Rate: 10000, Queue: 100000}
	p.Decide(now, 8, 8, 15, o, o, false)
	if d := p.Decide(now.Add(time.Second), 8, 8, 15, o, o, false); d.Target != 12 {
		t.Fatal(d)
	}
	// A new user's reservation supersedes the pending enlargement.
	if d := p.Decide(now.Add(2*time.Second), 8, 8, 8, o, o, false); d.Target != 8 || d.Reason != "TRIAL_SUPERSEDED" {
		t.Fatal(d)
	}
	o.Demand = false
	o.Progress = false
	o.Quiet = true
	o.Rate = 0
	o.Queue = 0
	o.Ready = 12
	p = Controller{}
	for i := 0; i <= 30; i++ {
		d := p.Decide(now.Add(time.Duration(i)*time.Second), 12, 8, 15, o, o, false)
		if i < 30 && d.Target != 12 || i == 30 && d.Target != 10 {
			t.Fatal(i, d)
		}
	}
}

// Worst-case cellular: a saturated uplink has stalled peer reporting, so every
// cycle routes through NoNewPeer (the field showed PEER_EXPIRED/PEER_UNCHANGED).
// The stuck local queue must still drive the shed to the IMAP minimum and then
// CONGESTED_FLOOR, even though Decide is never called. This is the exact gap the
// earlier Decide-only version missed.
func TestCongestedShedsViaStalePeerPath(t *testing.T) {
	p := Controller{}
	now := time.Now()
	// Uplink choked: no progress, zero send rate, a backlog that will not drain.
	stuck := Observation{Ready: 8, Queue: 200, Rate: 0}
	current := 8
	var last Decision
	sawShed := false
	for i := 0; i <= 20; i++ {
		last = p.NoNewPeer(now.Add(time.Duration(i)*time.Second), current, 15, true, stuck)
		if last.Reason == "CONGESTED_SHED" {
			sawShed = true
		}
		current = last.Target
	}
	if !sawShed {
		t.Fatal("stale-peer path never shed below baseline under a stuck queue")
	}
	if current != IMAPMinimum {
		t.Fatalf("expected to settle at IMAP minimum %d, got %d", IMAPMinimum, current)
	}
	if last.Reason != "CONGESTED_FLOOR" {
		t.Fatalf("expected CONGESTED_FLOOR at the floor, got %q", last.Reason)
	}
}

// An expired peer with a draining queue (progress, nonzero rate) is not
// congestion and must not shed.
func TestStalePeerWithProgressDoesNotShed(t *testing.T) {
	p := Controller{}
	now := time.Now()
	moving := Observation{Ready: 8, Queue: 50, Rate: 1_000_000, Progress: true}
	current := 8
	for i := 0; i <= 20; i++ {
		d := p.NoNewPeer(now.Add(time.Duration(i)*time.Second), current, 15, true, moving)
		if d.Target < 8 {
			t.Fatalf("shed a progressing link to %d (%s)", d.Target, d.Reason)
		}
		current = d.Target
	}
}

// A healthy link must never shed below its baseline entitlement.
func TestHealthyTrafficHoldsBaseline(t *testing.T) {
	p := Controller{}
	now := time.Now()
	o := Observation{Fresh: true, Healthy: true, Ready: 8, Quiet: true}
	current := 8
	for i := 0; i <= 30; i++ {
		d := p.Decide(now.Add(time.Duration(i)*time.Second), current, 8, 15, o, o, false)
		if d.Target < 8 {
			t.Fatalf("healthy link shed below baseline to %d (%s)", d.Target, d.Reason)
		}
		current = d.Target
	}
}

func TestRapidChangesRespectAccountFloor(t *testing.T) {
	for n := 2; n <= 20; n++ {
		for ceiling := 2; ceiling <= n; ceiling++ {
			for user := range 2 {
				base := Baseline(n, user, ceiling)
				current := base
				var p Controller
				for tick := range 360 {
					now := time.Unix(1000+int64(tick), 0)
					bad := tick%45 < 20
					obs := Observation{Ready: current, Fresh: true, Healthy: !bad, Progress: !bad, Demand: true, Severe: bad, Congested: bad, Queue: 1, BaselineSamples: 10}
					if bad {
						obs.Ready = 1
					}
					var d Decision
					if tick%7 == 0 {
						d = p.NoNewPeer(now, current, ceiling, true, obs)
					} else {
						d = p.Decide(now, current, base, ceiling, obs, obs, tick%13 == 0)
					}
					if d.Target < 2 || d.Target > ceiling {
						t.Fatalf("n=%d cap=%d tick=%d decision=%+v", n, ceiling, tick, d)
					}
					current = d.Target
				}
			}
		}
	}
}
