package main

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestOpeningFailuresRetainOnlyVerifiedRTT(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Uint32
		release, times, err := openWaves(t.Context(), func(context.Context) (net.Conn, error) {
			if calls.Add(1)%2 == 0 {
				return nil, errors.New("fixture failure")
			}
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				buf := make([]byte, 64)
				if n, e := b.Read(buf); e == nil {
					time.Sleep(time.Millisecond)
					b.Write(buf[:n])
				}
			}()
			return a, nil
		})
		if err == nil || release != nil || len(times) != 32 {
			t.Fatal(err, len(times))
		}
		var verified int
		for _, v := range times {
			if v > 0 {
				verified++
			}
		}
		if verified != 16 {
			t.Fatal(verified)
		}
	})
}
