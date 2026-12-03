package mailstream

import (
	"context"
	"testing"
	"time"
)

func TestV160WindowQueueLatestCredit(t *testing.T) {
	q := newWindowQueue()
	q.offer(1, 100, 256)
	id, w, ok := q.take()
	if !ok || id != 1 || w.consumed != 100 {
		t.Fatal(id, w, ok)
	}
	q.offer(1, 200, 512)
	q.offer(1, 150, 256)
	q.complete(id, w)
	_, w, ok = q.take()
	if !ok || w.consumed != 200 || w.limit != 512 {
		t.Fatal(w, ok)
	}
	q.complete(1, w)
	if _, _, ok = q.take(); ok {
		t.Fatal("stale update retained")
	}
}
func TestV160StreamReadDoesNotWaitForWindowPublisher(t *testing.T) {
	sess := &Session{ctx: context.Background(), windows: newWindowQueue()}
	s := newStream(sess, 1)
	defer s.cancel()
	if e := s.accept(frame{kind: frameData, stream: 1, data: make([]byte, 64<<10)}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { _, e := s.Read(make([]byte, 64<<10)); done <- e }()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("read blocked by absent window worker")
	}
	id, w, ok := sess.windows.take()
	if !ok || id != 1 || w.consumed != 64<<10 || w.limit != streamWindow {
		t.Fatal(id, w, ok)
	}
}

func TestCompactCumulativeCreditWhileReceiptOutstanding(t *testing.T) {
	q := newWindowQueue()
	q.inFlight = make(map[uint32]bool)
	q.offer(1, 64<<10, streamWindow)
	id, first, ok := q.take()
	if !ok || id != 1 {
		t.Fatal("initial expansion delayed")
	}
	q.offer(1, 512<<10, streamWindow)
	q.complete(id, first)
	q.offer(1, 2<<20, streamWindow)
	q.offer(2, 64<<10, streamWindow)
	other, w, ok := q.take()
	if !ok || other != 2 {
		t.Fatal("competing stream blocked")
	}
	q.complete(other, w)
	if _, _, ok := q.take(); ok {
		t.Fatal("redundant update sealed before peer receipt")
	}
	q.release(1)
	id, latest, ok := q.take()
	if !ok || id != 1 || latest.consumed != 2<<20 {
		t.Fatalf("latest credit lost: %d %+v %v", id, latest, ok)
	}
	// A very fast peer can acknowledge before the publisher finishes enqueue.
	q.release(id)
	q.offer(id, 3<<20, streamWindow)
	q.complete(id, latest)
	_, next, ok := q.take()
	if !ok || next.consumed != 3<<20 {
		t.Fatal("lost offer racing with receipt")
	}
}
