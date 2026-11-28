package mailstream

import (
	"testing"
	"time"
)

func TestRC4ResponsiveLaneSharesNoSetupAccounts(t *testing.T) {
	var a [20]bool
	for _, i := range []int{1, 2, 4, 7, 8, 9, 13, 14} {
		a[i] = true
	}
	r, s := controlLaneAccounts(a, true), controlLaneAccounts(a, false)
	n, m := 0, 0
	for i := range a {
		if r[i] && s[i] || a[i] != (r[i] || s[i]) {
			t.Fatal("overlap or missing grant")
		}
		if r[i] {
			n++
		}
		if s[i] {
			m++
		}
	}
	if n != 3 || m != 5 {
		t.Fatal(n, m)
	}
	var small [20]bool
	small[3] = true
	small[5] = true
	if controlLaneAccounts(small, true) != small || controlLaneAccounts(small, false) != small {
		t.Fatal("degraded grant partitioned")
	}
}
func TestRC4ResponsiveLaneClassifiesEstablishedApplicationData(t *testing.T) {
	s := &Session{streams: map[uint32]*Stream{1: {createdAt: time.Now().Add(-time.Minute)}, 3: {createdAt: time.Now()}, 5: {createdAt: time.Now().Add(-3 * time.Second)}}}
	for _, v := range []struct {
		f                           frame
		priority, responsive, setup bool
	}{{frame{kind: frameData, stream: 1}, true, true, false}, {frame{kind: frameData, stream: 3}, true, false, true}, {frame{kind: frameData, stream: 5}, true, false, true}, {frame{kind: frameOpen, stream: 7}, true, false, true}, {frame{kind: frameData, stream: 1}, false, false, false}, {frame{kind: framePing}, true, true, false}} {
		r, p := s.interactiveLaneLocked(v.f, v.priority)
		if r != v.responsive || p != v.setup {
			t.Fatalf("%+v %v %v", v, r, p)
		}
	}
}

func TestRC4ResponsiveLaneRecoversUnavailablePartition(t *testing.T) {
	id := SessionID{1}
	l := &IMAPLink{}
	var allowed [20]bool
	for i := 0; i < 8; i++ {
		allowed[i] = true
		l.accounts = append(l.accounts, &mailAccountState{id: id, ready: true, interactive: make(chan mailWork, 1), controlWriter: &mailPipe{}})
	}
	if got := l.availableControlLane(allowed, true, id); got != controlLaneAccounts(allowed, true) {
		t.Fatal("healthy partition ignored")
	}
	for i := 0; i < 3; i++ {
		l.accounts[i].failed = true
	}
	if got := l.availableControlLane(allowed, true, id); got != allowed {
		t.Fatal("lost responsive lane did not recover")
	}
	for i := 0; i < 3; i++ {
		l.accounts[i].failed = false
		l.accounts[i].interactive <- mailWork{}
	}
	if got := l.availableControlLane(allowed, true, id); got != controlLaneAccounts(allowed, true) {
		t.Fatal("queue pressure bypassed reservation")
	}
	for i := 3; i < 8; i++ {
		l.accounts[i].writerRecovering = true
	}
	if got := l.availableControlLane(allowed, false, id); got != allowed {
		t.Fatal("lost ordinary lane did not recover")
	}
}
