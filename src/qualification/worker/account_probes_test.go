package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"itom.local/qualification/fieldgate"
)

func TestScheduledProbesKeepSamplingHealthyAccountAcrossAStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var phase probePhases
		phase.set("idle")
		stop := startAccountProbes(t.Context(), start, []string{"slow", "healthy"}, fieldgate.HomeProbeInterval, time.Second, &phase,
			func(_ context.Context, account string) (time.Duration, error) {
				delay := 15 * time.Millisecond
				if account == "slow" {
					delay = 850 * time.Millisecond
				}
				time.Sleep(delay)
				return delay, nil
			})
		time.Sleep(450 * time.Millisecond)
		phase.set("loaded")
		time.Sleep(250 * time.Millisecond)
		phase.set("recovery")
		time.Sleep(675 * time.Millisecond)
		samples, schedule := stop()
		if len(samples) != 6 || schedule.EndUS != 1_375_000 {
			t.Fatalf("schedule %+v, observations %+v", schedule, samples)
		}
		for i, s := range samples {
			if s.SinceMS != int64(i)*250 {
				t.Fatalf("slot %d: %+v", i, s)
			}
			if i%2 == 1 && (s.Account != "healthy" || s.Error != "" || s.RTT != 15) {
				t.Fatalf("healthy account suppressed at slot %d: %+v", i, s)
			}
		}
		if s := samples[2]; s.Account != "slow" || s.Phase != "loaded" || s.Error == "" || s.RTT != 0 {
			t.Fatalf("missed slot lost its original phase: %+v", s)
		}
		if s := samples[4]; s.RTT != 850 || s.Error != "" || s.Phase != "recovery" {
			t.Fatalf("last issued probe was truncated at shutdown: %+v", s)
		}
	})
}

func TestScheduledProbeDeadlineIncludesTimeBeforeSubmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var phase probePhases
		phase.set("idle")
		stop := startAccountProbes(t.Context(), start, []string{"a"}, fieldgate.HomeProbeInterval, 100*time.Millisecond, &phase,
			func(ctx context.Context, _ string) (time.Duration, error) {
				if deadline, ok := ctx.Deadline(); !ok || !deadline.Equal(start.Add(100*time.Millisecond)) {
					return 0, errors.New("wrong deadline")
				}
				<-ctx.Done()
				return 0, ctx.Err()
			})
		time.Sleep(150 * time.Millisecond)
		samples, _ := stop()
		if len(samples) != 1 || samples[0].Error != context.DeadlineExceeded.Error() || samples[0].RTT != 100 {
			t.Fatal(samples)
		}
	})
}

func TestScheduledProbeIssuedAtStopBoundaryIsCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var phase probePhases
		stop := startAccountProbes(t.Context(), start, []string{"a", "b"}, fieldgate.HomeProbeInterval, time.Second, &phase,
			func(context.Context, string) (time.Duration, error) {
				time.Sleep(time.Millisecond)
				return time.Millisecond, nil
			})
		time.Sleep(fieldgate.HomeProbeInterval)
		synctest.Wait()
		samples, schedule := stop()
		if len(samples) != 2 || samples[1].Error != "" || schedule.EndUS != 250_001 {
			t.Fatalf("issued boundary sample lost: %+v, %+v", samples, schedule)
		}
	})
}
