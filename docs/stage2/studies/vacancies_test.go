package conductor

import (
	"fmt"
	"math/bits"
	"slices"
	"testing"
	"time"

	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

// A short, non-queueing source. Every direction has one 4 KiB opportunity
// per tick. Count a denied opportunity explicitly. It never becomes an RTT
// sample. This test measures availability, not reliable byte-stream throughput.
const (
	vacancyUnit  = 4096
	vacancySteps = 32
	faultStep    = 4
)

type vacancyDevice struct {
	flight   *Flight
	model    *estimate.Estimator
	live     [15]AccountOwner
	due      [15]int
	totals   [2]estimate.Counters
	affected bool
}
type vacancyDirection struct {
	replies                             []time.Duration
	denied, uncertain, late, affectedOK int
}
type vacancyReport struct {
	victims, joins, starts, covered, blocked, first, last int
	directions                                            [2]vacancyDirection
}

func (r *vacancyDirection) report(t *testing.T, d, n int) {
	dist, err := q.RTT(r.replies)
	if err != nil || dist.Count+r.denied+r.uncertain != n*vacancySteps {
		t.Fatal("offer mismatch", err)
	}
	t.Logf("RECEIPTS dir=%d offered=%d denied=%d uncertain=%d late=%d affectedOK=%d rtt=%+v", d, n*vacancySteps, r.denied, r.uncertain, r.late, r.affectedOK, dist)
}

// Start with settled owners. Charge replacements before startup and keep
// old grants charged through a full drain interval, even without tickets.
func advanceVacancies(t *testing.T, p *Profile, devices []vacancyDevice, step, delay int, r *vacancyReport) {
	now := time.Duration(step) * MinTick
	initial := step == 0
	starting := 0
	for i := range devices {
		dev := &devices[i]
		for a, h := range dev.live {
			if h == (AccountOwner{}) {
				continue
			}
			if p.Retiring(h) {
				if dev.due[a] >= 0 {
					dev.due[a] = -(step + 1)
				}
				if step < -dev.due[a] {
					continue
				}
				if p.Joined(h) != nil {
					t.Fatal("join")
				}
				dev.live[a], dev.due[a] = AccountOwner{}, 0
				r.joins++
			} else if dev.due[a] > step {
				starting++
			} else if dev.due[a] > 0 {
				verifiedPair(t, p, dev.flight, h)
				dev.due[a] = 0
			}
		}
	}
	for i := range devices {
		dev := &devices[i]
		for mask := p.view.Plan.Granted(i); mask != 0; mask &= mask - 1 {
			a := bits.TrailingZeros32(uint32(mask))
			if dev.live[a] != (AccountOwner{}) || starting >= 2 || p.view.Failed[i]&(1<<a) != 0 {
				continue
			}
			h, err := p.Reserve(p.Revision(), i, a)
			if err == ErrBusy {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			dev.live[a] = h
			if initial {
				verifiedPair(t, p, dev.flight, h)
			} else {
				starting++
				r.starts++
				dev.due[a] = step + delay
			}
		}
	}
	var used [maxAccounts]int
	for i := range devices {
		dev := &devices[i]
		for a, h := range dev.live {
			if h == (AccountOwner{}) {
				continue
			}
			used[a] += RolesPerAccount
			if !p.valid(h) || used[a] > p.budget.PerAccount[a] || dev.flight.last > now {
				t.Fatal("charge or clock")
			}
		}
		if p.view.Usable[i]&p.view.Failed[i] != 0 {
			t.Fatal("failed slot reused")
		}
	}
	charged := 0
	for _, n := range used {
		charged += n
	}
	if used != p.view.PerAccount || charged != p.view.Sockets || charged > p.budget.Sockets {
		t.Fatal("socket budget")
	}
}

func TestVacancyStudy(t *testing.T) {
	for _, n := range []int{10, 20, 50} {
		for _, copies := range []int{1, 2} {
			for _, victims := range []int{0, 1, 5} {
				for _, delay := range []int{2, 6} {
					for _, manual := range []bool{false, true} {
						for _, reverse := range []bool{false, true} {
							for _, tail := range []bool{false, true} {
								if tail && victims == 0 {
									continue
								}
								name := fmt.Sprintf("n%d/copies%d/fail%d/setup%d/manual%t/reverse%t/tail%t", n, copies, victims, delay, manual, reverse, tail)
								t.Run(name, func(t *testing.T) { vacancyTrial(t, n, copies, victims, delay, manual, reverse, tail) })
							}
						}
					}
				}
			}
		}
	}
}

func vacancyTrial(t *testing.T, n, copies, victims, delay int, manual, reverse, tail bool) {
	p, err := NewQueuedProfile(testBudget(15, copies))
	if err != nil {
		t.Fatal(err)
	}
	var demand ProfileDemand
	devices := make([]vacancyDevice, n)
	flights := make([]*Flight, n)
	for i := range devices {
		demand[i] = testDemand(i%min(10, max(5, n/4)), 8, 0x7fff)
		demand[i].Share = copies > 1
	}
	updateProfile(t, p, demand)
	cfg := Config{Accounts: 15, Unit: vacancyUnit, Ceiling: 16 * vacancyUnit, Target: 200 * time.Millisecond}
	for i := range devices {
		dev := &devices[i]
		dev.flight, err = p.Attach(p.Revision(), i, 0, cfg)
		if err != nil {
			t.Fatal(err)
		}
		flights[i] = dev.flight
		dev.model, err = dev.flight.EnableDemand(1, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		for d := range 2 {
			ok, err := dev.model.FoldCounters(estimate.CounterSample{Generation: 1, Direction: estimate.Direction(d), Window: cfg.Ceiling})
			if err != nil || !ok {
				t.Fatal("baseline", err)
			}
		}
	}
	if reverse {
		slices.Reverse(flights)
	}
	// Select the first or last currently assigned devices, independent
	// of the order of contributors in the next decision batch.
	var selected [ProfileDevices]bool
	for picked, j := 0, 0; j < n && picked < victims; j++ {
		i := j
		if tail {
			i = n - j - 1
		}
		if p.view.Plan.Granted(i) != 0 {
			selected[i] = true
			picked++
		}
	}
	var r vacancyReport
	var failed Assignments
	var unresolved int
	for step := range vacancySteps {
		advanceVacancies(t, p, devices, step, delay, &r)
		now := time.Duration(step) * MinTick
		served := 0
		for i := range devices {
			dev := &devices[i]
			if p.view.Usable[i] != 0 {
				r.covered++
				if dev.affected {
					served++
				}
			} else {
				r.blocked++
			}
			fail := step == faultStep && selected[i]
			var tickets [2]Ticket
			for d := range tickets {
				k, retry, err := dev.flight.BeginAvailable(1, estimate.Direction(d), 0, vacancyUnit, now)
				if err == ErrBusy && retry == 0 && p.view.Usable[i] == 0 {
					r.directions[d].denied++
					continue
				}
				if err != nil || k.id == 0 || failed[i]&(1<<k.Path()) != 0 {
					t.Fatal("admission", i, d, err)
				}
				tickets[d] = k
			}
			if tickets[0].id == 0 {
				continue
			}
			if fail {
				dev.affected = true
				failed[i] |= 1 << tickets[0].Path()
				r.victims++
			}
			for d, k := range tickets {
				if dev.flight.WriterDone(k, !fail || d != 0, now+40*ms) != nil {
					t.Fatal("command")
				}
			}
			latency := time.Duration(120+(step*17+i*13)%71) * ms
			for d, k := range tickets {
				dir := &r.directions[d]
				o := estimate.Observation{Generation: 1, Sequence: k.id, Direction: estimate.Direction(d), Phase: estimate.Loaded,
					Kind: estimate.VerifiedDelivery, At: now + latency, LiteralBytes: vacancyUnit}
				if fail && d == 0 {
					o.Outcome = estimate.Ambiguous
					dir.uncertain++
				} else {
					o.Duration = latency
					dir.replies = append(dir.replies, latency)
					if latency > cfg.Target {
						dir.late++
					}
					if dev.affected && step > faultStep {
						dir.affectedOK++
					}
					c := &dev.totals[d]
					c.DeliveredBytes += vacancyUnit
					bin := estimate.ClassifyLiteral(vacancyUnit)
					c.Completed[bin]++
					c.CompletedLiteralBytes[bin] += vacancyUnit
				}
				if dev.flight.Finish(k, o.At, o.Outcome) != nil {
					t.Fatal("receipt")
				}
				if ok, err := dev.model.Fold(o); err != nil || !ok {
					t.Fatal("timing", err)
				}
			}
		}
		if step > faultStep && victims > 0 {
			if served > 0 && r.first == 0 {
				r.first = step - faultStep
			}
			if served == victims && r.last == 0 {
				r.last = step - faultStep
			}
		}
		if manual && victims > 0 && step == faultStep {
			updateProfile(t, p, demand)
		}
		for i := range devices {
			dev := &devices[i]
			tick, err := dev.flight.Tick(1, now+MinTick)
			if err != nil {
				t.Fatal(err)
			}
			for d, v := range tick.Directions {
				s := estimate.CounterSample{Generation: 1, At: tick.At, Direction: estimate.Direction(d), Totals: dev.totals[d], Window: v.Limit, InFlight: v.InFlight}
				if ok, err := dev.model.FoldCounters(s); err != nil || !ok {
					t.Fatal("sample", err)
				}
			}
		}
		if _, err := p.ApplyDemand(p.Revision(), flights...); err != nil {
			t.Fatal(err)
		}
		if step == faultStep {
			for i := range devices {
				unresolved += (p.view.Plan.Granted(i) & failed[i]).Count()
			}
		}
		if p.view.Failed != failed || p.view.Demand != demand {
			t.Fatal("changed demand or retry")
		}
	}
	if r.victims != victims || r.covered+r.blocked != vacancySteps*n {
		t.Fatal("coverage")
	}
	for d := range r.directions {
		r.directions[d].report(t, d, n)
	}
	t.Logf("GRANTS failures=%d unresolved=%d joined=%d started=%d covered=%d blocked=%d first=%d all=%d", r.victims, unresolved, r.joins, r.starts, r.covered, r.blocked, r.first, r.last)
	updateProfile(t, p, ProfileDemand{})
	for i := range devices {
		for _, h := range devices[i].live {
			if h != (AccountOwner{}) && p.Joined(h) != nil {
				t.Fatal("unsettled")
			}
		}
		if p.Detach(p.Revision(), devices[i].flight) != nil {
			t.Fatal("detach")
		}
	}
	if p.view.Sockets != 0 {
		t.Fatal("charged after shutdown")
	}
}
