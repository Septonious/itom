// Package fieldhost serializes foreground trial ownership across Android
// lifecycle changes. A delayed cancellation can affect only its own run.
package fieldhost

import (
	"context"
	"math"
	"sync"
)

type Owner struct {
	mu      sync.Mutex
	serial  int64
	ctx     context.Context
	stop    context.CancelFunc
	running bool
}

// Begin reserves an identity before dispatching work to a background thread.
func (o *Owner) Begin() int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stop != nil || o.serial == math.MaxInt64 {
		return 0
	}
	o.serial++
	o.ctx, o.stop = context.WithCancel(context.Background())
	return o.serial
}

func (o *Owner) Cancel(id int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if id != o.serial || o.stop == nil {
		return
	}
	o.stop()
	// A started callback still owns its sockets and state until it returns.
	if !o.running {
		o.stop = nil
		o.ctx = nil
	}
}

func (o *Owner) Run(id int64, fn func(context.Context) string) string {
	o.mu.Lock()
	if id != o.serial || o.stop == nil || o.running {
		o.mu.Unlock()
		return "Trial cancelled or already running."
	}
	o.running = true
	ctx := o.ctx
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		o.stop()
		o.stop = nil
		o.ctx = nil
		o.running = false
		o.mu.Unlock()
	}()
	return fn(ctx)
}
