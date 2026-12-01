package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestReceivePriorityBoundedFairness(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, d, o := make(chan []byte, 32), make(chan []byte, 32), make(chan []byte)
	for i := range 20 {
		c <- []byte{1, byte(i)}
		d <- []byte{2, byte(i)}
	}
	done := make(chan struct{})
	go func() { defer close(done); mergeIncoming(ctx, c, d, o) }()
	seen := [3]int{}
	for i := range 40 {
		select {
		case b := <-o:
			if b[1] != byte(seen[b[0]]) {
				t.Fatalf("order changed: %v", b)
			}
			seen[b[0]]++
			if i < maxControlReceiveBurst && b[0] != 1 {
				t.Fatal("control did not overtake ready DATA")
			}
			if i == maxControlReceiveBurst && b[0] != 2 {
				t.Fatal("DATA starved")
			}
		case <-time.After(time.Second):
			t.Fatal("merge stalled")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("merge did not stop")
	}
}
func TestReceivePriorityCancelsBlockedHandoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c, d, o := make(chan []byte, 1), make(chan []byte, 1), make(chan []byte)
	c <- []byte{1}
	d <- []byte{2}
	done := make(chan struct{})
	go func() { defer close(done); mergeIncoming(ctx, c, d, o) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancel blocked")
	}
}
