package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// Model the RC4 rise to around 40 open streams, without counting background
// bytes as speedtest progress. Keep each TLS stream until the phase boundary.
// Entries measure only the verified echo after the TLS handshake.
func openWaves(ctx context.Context, dial func(context.Context) (net.Conn, error)) (func(), []float64, error) {
	const count = 32
	var conns [count]net.Conn
	var errs [count]error
	var elapsed [count]float64
	var wg sync.WaitGroup
	release := sync.OnceFunc(func() {
		for _, c := range conns {
			if c != nil {
				wg.Go(func() { c.SetDeadline(time.Now().Add(time.Second)); c.Close() })
			}
		}
		wg.Wait()
	})
	for i := range count {
		if i > 0 && i%8 == 0 {
			select {
			case <-ctx.Done():
				wg.Wait()
				release()
				return nil, nil, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		wg.Go(func() {
			call, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			conn, err := dial(call)
			if err != nil {
				errs[i] = err
				return
			}
			conns[i] = conn
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			var sent, got [64]byte
			sent[0] = byte(i + 1)
			start := time.Now()
			if _, err = conn.Write(sent[:]); err == nil {
				_, err = io.ReadFull(conn, got[:])
			}
			if err == nil && got != sent {
				err = errors.New("background echo mismatch")
			}
			elapsed[i] = float64(time.Since(start).Microseconds()) / 1000
			errs[i] = err
		})
	}
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		release()
		return nil, nil, err
	}
	return release, elapsed[:], nil
}
