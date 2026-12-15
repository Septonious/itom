package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type controlReadiness struct {
	Count  int   `json:"count"`
	WaitMS int64 `json:"wait_ms"`
}

// Only the local paired fixture starts the client after all standing server
// readers have fetched. Admission itself still uses the production grant.
func (r *controlReadiness) wait(ctx context.Context, endpoint string, done <-chan error, want int) error {
	start := time.Now()
	defer func() { r.WaitMS = time.Since(start).Milliseconds() }()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	client := &http.Client{Timeout: time.Second}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return errors.New("server stopped before reader readiness")
		case <-tick.C:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		var metrics struct {
			Commands map[string]int `json:"commands"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&metrics)
		resp.Body.Close()
		n, ok := metrics.Commands["READY_CONTROL_ALIASES"]
		if resp.StatusCode != http.StatusOK || err != nil || !ok || n < 0 || n > want {
			return errors.New("invalid reader readiness metrics")
		}
		r.Count = n
		if n == want {
			return nil
		}
	}
}
