package relay

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/quic-go/quic-go"
	"itom.local/core/datagram"
	"itom.local/mailstream"
)

// One destination per client-initiated bidirectional stream. No application
// bytes are released until the authenticated exit accepts the target.
func (d *Dialer) Connect(ctx context.Context, target string) (net.Conn, error) {
	if err := validTarget(target); err != nil {
		return nil, err
	}
	setup, cancel := context.WithTimeout(ctx, time.Duration(d.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	p, err := d.acquire(setup)
	if err != nil {
		return nil, err
	}
	stream, err := p.conn.OpenStreamSync(setup)
	if err != nil {
		if p.conn.Context().Err() == nil {
			return nil, fmt.Errorf("%w: %w", ErrTarget, err)
		}
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelayDial, err)
	}
	c := &streamConn{Stream: stream, peer: p}
	stop := context.AfterFunc(setup, c.abort)
	defer stop()
	deadline, _ := setup.Deadline()
	c.SetDeadline(deadline)
	frame := make([]byte, 2+len(target))
	binary.BigEndian.PutUint16(frame, uint16(len(target)))
	copy(frame[2:], target)
	var ack [1]byte
	if _, err = c.Write(frame); err == nil {
		_, err = io.ReadFull(c, ack[:])
	}
	if !stop() || setup.Err() != nil || err != nil {
		c.abort()
		var reset *quic.StreamError
		if errors.As(err, &reset) && reset.Remote && reset.ErrorCode == busyStream {
			return nil, fmt.Errorf("%w: %w", ErrTarget, mailstream.ErrExitConnect)
		}
		if setup.Err() != nil {
			err = setup.Err()
		}
		return nil, fmt.Errorf("%w: %w", mailstream.ErrExitRelaySetup, err)
	}
	if ack[0] != 0 {
		c.Close()
		reason := mailstream.ErrExitConnect
		switch mailstream.OpenFailureReason(ack[0] ^ 0x80) {
		case mailstream.OpenFailurePolicy:
			reason = mailstream.ErrExitPolicy
		case mailstream.OpenFailureDNS:
			reason = mailstream.ErrExitDNS
		case mailstream.OpenFailureTimeout:
			reason = context.DeadlineExceeded
		case mailstream.OpenFailureCanceled:
			reason = context.Canceled
		}
		return nil, fmt.Errorf("%w: %w", ErrTarget, reason)
	}
	c.SetDeadline(time.Time{})
	d.streams.Add(1)
	if datagram.IsTarget(target) {
		return c.packetPipe(), nil
	}
	return c, nil
}
