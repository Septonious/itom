//go:build linux

package pathdiag

import (
	"golang.org/x/sys/unix"
	"net"
	"syscall"
)

// ReadTCP returns nil for non-TCP wrappers, unavailable kernel information or
// a closed socket. Zero RTT is not fabricated for unavailable measurements.
func ReadTCP(c net.Conn) *TCP {
	sc, ok := c.(syscall.Conn)
	if !ok {
		return nil
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return nil
	}
	var out *TCP
	if err = raw.Control(func(fd uintptr) {
		info, e := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
		if e != nil {
			return
		}
		out = &TCP{RTTUS: info.Rtt, RTOUS: info.Rto, LocalAckTimeoutUS: info.Ato, NotSentBytes: info.Notsent_bytes, RTTVarUS: info.Rttvar, MinRTTUS: info.Min_rtt, Unacked: info.Unacked, TotalRetrans: info.Total_retrans, SegmentsIn: info.Segs_in, SegmentsOut: info.Segs_out}
		if v, e := unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NODELAY); e == nil {
			b := v != 0
			out.NoDelay = &b
		}
	}); err != nil {
		return nil
	}
	return out
}
