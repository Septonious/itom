package conductor_test

import (
	"slices"
	"testing"
	"time"

	"itom.local/engine/conductor"
	q "itom.local/engine/qualification"
)

// Report probe and sender intervals separately. The same probe deadline
// is a reporting reference for ready-to-receipt delay, never a refund.
type cellSeries [2]struct {
	probes, ready                                       []time.Duration
	attempts, missing, probeAttempts, lost, firstSecond int
}

func (s *cellSeries) record(t *testing.T, b *bidirectional) {
	t.Helper()
	for i, w := range b.campaign.Workloads {
		if w.Kind != "bulk" {
			continue
		}
		for d, st := range b.stats[i] {
			if len(st.queued) != len(st.data) {
				t.Fatal("missing sender delay", i, d)
			}
			z := &s[d]
			z.ready = append(z.ready, st.queued...)
			z.attempts += st.attempts
			z.missing += st.lostData + st.lostReceipt
			z.probeAttempts += len(st.probes)
			for j, rtt := range st.probes {
				if rtt < 0 {
					z.lost++
					continue
				}
				z.probes = append(z.probes, rtt)
				// The 1 Mbps uplink starts at phase index two.
				delta := w.At + time.Duration(j)*conductor.MinTick + time.Millisecond - b.campaign.Scenario.Phases[2].At
				if delta >= 0 && delta < time.Second && rtt > probeDeadline {
					z.firstSecond++
				}
			}
		}
	}
}

func (s *cellSeries) report(t *testing.T) {
	t.Helper()
	for d, z := range s {
		for _, series := range []struct {
			name           string
			samples        []time.Duration
			attempts, lost int
		}{
			{"observer", z.probes, z.probeAttempts, z.lost},
			{"ready", z.ready, z.attempts, z.missing},
		} {
			dist, err := q.RTT(series.samples)
			if err != nil || dist.Count+series.lost != series.attempts {
				t.Fatal("unbalanced", d, series.name, err)
			}
			late := 0
			for _, rtt := range series.samples {
				if rtt > probeDeadline {
					late++
				}
			}
			t.Logf("POOLED dir=%d series=%s attempted=%d lost=%d late=%d rtt=%+v", d, series.name, series.attempts, series.lost, late, dist)
		}
		t.Logf("DROP dir=%d lateObserversFirstSecond=%d", d, z.firstSecond)
	}
}

func TestCellularTransitions(t *testing.T) {
	for _, name := range []string{"asymmetric", "delayed-rtt"} {
		t.Run(name, func(t *testing.T) {
			var summary cellSeries
			for index := int64(1); index <= 64; index++ {
				if testing.Short() && index > 2 {
					break
				}
				seed := 2000 + index
				if name == "delayed-rtt" {
					seed += 1000
				}
				c, err := q.VariableCellularCampaign("plus", seed)
				if err != nil {
					t.Fatal(err)
				}
				c.Scenario.Name += "-" + name
				p := c.Scenario.Phases
				if name == "asymmetric" {
					// Reproduce the separate checkpoint experiment.
					p[2].At = 19 * time.Second
					p[2].DownBPS = 2_000_000
				} else {
					// Bandwidth falls first. Delay and storage latency catch
					// up one second later, independently of the loss draws.
					drop := p[2]
					drop.RawRTT, drop.StoreDelay = p[1].RawRTT, p[1].StoreDelay
					p[2].At += time.Second
					c.Scenario.Phases = slices.Insert(p, 2, drop)
				}
				if err := c.Validate(); err != nil {
					t.Fatal(err)
				}
				summary.compare(t, c, fixedDepth, responsive)
			}
			summary.report(t)
		})
	}
}
