package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestCellularContinuesOnlyOnItsOwnLoadedDeadline(t *testing.T) {
	live := context.Background()
	cancelled, cancel := context.WithCancel(live)
	cancel()
	timeout := fmt.Errorf("read: %w", os.ErrDeadlineExceeded)
	for _, tc := range []struct {
		name    string
		enabled bool
		ctx     context.Context
		err     error
		elapsed time.Duration
		want    bool
	}{
		{"reported", true, live, timeout, 3 * time.Second, true},
		{"regular fixture", false, live, timeout, 3 * time.Second, false},
		{"earlier than request deadline", true, live, timeout, time.Second, false},
		{"session ended", true, cancelled, timeout, 3 * time.Second, false},
		{"corrupt echo", true, live, errors.New("chat corruption"), 4 * time.Second, false},
		{"lost session", true, live, errors.New("closed"), 4 * time.Second, false},
	} {
		if got := cellularDeadline(tc.enabled, tc.ctx, tc.err, tc.elapsed); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}
