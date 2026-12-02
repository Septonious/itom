package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"itom.local/core/tunnel"
)

// Source: paired RC3 captures 2026-11-28 20:22:24–27 and 20:22:52–57 UTC.
// The first window had 16 opens, 34,136 received session payload bytes, no
// outstanding bulk, and a 296 ms heartbeat. The second had 21 additional
// opens across two samples. TLS handshakes count towards transport payload.
// Recreate the open pattern, not the measured RTT (no injected delay here).
type fieldBurstPhase struct {
	Name          string    `json:"name"`
	Streams       int       `json:"streams"`
	Verified      int       `json:"verified_streams"`
	VerifiedBytes int       `json:"verified_echo_bytes"`
	Application   []float64 `json:"application_ms"`
	Heartbeat     []float64 `json:"heartbeat_ms"`
	OpenMillis    []float64 `json:"open_tls_ms"`
}

func runFieldBursts(ctx context.Context, repeats int, dial func(context.Context) (net.Conn, error), ping func() (float64, error), diagnostics func() string, setPhase func(string), results *[]fieldBurstPhase) error {
	var previous int64
	read := func(p *fieldBurstPhase) error {
		var s struct{ Probe tunnel.ProbeSnapshot }
		if err := json.Unmarshal([]byte(diagnostics()), &s); err != nil {
			return err
		}
		if s.Probe.SampledAtMS > previous {
			previous = s.Probe.SampledAtMS
			if s.Probe.Failure != "" {
				return fmt.Errorf("heartbeat failed: %s", s.Probe.Failure)
			}
			if s.Probe.RTTMillis > 0 {
				p.Heartbeat = append(p.Heartbeat, float64(s.Probe.RTTMillis))
			}
		}
		return nil
	}
	// Discard the probe that pre-dated the start of the measurement.
	if err := read(&fieldBurstPhase{}); err != nil {
		return err
	}
	for i := 0; i < repeats; i++ {
		for _, n := range []int{0, 16, 21} {
			phase := fieldBurstPhase{Name: fmt.Sprintf("trial_%d_open_%d", i+1, n), Streams: n}
			setPhase(phase.Name)
			start := time.Now()
			runCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			type completed struct {
				duration float64
				err      error
			}
			done := make(chan completed, n)
			var wg sync.WaitGroup
			barrier := make(chan struct{})
			for j := 0; j < n; j++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-barrier
					begin := time.Now()
					c, e := dial(runCtx)
					ms := float64(time.Since(begin).Microseconds()) / 1000
					if e == nil {
						defer c.Close()
						stop := context.AfterFunc(runCtx, func() { c.Close() })
						defer stop()
						c.SetDeadline(time.Now().Add(8 * time.Second))
						// Two 768-byte application writes, independently verified. TLS
						// handshake/response traffic is additional; not a fake fixed delay.
						buf := make([]byte, 768)
						got := make([]byte, len(buf))
						for k := 0; k < 2 && e == nil; k++ {
							fill(buf, uint64(k*len(buf)))
							var nw int
							nw, e = c.Write(buf)
							if e == nil && nw != len(buf) {
								e = io.ErrShortWrite
							}
							if e == nil {
								_, e = io.ReadFull(c, got)
							}
							if e == nil && !valid(got, uint64(k*len(buf))) {
								e = fmt.Errorf("burst echo corrupted")
							}
							if k == 0 && e == nil {
								select {
								case <-time.After(120 * time.Millisecond):
								case <-runCtx.Done():
									e = runCtx.Err()
								}
							}
						}
						// Retain the new TCP connections through the short burst rather
						// than synthesizing simultaneous FINs immediately after handshake.
						if e == nil {
							select {
							case <-time.After(1500 * time.Millisecond):
							case <-runCtx.Done():
								e = runCtx.Err()
							}
						}
					}
					done <- completed{ms, e}
				}()
			}
			close(barrier)
			var failure error
			for time.Since(start) < 5*time.Second || phase.Verified < n {
				ms, e := ping()
				if e != nil {
					failure = e
					break
				}
				phase.Application = append(phase.Application, ms)
				if e = read(&phase); e != nil {
					failure = e
					break
				}
				for drained := false; !drained; {
					select {
					case res := <-done:
						if res.err != nil {
							failure = res.err
							drained = true
						} else {
							phase.Verified++
							phase.VerifiedBytes += 1536
							phase.OpenMillis = append(phase.OpenMillis, res.duration)
						}
					default:
						drained = true
					}
				}
				if failure != nil {
					break
				}
				select {
				case <-runCtx.Done():
					failure = runCtx.Err()
				case <-time.After(40 * time.Millisecond):
				}
				if failure != nil {
					break
				}
			}
			cancel()
			wg.Wait()
			*results = append(*results, phase)
			if failure != nil {
				return fmt.Errorf("%s: %w", phase.Name, failure)
			}
			if phase.Verified != n {
				return fmt.Errorf("%s: only %d/%d streams verified", phase.Name, phase.Verified, n)
			}
		}
	}
	return nil
}
