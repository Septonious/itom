package accountpolicy

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// RC12 did not expose quality IDs, baseline count, or distinct hard-fault
// reasons. This is a first-proposal counterfactual, NOT a performance replay.
// A missing nearby runtime pressure snapshot is conservatively treated as
// severe. Never fabricate post-expansion rates or RTT.
func TestRC13FieldFirstProposal(t *testing.T) {
	b, err := os.ReadFile("testdata/rc12-controller-replay.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		OffsetMS                            int64
		Reason                              string
		Target                              int
		Local, Peer                         Observation
		LocalHardPressure, PeerHardPressure *bool
	}
	if err = json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 104 {
		t.Fatalf("unexpected captured window count %d", len(rows))
	}
	var p Controller
	base := time.Unix(1000, 0)
	for _, x := range rows {
		at := base.Add(time.Duration(x.OffsetMS) * time.Millisecond)
		// Known healthy evidence is permitted; unknown baseline is not used
		// to manufacture a fast path. Sequence identity unavailable in RC12;
		// WAIT_FRESH_PEER means no independent peer decision was made.
		x.Local.BaselineSamples, x.Peer.BaselineSamples = 5, 5
		x.Local.Severe = x.LocalHardPressure == nil || *x.LocalHardPressure
		x.Peer.Severe = x.PeerHardPressure == nil || *x.PeerHardPressure
		p.RememberLocal(at, x.Local)
		var d Decision
		if x.Reason == "WAIT_FRESH_PEER" {
			d = p.NoNewPeer(at, 8, 15, !x.Peer.Fresh, x.Local)
		} else {
			d = p.Decide(at, 8, 8, 15, x.Local, x.Peer, false)
		}
		if d.Target != 8 {
			if d.Target != 10 || d.Reason != "EXPLORE_TRIAL" {
				t.Fatal("unbounded proposal", x.OffsetMS, d)
			}
			t.Logf("first bounded counterfactual proposal at +%.3fs: %d -> %d; historical target %d; stop before counterfactual transition", float64(x.OffsetMS)/1000, 8, d.Target, x.Target)
			return
		}
	}
	// Missing measurement identity and cross-endpoint timing mean a replay
	// is allowed to be inconclusive; do not force an expansion in the test.
	t.Log("no safe proposal under conservative snapshot-aligned pressure assumptions")
}
