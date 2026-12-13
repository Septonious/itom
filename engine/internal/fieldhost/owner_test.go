package fieldhost

import (
	"context"
	"testing"
	"time"
)

func TestStopBeforeDispatchAndJoin(t *testing.T) {
	var o Owner
	old := o.Begin()
	o.Cancel(old)
	next := o.Begin()
	if next <= old || o.Begin() != 0 {
		t.Fatal("identity reused")
	}
	never := func(context.Context) string { t.Error("stale or duplicate work"); return "" }
	o.Run(old, never)
	entered, closed, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		o.Run(next, func(ctx context.Context) string {
			close(entered)
			<-ctx.Done()
			close(closed)
			<-release
			return ""
		})
	}()
	<-entered
	o.Run(next, never)
	o.Cancel(old)
	select {
	case <-closed:
		t.Fatal("stale cancel")
	default:
	}
	o.Cancel(next)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("did not stop")
	}
	if o.Begin() != 0 {
		t.Fatal("replaced a busy owner")
	}
	close(release)
	<-done
	fresh := o.Begin()
	if fresh <= next {
		t.Fatal("not reusable after join")
	}
	o.Run(fresh, func(ctx context.Context) string {
		o.Cancel(next)
		if ctx.Err() != nil {
			t.Fatal("old owner cancelled new one")
		}
		return ""
	})
}
