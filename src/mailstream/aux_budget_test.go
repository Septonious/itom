package mailstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	md "github.com/Septonious/multidns/core"
)

func TestAuxBudgetFeedbackReservation(t *testing.T) {
	// Illustrative 40 kbps feedback; not a physical 100 Mbps benchmark.
	start := time.Unix(1000, 0)
	var b auxiliaryBudget
	for i := range auxBudgetBuckets {
		b.offerFeedback(start.Add(time.Duration(i)*auxBudgetInterval), 250000, 1250)
	}
	if b.feedbackNow != 40000 || b.feedbackMean != 40000 || b.reserve != 96000 || b.dataRate != 91500 {
		t.Fatalf("reservation %+v", b)
	}
	now := start.Add(19 * auxBudgetInterval)
	for _, tc := range []struct{ capacity, limit int64 }{{0, 0}, {250000, 91500}, {500000, 279000}, {1000000, 654000}, {1500000, 1029000}, {3000000, 2154000}, {5000000, 3654000}} {
		b.refresh(now, tc.capacity)
		if b.dataRate != tc.limit || b.totalRate != tc.capacity*3/4 || b.dataRate+b.reserve != b.totalRate {
			t.Fatalf("capacity %d: %+v", tc.capacity, b)
		}
		t.Logf("capacity=%d bps feedback current=%d mean=%d reserve=%d data_limit=%d", tc.capacity, b.feedbackNow, b.feedbackMean, b.reserve, b.dataRate)
	}
	b.offerFeedback(now.Add(auxBudgetInterval), 250000, 10000)
	if b.dataRate != 0 || b.reserve != 187500 || b.tokens != 0 {
		t.Fatal("burst did not block data", b)
	}
	b.refresh(now.Add(3*auxBudgetInterval), 250000)
	if b.feedbackNow != 0 || b.feedbackMean == 0 || b.reserve <= auxFeedbackMarginBPS {
		t.Fatal("history lost too soon", b)
	}
	b.refresh(now.Add(6*time.Second), 250000)
	if b.feedbackNow != 0 || b.feedbackMean != 0 || b.reserve != 16000 || b.dataRate != 171500 {
		t.Fatal("old feedback did not age out", b)
	}
}

func TestAuxBudgetHardRateAndCapacityCollapse(t *testing.T) {
	start := time.Unix(1000, 0)
	var b auxiliaryBudget
	b.refresh(start, 2000000)
	var scheduled int64
	for i := 1; i <= 1000; i++ {
		b.refresh(start.Add(time.Duration(i)*10*time.Millisecond), 2000000)
		for range 5 {
			scheduled += int64(b.take(16384))
		}
	}
	if scheduled > 1484000*10/8 || scheduled < 1484000*10/8-1000 {
		t.Fatal("75% aggregate rate", scheduled)
	}
	now := start.Add(11 * time.Second)
	b.refresh(now, 2000000)
	b.refresh(now, 250000)
	if b.dataRate != 171500 || b.tokens > b.burst() || b.tokens > 2144 || b.totalTokens > b.totalBurst() {
		t.Fatal("old high-rate credit survived collapse", b)
	}
	b.refresh(now, 0)
	b.refresh(now.Add(10*time.Second), 2000000)
	if b.tokens != 0 || b.totalTokens != 0 || b.take(1) != 0 || b.takeFeedback(1) != 0 {
		t.Fatal("outage earned credit", b)
	}
}

func TestAuxBudgetDirectionalEstimateUsesPhysicalLimits(t *testing.T) {
	h := []md.ResolverHealth{{Healthy: true, RTTMS: 40, RXRTTMS: 80, TXCapacity: 100, RXCapacity: 100}, {Healthy: true, RTTMS: 40, RXRTTMS: 80, TXCapacity: 100, RXCapacity: 100}, {Healthy: false, RTTMS: 1, TXCapacity: 1000, RXCapacity: 1000}}
	s := healthyPaths(h, 3, 100, 24, 101, 768)
	if s.CapacityBPS != 1010000 || s.RXCapacityBPS != 921600 || s.Healthy != 2 || s.State != "ready" {
		t.Fatal("directional credit estimate", s)
	}
	h[0].ReadCooldownMS, h[1].ReadCooldownMS = 100, 100
	s = healthyPaths(h, 3, 100, 24, 101, 768)
	if s.RXCapacityBPS != 0 || s.CapacityBPS != 1010000 {
		t.Fatal("read cooldown changed TX or retained RX", s)
	}
}

func TestAuxBudgetPeerReportGenerationAndExpiry(t *testing.T) {
	p := NewPacketLanes(context.Background(), true)
	defer p.Close()
	p.requirePeerCapacity = true
	p.SetStatus(AuxiliaryStatus{State: "ready", Total: 4})
	id := SessionID{1}
	p.beginPeerSession(id)
	now := time.Now()
	q, ok := decodeDNSCapacity(encodeDNSCapacity(AuxiliaryStatus{Healthy: 4, Total: 4, RTTMillis: 70, RXCapacityBPS: 2000000}))
	if !ok || q.CapacityBPS != 2000000 {
		t.Fatal("codec", q)
	}
	p.acceptPeerCapacity(SessionID{2}, 1, q, now)
	if p.Status().DataLimitBPS != 0 {
		t.Fatal("wrong generation unlocked data")
	}
	p.acceptPeerCapacity(id, 10, q, now)
	if p.Status().DataLimitBPS != 1484000 {
		t.Fatal("fresh report not used", p.Status())
	}
	q.CapacityBPS = 250000
	p.acceptPeerCapacity(id, 11, q, now)
	p.acceptPeerCapacity(id, 10, AuxiliaryStatus{State: "ready", Total: 4, CapacityBPS: 2000000}, now)
	if p.Status().DataLimitBPS != 171500 {
		t.Fatal("stale report restored old capacity", p.Status())
	}
	p.mu.Lock()
	p.refreshBudgetLocked(now.Add(peerDNSCapacityTTL + time.Millisecond))
	expired := p.budget.dataRate == 0 && p.budget.tokens == 0
	p.mu.Unlock()
	if !expired {
		t.Fatal("expired report retained budget")
	}
	p.beginPeerSession(SessionID{3})
	p.acceptPeerCapacity(id, 12, q, time.Now())
	if p.Status().DataLimitBPS != 0 {
		t.Fatal("old session report accepted")
	}
	for _, raw := range [][]byte{nil, {0, 0, 0, 0, 0, 0, 1, 0}, {255, 255, 255, 255, 0, 1, 1, 1}, {0, 0, 0, 0, 0, 1, 5, 4}} {
		if _, ok := decodeDNSCapacity(raw); ok {
			t.Fatalf("malformed report %x", raw)
		}
	}
}

func TestAuxBudgetPhysicalDataLanesShareCap(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := NewPacketLanes(ctx, false)
	defer p.Close()
	const capacity = 250000
	start := time.Now()
	p.SetStatus(AuxiliaryStatus{State: "ready", CapacityBPS: capacity})
	payload := bytes.Repeat([]byte{7}, 8192)
	done := make(chan error, 4)
	for range 2 {
		a, b := net.Pipe()
		go func() { defer a.Close(); done <- p.writeData(ctx, a, payload) }()
		go func() {
			defer b.Close()
			got := make([]byte, len(payload))
			_, e := io.ReadFull(b, got)
			if e == nil && !bytes.Equal(got, payload) {
				e = ErrProtocol
			}
			done <- e
		}()
	}
	for range 4 {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	elapsed := time.Since(start)
	s := p.Status()
	if s.DataScheduledBytes != 2*uint64(len(payload)) || float64(s.DataScheduledBytes*8) > float64(capacity*3/4-auxFeedbackMarginBPS)*elapsed.Seconds()+1 {
		t.Fatal("physical writers exceeded shared cap", elapsed, s)
	}
	t.Logf("two concurrent physical writers: %d bytes in %s, scheduled rate %.0f bps", s.DataScheduledBytes, elapsed, float64(s.DataScheduledBytes*8)/elapsed.Seconds())
}

func TestAuxBudgetFeedbackBypassesExhaustedDataBudget(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p := NewPacketLanes(ctx, true)
	defer p.Close()
	a, b := net.Pipe()
	defer b.Close()
	if e := p.Bind(0, a); e != nil {
		t.Fatal(e)
	}
	x, y := net.Pipe()
	defer y.Close()
	if e := p.Bind(feedbackLanes, x); e != nil {
		t.Fatal(e)
	}
	p.SetStatus(AuxiliaryStatus{State: "ready", CapacityBPS: 250000})
	wire := append(header(sealed, SessionID{1}, 1), make([]byte, 17)...)
	p.mu.Lock()
	p.budget.offerFeedback(time.Now(), 250000, 10000)
	p.mu.Unlock()
	if e := p.TrySend(ctx, wire, AuxiliaryInteractive); !errors.Is(e, ErrCapacity) {
		t.Fatal("exhausted data admitted", e)
	}
	if e := p.TrySend(ctx, wire, AuxiliaryFeedback); e != nil {
		t.Fatal("feedback throttled by data budget", e)
	}
	got := make([]byte, len(wire)+1)
	_ = b.SetReadDeadline(time.Now().Add(time.Second))
	if _, e := io.ReadFull(b, got); e != nil {
		t.Fatal("protected feedback did not publish", e)
	}
	p.SetStatus(AuxiliaryStatus{State: "failed"})
	if e := p.TrySend(ctx, wire, AuxiliaryFeedback); !errors.Is(e, ErrCapacity) {
		t.Fatal("failed transport accepted feedback", e)
	}
	if p.Status().FeedbackOfferedBytes != 2*uint64(recordCharge(wire)) {
		t.Fatal("fallback demand not recorded", p.Status())
	}
}

func TestAuxBudgetQueuedDataRespectsCollapse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p := NewPacketLanes(ctx, false)
	defer p.Close()
	a, b := net.Pipe()
	defer b.Close()
	if e := p.Bind(feedbackLanes, a); e != nil {
		t.Fatal(e)
	}
	p.SetStatus(AuxiliaryStatus{State: "ready", CapacityBPS: 2000000})
	// Freeze the budget before a writer receives work; publication must
	// consult the current capacity, not its old admission decision.
	p.mu.Lock()
	wire := append(header(sealed, SessionID{1}, 1), make([]byte, 100)...)
	p.queues[AuxiliaryInteractive] <- wire
	p.dataPending += recordCharge(wire)
	p.status.CapacityBPS = 0
	p.refreshBudgetLocked(time.Now())
	p.mu.Unlock()
	time.Sleep(40 * time.Millisecond)
	if p.Status().DataScheduledBytes != 0 {
		t.Fatal("queued data bypassed collapse")
	}
	p.SetStatus(AuxiliaryStatus{State: "ready", CapacityBPS: 250000})
	got := make([]byte, len(wire)+2)
	_ = b.SetReadDeadline(time.Now().Add(time.Second))
	if _, e := io.ReadFull(b, got); e != nil {
		t.Fatal("queued data did not resume", e)
	}
	if !bytes.Equal(got[2:], wire) {
		t.Fatal("partial record corrupted after capacity recovery")
	}
	p.Disconnect()
	waitCondition(t, ctx, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.dataPending == 0 })
}

func TestAuxBudgetCancellationWhilePaused(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := NewPacketLanes(context.Background(), false)
	defer p.Close()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	p.SetStatus(AuxiliaryStatus{State: "ready", CapacityBPS: 0})
	done := make(chan error, 1)
	go func() { done <- p.writeData(ctx, a, []byte{1, 2, 3}) }()
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("paused writer ignored cancellation")
	}
}

// Exercise the exact shared byte ledger over deterministic time, including
// feedback overload. The margin is a reservation, not additional traffic.
func TestAuxBudgetCombinedCeiling(t *testing.T) {
	start := time.Unix(1000, 0)
	for _, capacity := range []int64{250000, 500000, 1000000, 3000000, 5000000} {
		var b auxiliaryBudget
		b.refresh(start, capacity)
		var sent, feedback, data int64
		for i := 1; i <= 1000; i++ {
			now := start.Add(time.Duration(i) * 10 * time.Millisecond)
			// Offered feedback demand is deliberately variable, including
			// periodic overload. The scheduler accounts for the bytes it takes.
			if i%25 == 0 {
				b.offerFeedback(now, capacity, 1250)
			} else {
				b.refresh(now, capacity)
			}
			want := 50
			if i%100 < 25 {
				want = 8192
			}
			f := int64(b.takeFeedback(want))
			d := int64(b.take(16384))
			feedback += f
			data += d
			sent += f + d
			if sent*8 > capacity*3/4*int64(i)/100 || b.totalTokens < 0 || b.tokens < 0 {
				t.Fatal("combined ceiling violated", capacity, i, sent, b)
			}
		}
		if feedback == 0 || data == 0 {
			t.Fatal("one class never progressed", capacity, feedback, data)
		}
		t.Logf("capacity=%d aggregate ceiling=%d scheduled total=%d feedback=%d data=%d bytes/10s", capacity, capacity*3/4, sent, feedback, data)
	}
}

func TestAuxBudgetCombinedPhysicalWriters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := NewPacketLanes(ctx, false)
	defer p.Close()
	const capacity = 250000
	start := time.Now()
	p.SetStatus(AuxiliaryStatus{State: "ready", CapacityBPS: capacity})
	done := make(chan error, 6)
	payload := bytes.Repeat([]byte{7}, 8192)
	for i := range 3 {
		a, b := net.Pipe()
		go func(feedback bool) {
			defer a.Close()
			done <- p.writeBudgeted(ctx, a, payload, feedback)
		}(i == 0)
		go func() {
			defer b.Close()
			got := make([]byte, len(payload))
			_, err := io.ReadFull(b, got)
			if err == nil && !bytes.Equal(got, payload) {
				err = ErrProtocol
			}
			done <- err
		}()
	}
	for range 6 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)
	s := p.Status()
	combined := s.DataScheduledBytes + s.FeedbackScheduledBytes
	if combined != uint64(3*len(payload)) || s.FeedbackScheduledBytes != uint64(len(payload)) || s.TotalLimitBPS != capacity*3/4 || float64(combined*8) > float64(capacity*3/4)*elapsed.Seconds()+1 {
		t.Fatal("combined physical writer ceiling", elapsed, s)
	}
	t.Logf("3 physical writers: combined=%d bytes in %s, scheduled aggregate %.0f bps (ceiling %d)", combined, elapsed, float64(combined*8)/elapsed.Seconds(), s.TotalLimitBPS)
}

func TestAuxBudgetBootstrapAndExplicitZero(t *testing.T) {
	p := NewPacketLanes(context.Background(), true)
	defer p.Close()
	p.requirePeerCapacity = true
	p.SetStatus(AuxiliaryStatus{State: "ready", Total: 4})
	id := SessionID{1}
	p.beginPeerSession(id)
	s := p.Status()
	if s.CapacityBPS != 0 || s.DataLimitBPS != 0 || s.TotalLimitBPS != auxBootstrapCeilingBPS {
		t.Fatal("bootstrap is not control-only", s)
	}
	now := time.Now()
	p.acceptPeerCapacity(id, 1, AuxiliaryStatus{State: "degraded", Total: 4, CapacityBPS: 0}, now)
	if s := p.Status(); s.TotalLimitBPS != 0 || s.DataLimitBPS != 0 {
		t.Fatal("explicit zero bypassed", s)
	}
	p.acceptPeerCapacity(id, 2, AuxiliaryStatus{State: "ready", Total: 4, CapacityBPS: 20000}, now)
	p.mu.Lock()
	p.refreshBudgetLocked(now.Add(peerDNSCapacityTTL + time.Millisecond))
	if p.budget.totalRate != 15000 || p.budget.dataRate != 0 || p.budget.totalTokens > p.budget.totalBurst() {
		p.mu.Unlock()
		t.Fatal("stale bootstrap exceeded last estimate")
	}
	p.mu.Unlock()
}
