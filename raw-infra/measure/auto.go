package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

type loadWindow struct {
	Condition       string
	TargetBPS       int
	StartMS, WallMS float64
	VerifiedBytes   int
	Result          string
}

type allowance struct{ left int64 }

func (a *allowance) take(l *collector, idx int, name string, bytes int64) bool {
	if bytes > a.left {
		l.check(idx, name, "skipped", "logical payload budget reached")
		l.warn(name + " skipped for payload budget")
		return false
	}
	a.left -= bytes
	return true
}

func automatic(ctx context.Context, c Config, l *collector, progress func(string)) error {
	a := allowance{c.BudgetMB * 1_000_000}
	var sizeSum int64
	for _, s := range c.Sizes {
		sizeSum += int64(s)
	}
	visibilityBytes := 2 * int64(c.Samples) * sizeSum
	progress("DNS, TLS and public IMAP capabilities")
	publicErr := stage(ctx, l, -1, "public endpoint", 20*time.Second, func(ctx context.Context) error {
		x, e := open(ctx, c, -1, 0, 1, l)
		if e != nil {
			return e
		}
		defer x.close()
		return x.timed(l, "pre-auth-noop", 1, 0, -1, 0, 0, func() error { return x.c.Noop().Wait() })
	})
	if publicErr == nil {
		stage(ctx, l, -1, "reconnect and TLS resumption", 20*time.Second, func(ctx context.Context) error {
			x, e := open(ctx, c, -1, 0, 1, l)
			if e != nil {
				return e
			}
			defer x.close()
			return nil
		})
	}
	if len(c.Accounts) == 0 {
		l.check(-1, "mailbox measurements", "unavailable", "supply a test mailbox for authenticated capabilities, timing and goodput")
		return publicErr
	}
	if c.Token != "" {
		progress("Two-endpoint echo")
		stage(ctx, l, 0, "remote paired echo", 4*time.Minute, func(ctx context.Context) error {
			plan, e := peerPlan(ctx, c, l)
			if e != nil {
				return e
			}
			var charge int64 = 64
			for _, s := range plan.Sizes {
				charge += int64(s) * int64(plan.Samples) * 5
			}
			if !a.take(l, 0, "remote paired echo", charge) {
				return nil
			}
			return echoRun(ctx, plan, l, progress)
		})
	} else {
		l.check(-1, "remote paired echo", "unavailable", "no Linux peer token supplied")
	}
	var active, authenticated []int
	for i := range c.Accounts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		progress(fmt.Sprintf("Account %d of %d · capabilities and folder operations", i+1, len(c.Accounts)))
		if !a.take(l, i, "account operations", 2048) {
			continue
		}
		if e := stage(ctx, l, i, "authenticated session", 35*time.Second, func(ctx context.Context) error { return sessionInventory(ctx, c, l, i) }); e != nil {
			continue
		}
		authenticated = append(authenticated, i)
		ready := false
		err := stage(ctx, l, i, "scratch mailbox setup and inventory", 45*time.Second, func(ctx context.Context) error {
			p, err := newPair(ctx, c, l, i, 0, 1, "RAWINFRA-"+NewToken(), true)
			if err != nil && transientConnection(err) && ctx.Err() == nil {
				l.check(i, "scratch setup retry", outcome(err), "new connection and fresh folder name")
				p, err = newPair(ctx, c, l, i, 0, 1, "RAWINFRA-"+NewToken(), true)
			}
			if err != nil {
				return err
			}
			defer p.close(l)
			ready = true
			return inventory(ctx, c, l, i, p)
		})
		if !ready {
			l.check(i, "literal, publication, load and transfer measurements", "skipped", "scratch mailbox unavailable: "+outcome(err))
			continue
		}
		active = append(active, i)
		if a.take(l, i, "literal syntax", 65536) {
			stage(ctx, l, i, "literal syntax", 45*time.Second, func(ctx context.Context) error { return literalTests(ctx, c, l, i) })
		}
		// Full size sweep on the reference account. Independently sample a short
		// record on every other login, even when more accounts than workers exist.
		sizes := c.Sizes
		charge := visibilityBytes
		if len(active) > 1 {
			sizes = []int{c.Sizes[0]}
			charge = int64(c.Sizes[0]) * int64(c.Samples) * 2
		}
		for _, method := range []string{"SEARCH", "IDLE"} {
			name := "publication " + method
			if !a.take(l, i, name, charge) {
				continue
			}
			progress(fmt.Sprintf("Account %d · %s visibility", i+1, method))
			stage(ctx, l, i, name, 2*time.Minute, func(ctx context.Context) error { return visibilitySweep(ctx, c, l, i, sizes, method) })
		}
	}
	if len(authenticated) == 0 {
		return errors.New("no authenticated test mailbox")
	}
	first := authenticated[0]
	progress("Quiet connection and first command after idle")
	stage(ctx, l, first, "quiet connection", time.Duration(c.QuietSeconds+30)*time.Second, func(ctx context.Context) error {
		return quiet(ctx, c, l, first, time.Duration(c.QuietSeconds)*time.Second)
	})
	if len(active) == 0 {
		return ctx.Err()
	}
	first = active[0]
	if c.MaxConnections >= 4 {
		if a.take(l, first, "same-device two-leg echo", visibilityBytes*2) {
			progress("Two mailbox legs on this device")
			stage(ctx, l, first, "same-device two-leg echo", 2*time.Minute, func(ctx context.Context) error { return localEcho(ctx, c, l, first) })
		}
		if a.take(l, first, "idle and burst cycles", 10_000_000) {
			progress("Idle, burst, recovery cycles")
			stage(ctx, l, first, "idle and burst cycles", 90*time.Second, func(ctx context.Context) error { return cycles(ctx, c, l, first, time.Second) })
		}
	} else {
		l.check(first, "same-device echo and burst cycles", "skipped", "requires four sockets within the configured connection budget")
	}
	levels := slices.Clone(c.Parallel)
	if n := min(len(active), c.MaxConnections/2); n > 0 && !slices.Contains(levels, n) {
		levels = append(levels, n)
	}
	slices.Sort(levels)
	levels = slices.Compact(levels)
	// First get a spread across all feasible levels. Optional same-login repeats
	// follow so a single account cannot exhaust the budget before the comparison.
	type transfer struct {
		layout  string
		ids     []int
		n, size int
	}
	var sweeps []transfer
	var oneMessage, observationBytes int64
	for _, layout := range []string{"spread", "same-login"} {
		ids := active
		if layout == "same-login" {
			if len(active) < 2 {
				break
			}
			ids = active[:1]
		}
		for _, n := range levels {
			if layout == "same-login" && n == 1 {
				continue
			}
			sizes := []int{slices.Max(c.Sizes)}
			if n == 1 {
				sizes = c.Sizes
			}
			for _, size := range sizes {
				sweeps = append(sweeps, transfer{layout, ids, n, size})
				oneMessage += int64(n) * int64(size) * 5
				if size >= 65536 && 2*n+2 <= c.MaxConnections {
					observationBytes += 3 * int64(c.Samples) * 128
				}
			}
		}
	}
	// Keep the entire concurrency comparison within budget where even one body
	// per worker fits. Always disclose its actual sample count.
	messages := max(1, min(int64(c.Messages), (a.left-observationBytes)/max(int64(1), oneMessage)))
	trial := c
	trial.Messages = int(messages)
	for _, s := range sweeps {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := fmt.Sprintf("%s · %d workers · %d B", s.layout, s.n, s.size)
		charge := int64(s.n) * int64(s.size) * messages * 5
		if s.size >= 65536 && 2*s.n+2 <= c.MaxConnections {
			charge += 3 * int64(c.Samples) * 128
		}
		if !a.take(l, -1, name, charge) {
			continue
		}
		progress(name)
		stage(ctx, l, -1, name, 2*time.Minute, func(ctx context.Context) error { return group(ctx, trial, l, s.n, s.size, s.ids, s.layout) })
	}

	return ctx.Err()
}

func cycles(ctx context.Context, c Config, l *collector, idx int, period time.Duration) error {
	probe, e := newPair(ctx, c, l, idx, 0, 1, "RAWINFRA-"+NewToken(), true)
	if e != nil {
		return e
	}
	defer probe.close(l)
	load, e := newPair(ctx, c, l, idx, 1, 1, "RAWINFRA-"+NewToken(), true)
	if e != nil {
		return e
	}
	defer load.close(l)
	seq, loadSeq := 0, 0
	for cycle := 1; cycle <= 2; cycle++ {
		for _, rate := range []int{0, 100_000, 0, 500_000, 0, 2_000_000, 0, 5_000_000, 0} {
			name := fmt.Sprintf("cycle-%d/%d-bps", cycle, rate)
			start := time.Now()
			end := start.Add(period)
			type transferred struct {
				bytes int
				err   error
			}
			done := make(chan transferred, 1)
			go func() {
				n := 0
				if rate > 0 {
					// Each byte is really appended and fetched. A slow provider will cause
					// the delivered rate to fall below the offered rate.
					unit := min(32_768, max(1, rate/8/4))
					target := int(float64(rate) / 8 * period.Seconds())
					for n < target && time.Now().Before(end) {
						size := min(unit, target-n)
						loadSeq++
						body := message(load.folder, loadSeq, size, c.Encoding)
						err := load.append(l, "burst-append", body, size)
						if err == nil {
							err = load.rd.waitPoll(ctx, uint32(loadSeq), c)
						}
						if err == nil {
							err = load.fetch(l, "burst-fetch", uint32(loadSeq), body, size)
						}
						if err != nil {
							done <- transferred{n, err}
							return
						}
						n += size
						next := start.Add(time.Duration(float64(n) * 8 / float64(rate) * float64(time.Second)))
						if err = sleepContext(ctx, time.Until(next)); err != nil {
							done <- transferred{n, err}
							return
						}
					}
				}
				done <- transferred{n, nil}
			}()
			var observed error
			for j := 0; j < c.Samples && time.Now().Before(end); j++ {
				seq++
				observed = publication(ctx, c, l, probe, seq, 64, "SEARCH", name)
				if observed != nil {
					break
				}
				if observed = sleepContext(ctx, min(time.Until(end), 200*time.Millisecond)); observed != nil {
					break
				}
			}
			transfer := <-done
			if observed == nil {
				observed = transfer.err
			}
			if observed == nil {
				observed = sleepContext(ctx, time.Until(end))
			}
			l.r.Load = append(l.r.Load, loadWindow{name, rate, ms(start.Sub(l.start)), ms(time.Since(start)), transfer.bytes, outcome(observed)})
			if observed != nil {
				return observed
			}
		}
	}
	return nil
}
