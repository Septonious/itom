// Package mobileprobe exposes the standalone IMAP engine to Android.
package mobileprobe

import (
	"context"
	"encoding/json"
	"sync"

	"itom.local/rawinfra/measure"
)

type job struct {
	done   chan struct{}
	result string
}

var state struct {
	sync.Mutex
	current *job
	cancel  context.CancelFunc
	status  string
}

func Version() string { return measure.Version }
func Status() string  { state.Lock(); defer state.Unlock(); return state.status }
func Cancel() {
	state.Lock()
	defer state.Unlock()
	if state.cancel != nil {
		state.cancel()
	}
}
func start(config string) *job {
	state.Lock()
	if state.cancel != nil {
		state.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{done: make(chan struct{})}
	state.current = j
	state.cancel = cancel
	state.status = "Starting"
	state.Unlock()
	go func() {
		defer cancel()
		c, e := measure.Parse(config)
		var r measure.Report
		if e != nil {
			r = measure.Report{Version: measure.Version, Result: "invalid configuration", Warnings: []string{e.Error()}}
		} else {
			r = measure.Run(ctx, c, func(s string) { state.Lock(); state.status = s; state.Unlock() })
		}
		j.result = measure.JSON(r)
		state.Lock()
		state.status = r.Result
		state.cancel = nil
		close(j.done)
		state.Unlock()
	}()
	return j
}
func Start(config string) bool { return start(config) != nil }
func WaitReport() string {
	state.Lock()
	j := state.current
	state.Unlock()
	if j == nil {
		return "{}"
	}
	<-j.done
	return j.result
}
func Run(config string) string {
	j := start(config)
	if j == nil {
		return "{\"Result\":\"already running\"}"
	}
	<-j.done
	return j.result
}
func FormatReport(encoded string) string {
	var r measure.Report
	if json.Unmarshal([]byte(encoded), &r) != nil {
		return "Invalid measurement report"
	}
	return measure.Text(r)
}
