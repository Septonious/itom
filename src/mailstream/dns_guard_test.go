package mailstream

import (
	"testing"
	"time"
)

func TestHybridDNSGuardDownwardOnly(t *testing.T) {
	var g hybridDNSGuard
	now := time.Now()
	s := AuxiliaryStatus{WireQPSLimit: 32, AuthReadRTTMS: 100, AuthControlRTTMS: 70, AuthenticatedAgeMS: 40}
	if got := g.observe(now, s); got != 32 {
		t.Fatal(got)
	}
	s.AuthReadRTTMS = 245
	now = now.Add(time.Second)
	s.WireAttempts += 12
	if got := g.observe(now, s); got != 32 {
		t.Fatalf("single transient sample cut rate: %d", got)
	}
	now = now.Add(time.Second)
	s.WireAttempts += 12
	if got := g.observe(now, s); got != 16 {
		t.Fatalf("sustained inflation did not cut rate: %d", got)
	}
	s.WireQPSLimit = 16
	s.AuthenticatedAgeMS = 1500
	now = now.Add(time.Second)
	if got := g.observe(now, s); got != 8 {
		t.Fatalf("lost authenticated progress did not cut rate: %d", got)
	}
	s.WireQPSLimit = 8
	s.AuthenticatedAgeMS = 20
	s.AuthReadRTTMS = 100
	now = now.Add(time.Second)
	if got := g.observe(now, s); got != 8 {
		t.Fatalf("rate increased after congestion: %d", got)
	}
}

func TestHybridDNSGuardIgnoresLocalPacing(t *testing.T) {
	var g hybridDNSGuard
	now := time.Now()
	s := AuxiliaryStatus{WireQPSLimit: 32, AuthenticatedAgeMS: 40}
	g.observe(now, s)
	for range 3 {
		now = now.Add(time.Second)
		s.LocalPacingCancels += 100
		s.WireAttempts += 15
		if got := g.observe(now, s); got != 32 {
			t.Fatalf("local pacing was treated as physical loss: %d", got)
		}
	}
	for i := range 2 {
		now = now.Add(time.Second)
		s.WireAttempts += 12
		s.Timeouts += 4
		want := 32
		if i == 1 {
			want = 16
		}
		if got := g.observe(now, s); got != want {
			t.Fatalf("physical loss: got %d want %d", got, want)
		}
	}
}
