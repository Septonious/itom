package imap

import (
	"bytes"
	"context"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// Collect actual local mailbox-operation timings using ordinary text messages.
// This is an integration check of observation semantics, not an application
// RTT, link-capacity experiment, or transport qualification result.
func TestLoopbackObservedTiming(t *testing.T) {
	cfg, _ := tlsFixture(t)
	cfg.MaxMessageBytes = 128 << 10
	cfg.Timeout = 2 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	writer, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	reader, err := ConnectTLS(ctx, cfg, "test-user", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	model, err := estimate.NewEstimator(1, 1, time.Minute, time.Millisecond, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	sizes := []int{16 << 10, 64 << 10}
	for i, n := range sizes {
		body := bytes.Repeat(append(bytes.Repeat([]byte("x"), 62), '\r', '\n'), n/64)
		msg := sizeExperimentMessage(body, i)
		t0 := time.Now()
		ref, err := writer.Append(ctx, "INBOX", msg)
		if err != nil {
			t.Fatal(err)
		}
		t1 := time.Now()
		got, err := reader.Read(ctx, ref)
		if err != nil || !bytes.Equal(got, msg) {
			t.Fatal("message mismatch", err)
		}
		t2 := time.Now()
		for _, v := range []struct {
			kind     estimate.Kind
			end      time.Time
			duration time.Duration
		}{{estimate.AppendCompletion, t1, t1.Sub(t0)}, {estimate.ReadCompletion, t2, t2.Sub(t1)}, {estimate.VerifiedDelivery, t2, t2.Sub(t0)}} {
			o := estimate.Observation{Generation: 1, Path: 0, Direction: estimate.Upload, Kind: v.kind, Phase: estimate.Idle, Sequence: uint64(i + 1), At: v.end.Sub(start), Duration: v.duration, Outcome: estimate.Measured, LiteralBytes: uint64(len(msg))}
			if ok, err := model.Fold(o); !ok || err != nil {
				t.Fatal(ok, err)
			}
			if ok, err := model.Fold(o); ok || err != nil {
				t.Fatal("duplicate accepted", ok, err)
			}
		}
		t.Logf("MAILBOX_TIMING body=%d literal=%d append_us=%d read_us=%d verified_us=%d", n, len(msg), t1.Sub(t0).Microseconds(), t2.Sub(t1).Microseconds(), t2.Sub(t0).Microseconds())
	}
	snap, err := model.Model(time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	p := snap.Timing.Paths[0]
	for _, k := range []estimate.Kind{estimate.AppendCompletion, estimate.ReadCompletion, estimate.VerifiedDelivery} {
		if d := p.Measurements[estimate.Upload][k][estimate.Idle]; d.Count != 2 || d.KnownSizes != 2 || d.State != estimate.Fresh {
			t.Fatal(d)
		}
		for i, n := range sizes {
			literal := uint64(len(sizeExperimentMessage(make([]byte, n), i)))
			d := p.BySize[estimate.Upload][k][estimate.ClassifyLiteral(literal)][estimate.Idle]
			if d.Count != 1 || d.MeanLiteralBytes != literal {
				t.Fatal(d)
			}
		}
		if d := p.Measurements[estimate.Download][k][estimate.Idle]; d.State != estimate.Unknown {
			t.Fatal("invented reverse-direction evidence", d)
		}
	}
	if c := snap.Capacity.Paths[0][estimate.Upload]; c.Observed.State != estimate.Unknown || c.Saturated.State != estimate.Unknown {
		t.Fatal("invented capacity", c)
	}
	if err := model.Reset(2); err != nil {
		t.Fatal(err)
	}
	after, err := model.Model(0)
	if err != nil || after.Generation != 2 || after.Timing.Paths[0].Measurements[estimate.Upload][estimate.VerifiedDelivery][estimate.Idle].State != estimate.Unknown {
		t.Fatal("epoch retained old evidence", err)
	}
}
