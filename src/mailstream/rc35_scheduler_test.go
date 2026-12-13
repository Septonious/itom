package mailstream

import (
	"testing"
	"time"
)

func TestRC35LoadedInteractiveOrderUsesPublicationAndQueueDebt(t *testing.T) {
	l := &IMAPLink{}
	l.lastInboundBulk.Store(time.Now().UnixNano())
	var allowed [20]bool
	for i, ms := range []int{20, 55, 35, 90} {
		a := &mailAccountState{ready: true, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}, interactive: make(chan mailWork, 8), feedbackQueue: make(chan mailWork, 8)}
		a.observeControlPublication(time.Duration(ms) * time.Millisecond)
		l.accounts = append(l.accounts, a)
		allowed[i] = true
	}
	if o := l.rc35InteractiveOrder(1, 1, allowed, nil, &[20]int{}); len(o) != 4 || o[0] != 0 {
		t.Fatal("fastest ready writer not selected", o)
	}
	l.accounts[0].interactive <- mailWork{}
	l.accounts[0].interactive <- mailWork{}
	if o := l.rc35InteractiveOrder(1, 1, allowed, nil, &[20]int{}); len(o) != 4 || o[0] != 2 {
		t.Fatal("queued writer preferred", o)
	}
	if o := l.rc35InteractiveOrder(0, 0, allowed, nil, &[20]int{}); o != nil {
		t.Fatal("lost exploration", o)
	}
	allowed[2] = false
	if o := l.rc35InteractiveOrder(1, 1, allowed, nil, &[20]int{}); len(o) != 4 || o[0] == 2 {
		t.Fatal("ungranted path selected", o)
	}
}
