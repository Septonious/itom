package outlook

import "testing"

func TestLimits(t *testing.T) {
	c := Credit{100, 40, 120, 110, 80, 30, 90}
	if c.SendableNewBytes() != 10 {
		t.Fatal(c)
	}
	c.SessionSent = 121
	if c.SendableNewBytes() != 0 {
		t.Fatal("underflow")
	}
	c = Credit{^uint64(0), 0, ^uint64(0), 0, ^uint64(0), 0, 17}
	if c.SendableNewBytes() != 17 {
		t.Fatal("overflow")
	}
}
func TestTrial(t *testing.T) {
	a := Window{1000, 1, 100, true, true, false}
	b := a
	b.SinkBytes = 1200
	if !KeepExtraWorker(a, b, .10, 5) {
		t.Fatal("healthy gain")
	}
	b.SmallP95MS = 106
	if KeepExtraWorker(a, b, .10, 5) {
		t.Fatal("tail regression")
	}
	b.SmallP95MS = 100
	b.Stalled = true
	if KeepExtraWorker(a, b, .10, 5) {
		t.Fatal("stall")
	}
	b.Stalled = false
	b.EnoughSamples = false
	if KeepExtraWorker(a, b, .10, 5) {
		t.Fatal("missing data")
	}
	b.EnoughSamples = true
	b.Backlogged = false
	if KeepExtraWorker(a, b, .10, 5) {
		t.Fatal("no demand")
	}
	b.Backlogged = true
	b.Seconds = 2
	if KeepExtraWorker(a, b, .10, 5) {
		t.Fatal("window normalization")
	}
}
