// Package datagram adapts a single connected IPv4 UDP flow to an existing
// authenticated application stream. The destination is fixed at OPEN time.
package datagram

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"itom.local/mailstream"
)

const suffix = ".udp.itom.invalid"
const maxPayload = 65507
const idle = 45 * time.Second

// Bound server-side memory independently of the session's stream count.
var slots = make(chan struct{}, 256)

func Host(ip netip.Addr) (string, error) {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
		return "", mailstream.ErrExitPolicy
	}
	return ip.String() + suffix, nil
}

func hasMarker(host string) bool { return strings.HasSuffix(strings.ToLower(host), suffix) }

// IsTarget identifies an internal UDP request before handing it to a relay.
// Older TCP-only exits would try to resolve this reserved name.
func IsTarget(target string) bool {
	host, _, err := net.SplitHostPort(target)
	return err == nil && hasMarker(host)
}

// Open is called only at the final egress. Never resolve a marker in DNS.
// The setup context ends immediately after dial. Closing the returned pipe
// owns the association for the rest of the application stream's lifetime.
func Open(ctx context.Context, target string, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, mailstream.ErrProtocol
	}
	if !hasMarker(host) {
		return dial(ctx, "tcp", target)
	}
	ip, err := netip.ParseAddr(strings.TrimSuffix(host, suffix))
	if err != nil {
		return nil, mailstream.ErrProtocol
	}
	if _, err = Host(ip); err != nil {
		return nil, err
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, mailstream.ErrProtocol
	}
	select {
	case slots <- struct{}{}:
	default:
		return nil, mailstream.ErrExitConnect
	}
	conn, err := dial(ctx, "udp", net.JoinHostPort(ip.String(), port))
	if err != nil || conn == nil {
		<-slots
		if conn != nil {
			conn.Close()
		}
		if err == nil {
			err = mailstream.ErrExitConnect
		}
		return nil, err
	}
	client, worker := net.Pipe()
	go func() {
		defer func() { <-slots }()
		Bridge(context.Background(), conn, worker, true, nil)
	}()
	return association{client}, nil
}

// UDP has no half-close. A stream FIN releases the connected socket.
type association struct{ net.Conn }

func (a association) CloseWrite() error { return a.Close() }

// Bridge owns both endpoints. No per-packet goroutines or unbounded queues.
// A framed peer uses a two-byte length followed by exactly one payload.
func Bridge(ctx context.Context, local net.Conn, peer io.ReadWriteCloser, framed bool, record func(upload bool, n int)) {
	var once sync.Once
	closeBoth := func() { once.Do(func() { local.Close(); peer.Close() }) }
	timer := time.AfterFunc(idle, closeBoth)
	stop := context.AfterFunc(ctx, closeBoth)
	done := make(chan struct{})
	move := func(src io.Reader, dst io.Writer, upload bool) {
		defer closeBoth()
		buf := make([]byte, maxPayload+2)
		for {
			n, err := transfer(src, dst, buf, framed, upload)
			if err != nil {
				return
			}
			timer.Reset(idle)
			if record != nil {
				record(upload, n)
			}
		}
	}
	go func() { defer close(done); move(local, peer, true) }()
	move(peer, local, false)
	<-done
	timer.Stop()
	stop()
}

func transfer(src io.Reader, dst io.Writer, buf []byte, framed, upload bool) (int, error) {
	var n int
	var err error
	if framed && !upload {
		if _, err = io.ReadFull(src, buf[:2]); err != nil {
			return 0, err
		}
		n = int(binary.BigEndian.Uint16(buf))
		if n > maxPayload {
			return 0, mailstream.ErrProtocol
		}
		_, err = io.ReadFull(src, buf[2:2+n])
	} else {
		n, err = src.Read(buf[2:])
	}
	if err != nil {
		return 0, err
	}
	packet := buf[2 : 2+n]
	if framed && upload {
		binary.BigEndian.PutUint16(buf, uint16(n))
		packet = buf[:2+n]
	}
	sent, err := dst.Write(packet)
	if err == nil && sent != len(packet) {
		err = io.ErrShortWrite
	}
	return n, err
}

// Address extracts the numeric destination for a server routing decision.
// The marked target itself must remain intact until the final egress.
func Address(host string) (netip.Addr, bool) {
	if !hasMarker(host) {
		return netip.Addr{}, false
	}
	ip, err := netip.ParseAddr(host[:len(host)-len(suffix)])
	return ip, err == nil && ip.Is4()
}
