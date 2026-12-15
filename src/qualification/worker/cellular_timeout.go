package main

import (
	"context"
	"errors"
	"net"
	"time"
)

// Only the opt-in cellular diagnostic may keep observing a scheduled transfer
// after its application echo failed. Record one loss; never reuse that stream.
type cellularEchoTimeout struct {
	Phase          string `json:"phase"`
	StartedAfterMS int64  `json:"started_after_ms"`
	ElapsedMS      int64  `json:"elapsed_ms"`
}

func cellularDeadline(enabled bool, ctx context.Context, err error, elapsed time.Duration) bool {
	var timeout net.Error
	return enabled && ctx.Err() == nil && elapsed >= 3*time.Second-time.Millisecond &&
		errors.As(err, &timeout) && timeout.Timeout()
}
