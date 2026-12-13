package relay

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"itom.local/core/datagram"
	"itom.local/mailstream"
)

func Serve(ctx context.Context, c Config, socket net.PacketConn) error {
	return ServeMeasured(ctx, c, socket, nil)
}

// Only fixtures supply a dialer. The installed exit uses PublicDial.
func ServeWithDial(ctx context.Context, c Config, socket net.PacketConn, dial targetDial) error {
	return serve(ctx, c, socket, dial, nil)
}

func serve(parent context.Context, c Config, socket net.PacketConn, dial targetDial, m *Metrics) error {
	defer socket.Close()
	tlsConfig, err := policy(c, true)
	if err != nil {
		return err
	}
	limit := c.MaxConnections
	if limit == 0 {
		limit = 2048
	}
	if limit < 1 || limit > 65536 {
		return mailstream.ErrExitPolicy
	}
	ln, err := quic.Listen(socket, tlsConfig, transportConfig(int64(limit)))
	if err != nil {
		return err
	}
	slots := make(chan struct{}, limit)
	clients := make(chan struct{}, min(limit, 64))
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(parent)
	defer func() { cancel(); wg.Wait(); ln.Close() }()
	for {
		conn, err := ln.Accept(parent)
		if err != nil {
			if parent.Err() != nil {
				return nil
			}
			return err
		}
		if !conn.ConnectionState().SupportsDatagrams.Remote {
			conn.CloseWithError(1, "datagrams required")
			continue
		}
		select {
		case clients <- struct{}{}:
		default:
			conn.CloseWithError(2, "busy")
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-clients }()
			defer conn.CloseWithError(0, "")
			p := newPeer(conn, &packetCounts{})
			for {
				st, err := conn.AcceptStream(ctx)
				if err != nil {
					return
				}
				link := &streamConn{Stream: st, peer: p}
				select {
				case slots <- struct{}{}:
				default:
					st.CancelRead(busyStream)
					st.CancelWrite(busyStream)
					continue
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { <-slots }()
					serveStream(conn.Context(), link, dial, m)
				}()
			}
		}()
	}
}

func serveStream(ctx context.Context, c *streamConn, dial targetDial, m *Metrics) {
	c.SetDeadline(time.Now().Add(10 * time.Second))
	var h [2]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		c.abort()
		return
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n == 0 || n > 1024 {
		c.abort()
		return
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c, b); err != nil {
		c.abort()
		return
	}
	target := string(b)
	if validTarget(target) != nil {
		c.abort()
		return
	}
	setup, cancel := context.WithTimeout(ctx, 5*time.Second)
	var out net.Conn
	var err error
	if target == RTTTarget {
		out = OpenRTTEcho(ctx, RTTExit)
	} else {
		out, err = datagram.Open(setup, target, dial)
	}
	setupErr := setup.Err()
	cancel()
	if err == nil && (out == nil || setupErr != nil) {
		err = mailstream.ErrExitConnect
	}
	if err != nil {
		if out != nil {
			out.Close()
		}
		c.Write([]byte{0x80 | byte(mailstream.ClassifyOpenFailure(err, false, setupErr))})
		c.Close()
		return
	}
	defer out.Close()
	if tcp, ok := out.(*net.TCPConn); ok {
		tcp.SetReadBuffer(128 << 10)
	}
	if m != nil {
		m.active.Add(1)
		defer m.active.Add(-1)
	}
	stop := context.AfterFunc(ctx, func() { out.Close() })
	defer stop()
	var link net.Conn = c
	// Register before the ACK. A client may send its first packet immediately.
	if datagram.IsTarget(target) {
		link = c.packetPipe()
	}
	if _, err = c.Write([]byte{0}); err != nil {
		link.Close()
		return
	}
	c.SetDeadline(time.Time{})
	defer link.Close()
	var upload io.Writer = out
	var download io.Reader = out
	if m != nil {
		upload = measuredWriter{out, &m.upload}
		download = measuredReader{out, &m.download}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, err := io.Copy(upload, link)
		if err != nil || target == RTTTarget {
			out.Close()
		} else if half, ok := out.(interface{ CloseWrite() error }); ok {
			half.CloseWrite()
		}
	}()
	// A client that abandons its receive direction can otherwise strand
	// the exit in a Read on a silent destination. Disarm before our own
	// FIN, which also cancels the QUIC send context.
	stopRead := context.AfterFunc(c.Context(), func() { out.Close() })
	_, err = io.Copy(link, download)
	stopRead()
	if err != nil {
		c.abort()
		link.Close()
		out.Close()
	} else if half, ok := link.(interface{ CloseWrite() error }); ok {
		half.CloseWrite()
	} else {
		link.Close()
	}
	link.SetReadDeadline(time.Now().Add(30 * time.Second))
	out.SetWriteDeadline(time.Now().Add(30 * time.Second))
	<-done
}
