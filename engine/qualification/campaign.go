package qualification

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

// Offer declares workload demand, not measured goodput. A saturated offer has
// an explicit stream count and no fixed offered-rate ceiling. An absent offer
// has neither. Workload units are deterministic test payloads only.
type Offer struct {
	Streams    int
	OfferedBPS uint64
	Saturated  bool
}
type Workload struct {
	At, Until time.Duration
	Kind      string
	Up, Down  Offer
	UnitBytes uint64
}
type ProbeTarget struct {
	ID      string
	Account int
} // zero is app; 1..Accounts are fixture accounts

// Campaign binds the whole comparison, including the peer path, IMAP mode,
// configured-vs-active account count, workload and every probe target. The
// scenario's virtual link models its first path only; the future real runner
// must apply and observe both paths. No provider capability is assumed.
type Campaign struct {
	Version            int
	Scenario           Scenario
	ConfiguredAccounts int
	LiteralMode        string
	PeerPhases         []LinkPhase
	Workloads          []Workload
	Targets            []ProbeTarget
}

func validOffer(o Offer) bool {
	if o.Streams == 0 {
		return o.OfferedBPS == 0 && !o.Saturated
	}
	return o.Streams > 0 && o.Streams <= 128 && ((o.Saturated && o.OfferedBPS == 0) || (!o.Saturated && o.OfferedBPS > 0 && o.OfferedBPS <= 100_000_000_000))
}
func (c Campaign) Validate() error {
	if err := c.Scenario.Validate(); err != nil {
		return err
	}
	s := c.Scenario
	if c.Version != 1 || c.ConfiguredAccounts < s.Accounts || c.ConfiguredAccounts > 20 || (c.LiteralMode != "sync" && c.LiteralMode != "minus" && c.LiteralMode != "plus") || len(c.PeerPhases) == 0 || len(c.Workloads) == 0 || len(c.Workloads) > 1000 || len(c.Targets) != len(s.Probes) {
		return errors.New("invalid campaign metadata")
	}
	peer := s
	peer.Phases = c.PeerPhases
	if err := peer.Validate(); err != nil {
		return fmt.Errorf("peer link: %w", err)
	}
	end := time.Duration(0)
	bulk := false
	for _, w := range c.Workloads {
		if w.At != end || w.Until <= w.At || w.Until > s.Duration || w.At%s.Step != 0 || w.Until%s.Step != 0 || !validOffer(w.Up) || !validOffer(w.Down) {
			return errors.New("invalid workload schedule")
		}
		end = w.Until
		switch w.Kind {
		case "idle":
			if w.Up.Streams != 0 || w.Down.Streams != 0 || w.UnitBytes != 0 {
				return errors.New("idle workload has demand")
			}
		case "light":
			if w.Up.Saturated || w.Down.Saturated || w.Up.Streams+w.Down.Streams == 0 || w.UnitBytes == 0 || w.UnitBytes > 64<<20 {
				return errors.New("invalid light workload")
			}
		case "bulk":
			if (!w.Up.Saturated && !w.Down.Saturated) || w.UnitBytes == 0 || w.UnitBytes > 64<<20 {
				return errors.New("invalid bulk workload")
			}
			bulk = true
		default:
			return errors.New("unknown workload kind")
		}
	}
	if end != s.Duration || !bulk {
		return errors.New("campaign lacks complete coverage or bulk load")
	}
	coverage := make([][]bool, len(c.Workloads))
	for i := range coverage {
		coverage[i] = make([]bool, s.Accounts+1)
	}
	wi := 0
	for i, p := range s.Probes {
		for wi+1 < len(c.Workloads) && p.At >= c.Workloads[wi].Until {
			wi++
		}
		target := c.Targets[i]
		if target.ID != p.ID || target.Account < 0 || target.Account > s.Accounts || p.Deadline > c.Workloads[wi].Until {
			return errors.New("probe target or workload mismatch")
		}
		coverage[wi][target.Account] = true
	}
	for _, groups := range coverage {
		for _, present := range groups {
			if !present {
				return errors.New("missing application or account probe in workload phase")
			}
		}
	}
	return nil
}
func (c Campaign) SHA256() (string, error) {
	if e := c.Validate(); e != nil {
		return "", e
	}
	b, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

type PhaseReport struct {
	Workload                                     Workload
	App                                          Distribution
	Accounts                                     []Distribution
	UpMbps, DownMbps, WorstUpMbps, WorstDownMbps float64
}
type CampaignReport struct {
	Full   EvidenceReport
	Phases []PhaseReport
}

// InspectCampaign uses the exact declared campaign, checks the entire trace
// before slicing, and reports app/account RTTs separately. A healthy comparison
// never waives a missing probe. Only explicit recovery fixtures may do so.
func InspectCampaign(c Campaign, e Evidence, ramp time.Duration) (r CampaignReport, err error) {
	h, err := c.SHA256()
	if err != nil {
		return r, err
	}
	s := c.Scenario
	if e.FixtureSHA != h {
		return r, errors.New("campaign digest mismatch")
	}
	if ramp < 0 || ramp%s.Step != 0 {
		return r, errors.New("invalid ramp grid")
	}
	inner := e
	inner.FixtureSHA, err = s.SHA256()
	if err != nil {
		return r, err
	}
	if err = matchScenario(s, inner); err != nil {
		return r, err
	}
	r.Full, err = InspectEvidence(inner, s.Sliding)
	if err != nil {
		return r, err
	}
	results := make(map[string]ProbeResult, len(e.Probes))
	for _, p := range e.Probes {
		results[p.ID] = p
	}
	next := 0
	for _, w := range c.Workloads {
		phase := PhaseReport{Workload: w}
		samples := make([][]time.Duration, s.Accounts+1)
		for next < len(s.Probes) && s.Probes[next].At < w.Until {
			p := s.Probes[next]
			target := c.Targets[next].Account
			samples[target] = append(samples[target], results[p.ID].Completed-p.At)
			next++
		}
		phase.App, err = RTT(samples[0])
		if err != nil {
			return r, err
		}
		for _, a := range samples[1:] {
			d, e := RTT(a)
			if e != nil {
				return r, e
			}
			phase.Accounts = append(phase.Accounts, d)
		}
		from, until := int(w.At/s.Step), int(w.Until/s.Step)
		var up, down uint64
		for _, v := range e.Intervals[from:until] {
			up += v.Up
			down += v.Down
		} // total trace was already overflow-checked
		rate := func(n uint64, d time.Duration) float64 { return float64(n) * 8 / d.Seconds() / 1e6 }
		phase.UpMbps = rate(up, w.Until-w.At)
		phase.DownMbps = rate(down, w.Until-w.At)
		if w.Kind == "bulk" {
			if ramp > w.Until-w.At-s.Sliding {
				return r, errors.New("bulk phase shorter than ramp and sliding window")
			}
			start := from + int(ramp/s.Step)
			k := int(s.Sliding / s.Step)
			var u, d uint64
			phase.WorstUpMbps = math.Inf(1)
			phase.WorstDownMbps = math.Inf(1)
			for i := start; i < until; i++ {
				if i-start >= k {
					u -= e.Intervals[i-k].Up
					d -= e.Intervals[i-k].Down
				}
				u += e.Intervals[i].Up
				d += e.Intervals[i].Down
				if i-start+1 >= k {
					phase.WorstUpMbps = math.Min(phase.WorstUpMbps, rate(u, s.Sliding))
					phase.WorstDownMbps = math.Min(phase.WorstDownMbps, rate(d, s.Sliding))
				}
			}
		}
		r.Phases = append(r.Phases, phase)
	}
	return r, nil
}

type CampaignPolicy struct {
	MinMbps                          float64
	StrictRate                       bool
	Median, P95, Max, QuietP95, Ramp time.Duration
}

func (p CampaignPolicy) validate() error {
	if err := (ScenarioPolicy{p.MinMbps, p.StrictRate, p.Median, p.P95, p.Max}).validate(); err != nil {
		return err
	}
	if p.QuietP95 <= 0 || p.QuietP95 > p.Max || p.Ramp < 0 {
		return errors.New("invalid campaign limits")
	}
	return nil
}

// GateCampaign applies absolute throughput only to explicitly saturated
// directions, not idle/light traffic. Every phase's app and account probes
// must be complete, and both whole-phase and post-ramp worst rates must pass.
func GateCampaign(c Campaign, e Evidence, p CampaignPolicy) (r CampaignReport, err error) {
	if err = p.validate(); err != nil {
		return r, err
	}
	r, err = InspectCampaign(c, e, p.Ramp)
	if err != nil {
		return r, err
	}
	passRate := func(v float64) bool { return v >= p.MinMbps && (!p.StrictRate || v > p.MinMbps) }
	for i, f := range r.Phases {
		if f.App.Median >= p.Median || f.App.P95 >= p.P95 || f.App.Max > p.Max {
			return r, fmt.Errorf("phase %d application RTT gate", i)
		}
		for j, d := range append([]Distribution{f.App}, f.Accounts...) {
			if d.Max > p.Max || ((f.Workload.Kind == "idle" || f.Workload.Kind == "light") && d.P95 >= p.QuietP95) {
				return r, fmt.Errorf("phase %d probe target %d RTT gate", i, j)
			}
		}
		if f.Workload.Up.Saturated && (!passRate(f.UpMbps) || !passRate(f.WorstUpMbps)) {
			return r, fmt.Errorf("phase %d upload goodput gate", i)
		}
		if f.Workload.Down.Saturated && (!passRate(f.DownMbps) || !passRate(f.WorstDownMbps)) {
			return r, fmt.Errorf("phase %d download goodput gate", i)
		}
	}
	return r, nil
}
