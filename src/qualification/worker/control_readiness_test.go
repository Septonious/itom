package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPairedReaderReadiness(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"commands":{"READY_CONTROL_ALIASES":%d}}`, 13+requests.Add(1))
	}))
	defer server.Close()
	ctx, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	var state controlReadiness
	done := make(chan error)
	if err := state.wait(ctx, server.URL, done, 15); err != nil || state.Count != 15 || requests.Load() != 2 {
		t.Fatalf("readiness %v, %v", state, err)
	}
	if err := state.wait(ctx, server.URL, done, 15); err == nil {
		t.Fatal("unexpected reader count accepted")
	}
	close(done)
	if err := state.wait(ctx, server.URL, done, 15); err == nil {
		t.Fatal("terminated server accepted")
	}
	stop()
	if err := state.wait(ctx, server.URL, nil, 15); err == nil {
		t.Fatal("cancelled context accepted")
	}
}
