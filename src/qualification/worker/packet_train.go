package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
)

// Only the generated local UDP echo socket is reachable from the test relay.
func packetEcho() (*net.UDPConn, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	go func() {
		var buf [128]byte
		for {
			n, from, err := c.ReadFromUDP(buf[:])
			if err != nil {
				return
			}
			if from.IP.IsLoopback() && (n == 64 || n == 48) {
				c.WriteToUDP(buf[:n], from)
			}
		}
	}()
	return c, nil
}

// Match the cadence of the RC4 ingress-to-exit counters. Payload size, flow
// count and symmetric replies are assumptions. Do not serialize on a reply
// or count UDP bytes in the TCP throughput result. Zero denotes no reply.
func startTrain(ctx context.Context, client *nativePerformanceClient, port uint16, download, mix bool) (func() ([]float64, error), error) {
	pps := 20
	if download {
		pps = 40
	}

	flows, size := 1, 64
	if mix {
		flows, size, pps = 6, 48, 15
		if !download {
			pps = 8
		}
	}
	run, cancel := context.WithCancel(ctx)
	var finish []func() ([]float64, error)
	for range flows {
		end, err := startFlow(run, client, port, pps, size)
		if err != nil {
			cancel()
			for _, pending := range finish {
				pending()
			}
			return nil, err
		}
		finish = append(finish, end)
	}
	return func() ([]float64, error) {
		defer cancel()
		var samples []float64
		var result error
		for _, end := range finish {
			v, err := end()
			samples = append(samples, v...)
			result = errors.Join(result, err)
		}
		return samples, result
	}, nil
}
func startFlow(ctx context.Context, client *nativePerformanceClient, port uint16, pps, length int) (func() ([]float64, error), error) {
	c, err := gonet.DialUDP(client.app, nil, &tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4([4]byte{203, 0, 113, 80}), Port: port}, ipv4.ProtocolNumber)
	if err != nil {
		return nil, err
	}
	n := pps * 15
	samples := make([]float64, n)
	start := time.Now()
	deadline := start.Add(18 * time.Second)
	c.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { c.Close() })
	done := make(chan error, 1)
	go func() {
		var buf [64]byte
		defer close(done)
		tick := time.NewTicker(time.Second / time.Duration(pps))
		defer tick.Stop()
		for i := range n {
			select {
			case <-ctx.Done():
				done <- ctx.Err()
				return
			case <-tick.C:
			}
			binary.BigEndian.PutUint32(buf[:], uint32(i))
			binary.BigEndian.PutUint64(buf[4:], uint64(time.Since(start)))
			if _, err := c.Write(buf[:length]); err != nil {
				done <- err
				return
			}
		}
	}()
	read := make(chan error, 1)
	go func() {
		var buf [128]byte
		defer close(read)
		seen := make([]bool, n)
		for received := 0; received < n; {
			size, err := c.Read(buf[:])
			if err != nil {
				if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
					read <- err
				}
				return
			}
			seq := int(binary.BigEndian.Uint32(buf[:]))
			delay := time.Since(start) - time.Duration(binary.BigEndian.Uint64(buf[4:]))
			if size != length || seq >= n || seq < 0 || delay <= 0 || seen[seq] {
				read <- errors.New("invalid or duplicate UDP echo")
				return
			}
			seen[seq] = true
			if delay <= 3*time.Second {
				samples[seq] = float64(delay.Microseconds()) / 1000
			}
			received++
		}
	}()
	return func() ([]float64, error) {
		defer stop()
		defer c.Close()
		return samples, errors.Join(<-done, <-read)
	}, nil
}
