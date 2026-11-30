//go:build linux

package measure

import (
	"golang.org/x/sys/unix"
	"net"
)

func readTCP(conn net.Conn) (*kernelTCP, error) {
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return nil, net.ErrClosed
	}
	raw, e := tcp.SyscallConn()
	if e != nil {
		return nil, e
	}
	var info *unix.TCPInfo
	var sockErr error
	e = raw.Control(func(fd uintptr) { info, sockErr = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO) })
	if e != nil {
		return nil, e
	}
	if sockErr != nil {
		return nil, sockErr
	}
	return &kernelTCP{RTTus: info.Rtt, VariationUS: info.Rttvar, RTOus: info.Rto, CongestionWindowSegments: info.Snd_cwnd, Unacked: info.Unacked, MSS: info.Snd_mss, PathMTU: info.Pmtu, Retransmissions: info.Total_retrans}, nil
}
