package conductor_test

import (
	"slices"
	"testing"
	"time"

	q "itom.local/engine/qualification"
)

// Group admitted bulk writes by when their source became ready. A reply
// in a later phase belongs to the original cohort. A dropped request or
// receipt contributes to loss only, even after its local timeout.
var cellEdges = [...]int{10, 12, 13, 20, 21, 28, 29, 38, 39, 50}

type cellBands [2][len(cellEdges) - 1]cellBand

type cellBand struct {
	ready, service                                  []time.Duration
	lost, serviceLate, waitLate, bothLate, combined int
	worstWait, worstService                         time.Duration
}

func (bands *cellBands) record(t *testing.T, e exchange, at time.Duration) {
	if e.ready < time.Duration(cellEdges[0])*time.Second || e.ready >= time.Duration(cellEdges[len(cellEdges)-1])*time.Second ||
		e.started < e.ready || at <= e.started {
		t.Fatal("invalid bulk clock", e.ready, e.started, at)
	}
	i := 0
	for e.ready >= time.Duration(cellEdges[i+1])*time.Second {
		i++
	}
	z := &bands[e.dir][i]
	if e.dropped {
		z.lost++
		return
	}
	wait, service := e.started-e.ready, at-e.started
	z.ready = append(z.ready, wait+service)
	z.service = append(z.service, service)
	if wait+service > z.worstWait+z.worstService {
		z.worstWait, z.worstService = wait, service
	}
	switch {
	case wait > probeDeadline && service > probeDeadline:
		z.bothLate++
	case wait > probeDeadline:
		z.waitLate++
	case service > probeDeadline:
		z.serviceLate++
	case wait+service > probeDeadline:
		z.combined++
	}
}

func (bands *cellBands) report(t *testing.T, pooled *cellSeries) {
	t.Helper()
	for d, bins := range bands {
		var received []time.Duration
		missing := 0
		for i, z := range bins {
			missing += z.lost
			// The four-writer control can spend this entire interval
			// draining light writes. Report an empty cohort explicitly.
			if len(z.ready) == 0 {
				if len(z.service) != 0 {
					t.Fatal("unmatched service")
				}
				t.Logf("EMPTY_BAND dir=%d from=%d until=%d attempted=%d lost=%d", d, cellEdges[i], cellEdges[i+1], z.lost, z.lost)
				continue
			}
			ready, err := q.RTT(z.ready)
			if err != nil {
				t.Fatal("missing cohort", d, i, err)
			}
			service, err := q.RTT(z.service)
			if err != nil || service.Count != ready.Count || z.worstWait+z.worstService != ready.Max {
				t.Fatal("mismatched samples", d, i, err)
			}
			late := z.serviceLate + z.waitLate + z.bothLate + z.combined
			t.Logf("BAND dir=%d from=%d until=%d attempted=%d lost=%d late=%d rtt=%+v wait_only=%d service_only=%d both=%d combined=%d max_wait_ns=%d max_service_ns=%d",
				d, cellEdges[i], cellEdges[i+1], ready.Count+z.lost, z.lost, late, ready, z.waitLate, z.serviceLate, z.bothLate, z.combined, z.worstWait, z.worstService)
			t.Logf("SERVICE dir=%d from=%d attempted=%d lost=%d late=%d rtt=%+v", d, cellEdges[i], ready.Count+z.lost, z.lost, z.serviceLate+z.bothLate, service)
			received = append(received, z.ready...)
		}
		// Compare the entire multiset with the original sender, keeping
		// original sample order available for any later analyses.
		slices.Sort(received)
		ref := slices.Clone(pooled[d].ready)
		slices.Sort(ref)
		if missing != pooled[d].missing || !slices.Equal(received, ref) {
			t.Fatal("cohort totals differ from sender records", d)
		}
	}
}

func TestCellBandBoundaries(t *testing.T) {
	var bands cellBands
	for i, v := range [][2]time.Duration{
		{0, probeDeadline}, {probeDeadline, time.Nanosecond},
		{probeDeadline + 1, time.Millisecond}, {0, probeDeadline + 1}, {probeDeadline + 1, probeDeadline + 1},
	} {
		at := 20*time.Second - time.Nanosecond
		if i == 0 {
			at = 20 * time.Second
		}
		e := exchange{ready: at, started: at + v[0]}
		bands.record(t, e, e.started+v[1])
	}
	e := exchange{dir: 1, ready: 20 * time.Second, started: 21 * time.Second, dropped: true}
	bands.record(t, e, 24*time.Second)
	before, after := bands[0][2], bands[0][3]
	if before.bothLate != 1 || before.serviceLate != 1 || before.waitLate != 1 || before.combined != 1 ||
		len(before.ready) != 4 || len(after.ready) != 1 || after.ready[0] != probeDeadline ||
		bands[1][3].lost != 1 || len(bands[1][3].ready) != 0 {
		t.Fatal("deadline, loss or edge attribution")
	}
}
