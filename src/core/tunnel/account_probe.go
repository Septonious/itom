package tunnel

import (
	"context"
	"time"
)

const accountProbeInterval = time.Second

// Sweep the active grant on a single worker. A slow mailbox can miss its
// deadline without blocking session health probes or skipping the next slot.
func (c *Client) sampleAccountRTT(ctx context.Context) {
	defer c.workers.Done()
	ticker := time.NewTicker(accountProbeInterval)
	defer ticker.Stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case scheduled := <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			first, next := "", ""
			for _, line := range c.link.Snapshot().Lines {
				if !line.Allocated || !line.Ready || !line.ControlWriter || line.PeerUnavailable {
					continue
				}
				id := line.Account
				if first == "" || id < first {
					first = id
				}
				if id > last && (next == "" || id < next) {
					next = id
				}
			}
			if next == "" {
				next = first
			}
			if next == "" {
				continue
			}
			last = next
			c.recordAccountProbe(ctx, next, scheduled)
		}
	}
}

func (c *Client) recordAccountProbe(ctx context.Context, account string, scheduled time.Time) {
	probe, stop := context.WithDeadline(ctx, scheduled.Add(accountProbeInterval))
	started := time.Now()
	var rtt time.Duration
	err := probe.Err()
	if err == nil {
		rtt, err = c.PingAccount(probe, account)
	}
	stop()
	_ = c.trace.record(map[string]any{
		"Event": "client_account_probe", "Revision": TransportRevision, "ProbeScope": "ingress_same_account_echo",
		"Account": account, "ScheduledAtUS": scheduled.UnixMicro(), "StartedAtUS": started.UnixMicro(),
		"SampledAtMS": time.Now().UnixMilli(), "ElapsedUS": time.Since(started).Microseconds(), "RTTUS": rtt.Microseconds(), "Failure": failureCode(err),
	})
}
