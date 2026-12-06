//go:build !linux

package pathdiag

import "net"

func ReadTCP(net.Conn) *TCP { return nil }
