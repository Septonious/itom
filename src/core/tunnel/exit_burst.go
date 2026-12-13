package tunnel

import (
	"errors"
	"io"
	"net"
	"os"
	"time"

	"itom.local/core/relay"
	"itom.local/mailstream"
)

// The bridge owns both ends after setup. Only its QUIC-to-mail copy owns
// the read deadline. Never impose a deadline on an ordinary Conn.Read.
func (c *countedExit) WriteTo(dst io.Writer) (int64, error) {
	if _, ok := dst.(*mailstream.Stream); ok && relay.IsTCPStream(c.Conn) {
		return io.Copy(dst, &exitBurstReader{src: c, stats: c.counters})
	}
	// Hide WriteTo to avoid recursion and retain the useful byte counters.
	return io.Copy(dst, struct{ io.Reader }{c})
}

type exitBurstReader struct {
	src   net.Conn
	stats *trafficCounters
	last  time.Time
	bytes int
}

// Small QUIC reads can otherwise each turn into a separately sealed and
// tracked DATA record. A quiet stream's first read and isolated interactive
// writes stay immediate. After a 4 KiB burst, give short reads one shared
// millisecond to fill the existing io.Copy buffer. No read-ahead goroutine.
func (r *exitBurstReader) Read(p []byte) (int, error) {
	n, err := r.src.Read(p)
	if err != nil || n == 0 {
		return n, err
	}
	now := time.Now()
	quiet := r.last.IsZero() || now.Sub(r.last) > 32*time.Millisecond
	r.last = now
	if quiet {
		r.bytes = 0
	}
	r.bytes = min(4097, r.bytes+n)
	if quiet || r.bytes <= 4096 || n >= 16<<10 || n == len(p) {
		return n, nil
	}

	end := now.Add(time.Millisecond)
	if err = r.src.SetReadDeadline(end); err != nil {
		return n, err
	}
	var extra uint64
	for n < len(p) && time.Now().Before(end) {
		var m int
		m, err = r.src.Read(p[n:])
		n += m
		if m > 0 {
			extra++
		}
		if err != nil || m == 0 {
			break
		}
	}
	if r.stats != nil {
		r.stats.exitGatherAttempts.Add(1)
		r.stats.exitExtraReads.Add(extra)
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = nil
	}
	if clearErr := r.src.SetReadDeadline(time.Time{}); err == nil {
		err = clearErr
	}
	return n, err
}
