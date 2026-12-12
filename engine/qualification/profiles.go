package qualification

import (
	"errors"
	"fmt"
	"time"
)

// Profile builders are proposed new local qualification inputs. They are not
// recovered historical trial results. The historical engines must be rerun on
// exactly these manifests for a valid comparison.
func profileProbes(c *Campaign) {
	s := &c.Scenario
	s.Probes = nil
	c.Targets = nil
	for _, w := range c.Workloads {
		for at := w.At; at < w.Until; at += time.Second {
			deadline := min(at+750*time.Millisecond, w.Until)
			for a := 0; a <= s.Accounts; a++ {
				id := fmt.Sprintf("%d/%d", at/time.Second, a)
				s.Probes = append(s.Probes, ProbeSpec{ID: id, At: at, Deadline: deadline})
				c.Targets = append(c.Targets, ProbeTarget{ID: id, Account: a})
			}
		}
	}
}
func appendWork(c *Campaign, kind string, d time.Duration, up, down Offer, unit uint64) {
	at := time.Duration(0)
	if n := len(c.Workloads); n > 0 {
		at = c.Workloads[n-1].Until
	}
	c.Workloads = append(c.Workloads, Workload{At: at, Until: at + d, Kind: kind, Up: up, Down: down, UnitBytes: unit})
	c.Scenario.Duration = at + d
}

// HomeCampaign models a 500/500 Mbps client path, a separate 1 Gbps peer,
// 15 configured accounts and a fixed grant of eight. RTT ranges match the
// historical qualification guide; the exact proposed workload and provider
// delay are encoded here, not claimed to be identical to its old runner.
func HomeCampaign(mode string, seed int64, bulk time.Duration, storeDelay time.Duration) (Campaign, error) {
	if bulk != 15*time.Second && bulk != 60*time.Second {
		return Campaign{}, errors.New("home bulk duration must be 15s or 60s")
	}
	c := Campaign{Version: 1, Scenario: Scenario{Version: 1, Name: fmt.Sprintf("home-%ds", bulk/time.Second), Step: time.Second, Warmup: 5 * time.Second, Sliding: 10 * time.Second, Seed: seed, Accounts: 8}, ConfiguredAccounts: 15, LiteralMode: mode}
	idle := Offer{}
	appendWork(&c, "idle", 5*time.Second, idle, idle, 0)
	for cycle := 0; cycle < 2; cycle++ {
		for i, rate := range []uint64{100_000, 500_000, 2_000_000, 5_000_000} {
			streams := []int{1, 4, 8, 8}[i]
			offer := Offer{Streams: streams, OfferedBPS: rate}
			appendWork(&c, "light", 3*time.Second, offer, offer, 1024)
			appendWork(&c, "idle", 3*time.Second, idle, idle, 0)
		}
	}
	sat := Offer{Streams: 8, Saturated: true}
	appendWork(&c, "bulk", bulk, idle, sat, 64<<10)
	appendWork(&c, "idle", 5*time.Second, idle, idle, 0)
	appendWork(&c, "bulk", bulk, sat, idle, 64<<10)
	appendWork(&c, "idle", 5*time.Second, idle, idle, 0)
	appendWork(&c, "bulk", bulk, sat, sat, 64<<10)
	appendWork(&c, "idle", 5*time.Second, idle, idle, 0)
	for at := time.Duration(0); at < c.Scenario.Duration; at += time.Second {
		i := int(at / time.Second)
		raw := []time.Duration{15, 20, 30, 25}[i%4] * time.Millisecond
		peer := []time.Duration{20, 30, 40, 25}[i%4] * time.Millisecond
		c.Scenario.Phases = append(c.Scenario.Phases, LinkPhase{At: at, RawRTT: raw, StoreDelay: storeDelay, UpBPS: 500_000_000, DownBPS: 500_000_000})
		c.PeerPhases = append(c.PeerPhases, LinkPhase{At: at, RawRTT: peer, UpBPS: 1_000_000_000, DownBPS: 1_000_000_000})
	}
	profileProbes(&c)
	return c, c.Validate()
}

// VariableCellularCampaign is a proposed hostile fixed-grant workload. The
// rate dip and latency changes come from the architectural envelope, not a
// recovered cellular trace. Its absolute home-rate gate must not be used.
func VariableCellularCampaign(mode string, seed int64) (Campaign, error) {
	c := Campaign{Version: 1, Scenario: Scenario{Version: 1, Name: "cellular-variable", Step: time.Second, Warmup: 5 * time.Second, Sliding: 5 * time.Second, Seed: seed, Accounts: 4, Phases: []LinkPhase{
		{At: 0, RawRTT: 30 * time.Millisecond, StoreDelay: 40 * time.Millisecond, UpBPS: 10_000_000, DownBPS: 20_000_000},
		{At: 12 * time.Second, RawRTT: 80 * time.Millisecond, StoreDelay: 70 * time.Millisecond, UpBPS: 5_000_000, DownBPS: 10_000_000, LossPPM: 5000},
		{At: 20 * time.Second, RawRTT: 200 * time.Millisecond, StoreDelay: 100 * time.Millisecond, UpBPS: 1_000_000, DownBPS: 1_000_000, LossPPM: 30000},
		{At: 28 * time.Second, RawRTT: 120 * time.Millisecond, StoreDelay: 80 * time.Millisecond, UpBPS: 3_000_000, DownBPS: 5_000_000, LossPPM: 10000},
		{At: 38 * time.Second, RawRTT: 50 * time.Millisecond, StoreDelay: 50 * time.Millisecond, UpBPS: 10_000_000, DownBPS: 20_000_000, LossPPM: 1000},
	}}, ConfiguredAccounts: 15, LiteralMode: mode, PeerPhases: []LinkPhase{{At: 0, RawRTT: 30 * time.Millisecond, UpBPS: 1_000_000_000, DownBPS: 1_000_000_000}}}
	idle := Offer{}
	light := Offer{Streams: 1, OfferedBPS: 500_000}
	sat := Offer{Streams: 4, Saturated: true}
	appendWork(&c, "idle", 5*time.Second, idle, idle, 0)
	appendWork(&c, "light", 5*time.Second, light, light, 1024)
	appendWork(&c, "bulk", 40*time.Second, sat, sat, 16<<10)
	appendWork(&c, "idle", 10*time.Second, idle, idle, 0)
	profileProbes(&c)
	return c, c.Validate()
}
