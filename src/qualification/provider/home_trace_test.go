package main

import (
	"slices"
	"testing"
	"time"
)

func TestHomeCommandClocks(t *testing.T) {
	for _, side := range []struct {
		server      bool
		median, p95 time.Duration
	}{{false, 6, 8}, {true, 2, 3}} {
		values := homeCommandRTTs(side.server)
		slices.Sort(values)
		n := len(values)
		if n != 16 || values[n/2] != side.median*time.Millisecond || values[(95*n+99)/100-1] != side.p95*time.Millisecond || values[0] <= 0 {
			t.Fatal(values)
		}
		t.Logf("server=%t propagation inputs min/median/p95/max %v/%v/%v/%v", side.server, values[0], values[n/2], values[(95*n+99)/100-1], values[n-1])
	}
}
