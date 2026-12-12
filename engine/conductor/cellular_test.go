package conductor_test

import (
	"testing"
	"time"

	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	q "itom.local/engine/qualification"
)

const responsive policy = "responsive"

const probeDeadline = 750 * time.Millisecond

type cellResult struct {
	rtt          q.Distribution
	lost, late   int
	useful, tail uint64
}

func (b *bidirectional) cellular(t *testing.T, mode policy) [2]cellResult {
	var results [2]cellResult
	for d := range results {
		for path, n := range b.outstanding[d] {
			if n != 0 {
				t.Fatal("unsettled tickets", d, path, n)
			}
			if path < b.campaign.Scenario.Accounts && len(b.perPath[d][path]) == 0 {
				t.Fatal("unused account", d, path)
			}
		}
		for i, w := range b.campaign.Workloads {
			s := b.stats[i][d]
			if s.offered != s.received+s.missing || s.received != s.confirmed+s.unconfirmed ||
				s.attempts != len(s.data)+s.lostData+s.lostReceipt || s.expired < s.lostData+s.lostReceipt {
				t.Fatal("unbalanced delivery evidence", i, d, s.attempts, s.expired)
			}
			if len(s.probes) != int((w.Until-w.At)/conductor.MinTick) {
				t.Fatal("missing probe", i, d)
			}
			var r cellResult
			var err error
			r.rtt, err = q.RTT(s.samples)
			if err != nil {
				t.Fatal(err)
			}
			for _, elapsed := range s.probes {
				switch {
				case elapsed == 0:
					t.Fatal("unsettled probe", i, d)
				case elapsed < 0:
					r.lost++
				case elapsed > probeDeadline:
					r.late++
				}
			}
			if r.rtt.Count+r.lost != len(s.probes) {
				t.Fatal("lost observation")
			}
			if w.Kind != "bulk" {
				if mode == responsive {
					t.Logf("PHASE seed=%d phase=%d kind=%s dir=%d attempted=%d lost=%d late=%d rtt=%+v offered=%d received=%d drain=%d",
						b.campaign.Scenario.Seed, i, w.Kind, d, len(s.probes), r.lost, r.late, r.rtt, s.offered, s.received, s.received-s.inWindow)
				}
				continue
			}
			r.useful, r.tail = s.inWindow, s.tail
			if r.tail == 0 {
				t.Fatal("no recovery", d)
			}
			t.Logf("CELL seed=%d policy=%s dir=%d attempted=%d lost=%d late=%d rtt=%+v useful=%d tail=%d "+
				"submitted=%d missing=%d unconfirmed=%d expired=%d drain=%d clientTx=%d clientRx=%d peerTx=%d peerRx=%d",
				b.campaign.Scenario.Seed, mode, d, len(s.probes), r.lost, r.late, r.rtt, r.useful, r.tail,
				s.offered, s.missing, s.unconfirmed, s.expired, s.received-s.inWindow,
				s.hops[0][q.Up], s.hops[0][q.Down], s.hops[1][q.Up], s.hops[1][q.Down])
			t.Logf("OBS seed=%d policy=%s dir=%d samples=%v", b.campaign.Scenario.Seed, mode, d, s.probes)
			results[d] = r
		}
	}
	return results
}

func TestCellularSharedReturnPath(t *testing.T) {
	var summary cellSeries
	// Include the 64 later holdout draws in the permanent regression.
	for seed := int64(1); seed <= 1064; seed++ {
		if testing.Short() && seed > 2 {
			break
		}
		if seed > 384 && seed <= 1000 {
			continue
		}
		c, err := q.VariableCellularCampaign("plus", seed)
		if err != nil {
			t.Fatal(err)
		}
		summary.compare(t, c, fixedDepth, pacedBudget, responsive)
	}
	summary.report(t)
}

func (summary *cellSeries) compare(t *testing.T, c q.Campaign, modes ...policy) {
	t.Helper()
	cfg := conductor.Config{Accounts: 4, Unit: 16 << 10, Ceiling: 256 << 10, Target: 200 * time.Millisecond}
	var fixed [2]cellResult
	for _, mode := range modes {
		b := simulate(t, c, cfg, time.Millisecond, mode)
		results := b.cellular(t, mode)
		if mode == fixedDepth {
			fixed = results
		}
		if mode != responsive {
			continue
		}
		summary.record(t, b)
		for d, r := range results {
			base := fixed[d]
			// Enforce service over the full load and the last five seconds
			// separately so backlog cannot mask stalled recovery.
			if r.useful*10 < base.useful*7 || r.tail*10 < base.tail*7 ||
				r.rtt.P95*2 >= base.rtt.P95 || (r.late+r.lost)*2 >= base.late+base.lost {
				t.Errorf("cellular duplex regression seed=%d direction=%d service=%.3f tail=%.3f p95=%v misses=%d reference=%+v",
					c.Scenario.Seed, d, float64(r.useful)/float64(base.useful), float64(r.tail)/float64(base.tail), r.rtt.P95, r.late+r.lost, base)
			}
		}
	}
}

// Verify that an unseen receipt never credits the sender and an expired
// ticket cannot be settled twice by a delayed physical delivery.
func TestCellularTimeoutOwnership(t *testing.T) {
	for _, hop := range []int{1, 2, 3, 4} {
		f, err := conductor.NewResponsiveFlight(1, 0, conductor.Config{Accounts: 1, Unit: 1024, Ceiling: 1024, Target: homeTarget})
		if err != nil {
			t.Fatal(err)
		}
		ticket, err := f.Begin(1, estimate.Upload, 0, 1024, 0)
		if err != nil {
			t.Fatal(err)
		}
		b := bidirectional{owner: f, stats: make([][2]segmentStats, 1), events: []exchange{{ticket: ticket, hop: hop, n: 1024, dropped: true, due: receiptDeadline}}}
		b.outstanding[0][0] = 1
		b.now = receiptDeadline - time.Millisecond
		b.advance(t)
		if _, err = f.Begin(1, estimate.Upload, 0, 1024, b.now); err != conductor.ErrBusy {
			t.Fatal("premature refund", err)
		}
		b.now = receiptDeadline
		b.advance(t)
		s := b.stats[0][0]
		if s.expired != 1 || s.confirmed != 0 || (hop <= 2 && s.missing != 1024) || (hop > 2 && s.unconfirmed != 1024) {
			t.Fatal("loss misclassified", hop, s)
		}
		if err = f.Finish(ticket, b.now+time.Millisecond, estimate.Measured); err != conductor.ErrTicket {
			t.Fatal("stale callback", err)
		}
	}
}
