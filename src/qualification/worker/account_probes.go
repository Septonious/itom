package main

import (
	"context"
	"sync"
	"time"

	"itom.local/qualification/fieldgate"
)

type probePhase struct {
	start time.Time
	name  string
}

type probePhases struct {
	mu      sync.RWMutex
	changes []probePhase
}

func (p *probePhases) set(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.changes = append(p.changes, probePhase{time.Now(), name})
}

func (p *probePhases) at(t time.Time) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for i := len(p.changes) - 1; i >= 0; i-- {
		if !t.Before(p.changes[i].start) {
			return p.changes[i].name
		}
	}
	return "idle"
}

// Each account owns its own fixed sequence of deadlines. A slow reply can
// consume the next slot on that account without suppressing another account.
// The returned function stops offers and joins all already-issued probes.
func startAccountProbes(ctx context.Context, started time.Time, accounts []string, interval, timeout time.Duration,
	phases *probePhases, ping func(context.Context, string) (time.Duration, error)) func() ([]fieldgate.AccountSample, *fieldgate.AccountProbeSchedule) {
	first := started.Add(time.Since(started).Truncate(time.Microsecond))
	var end time.Time
	stopped := make(chan struct{})
	perAccount := make([][]fieldgate.AccountSample, len(accounts))
	var workers sync.WaitGroup
	for index, account := range accounts {
		workers.Go(func() {
			next := first.Add(time.Duration(index) * interval)
			period := interval * time.Duration(len(accounts))
			timer := time.NewTimer(time.Until(next))
			defer timer.Stop()
			var lastReply time.Time
			for ; ; next = next.Add(period) {
				select {
				case <-timer.C:
				case <-stopped:
				}
				stopping := false
				select {
				case <-stopped:
					if !next.Before(end) {
						return
					}
					stopping = true
				default:
				}
				sample := fieldgate.AccountSample{Account: account, Phase: phases.at(next), SinceMS: next.Sub(started).Milliseconds()}
				switch {
				case next.Before(lastReply):
					sample.Error = "previous account probe outstanding at scheduled time"
				case stopping || time.Since(next) >= min(interval, timeout):
					sample.Error = "scheduled probe not issued"
				default:
					deadline := next.Add(timeout)
					call, cancel := context.WithDeadline(ctx, deadline)
					sample.IssueDelayUS = time.Since(next).Microseconds()
					elapsed, err := ping(call, account)
					lastReply = time.Now()
					cancel()
					sample.TransportRTT = float64(elapsed) / float64(time.Millisecond)
					sample.RTT = float64(lastReply.Sub(next)) / float64(time.Millisecond)
					switch {
					case err != nil:
						sample.Error = err.Error()
					case lastReply.After(deadline):
						sample.Error = context.DeadlineExceeded.Error()
					case elapsed <= 0:
						sample.Error = "invalid transport RTT"
					}
				}
				perAccount[index] = append(perAccount[index], sample)
				timer.Reset(time.Until(next.Add(period)))
			}
		})
	}
	return func() ([]fieldgate.AccountSample, *fieldgate.AccountProbeSchedule) {
		end = started.Add(time.Since(started).Truncate(time.Microsecond))
		close(stopped)
		workers.Wait()
		window := &fieldgate.AccountProbeSchedule{StartUS: first.Sub(started).Microseconds(), EndUS: end.Sub(started).Microseconds(), IntervalUS: interval.Microseconds()}
		var rows []fieldgate.AccountSample
		for round := 0; len(accounts) > 0 && round < len(perAccount[0]); round++ {
			for _, account := range perAccount {
				if round < len(account) {
					rows = append(rows, account[round])
				}
			}
		}
		// Stop and an already issued slot can share a microsecond. Include
		// that slot in the half-open reporting window, without adding an offer.
		if len(rows) > 0 && window.StartUS+int64(len(rows)-1)*window.IntervalUS == window.EndUS {
			window.EndUS++
		}
		return rows, window
	}
}
