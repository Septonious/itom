//go:build !linux

package measure

import (
	"errors"
	"net"
)

func readTCP(net.Conn) (*kernelTCP, error) { return nil, errors.New("TCP_INFO unavailable") }
