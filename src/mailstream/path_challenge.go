package mailstream

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"time"
)

// A nil result hands the pending FIFO to the reader for a graceful drain.
// Once admitted, a request belongs to exactly one generation. No retries.
func writePathChallenges(ctx context.Context, conn net.Conn, request pathEchoRequest, next <-chan pathEchoRequest, pending chan<- pathEchoRequest, rotate <-chan time.Time) error {
	var challenge [16]byte
	for {
		if time.Since(request.received) < pathProbeTimeout {
			binary.BigEndian.PutUint64(challenge[:8], request.token)
			binary.BigEndian.PutUint64(challenge[8:], uint64(request.mode))
			select {
			case pending <- request:
			case <-ctx.Done():
				return ctx.Err()
			}
			if err := conn.SetWriteDeadline(request.received.Add(pathProbeTimeout)); err != nil {
				return err
			}
			request.observe("challenge",request.account,"")
			n, err := conn.Write(challenge[:])
			if err != nil {
				return err
			}
			if n != len(challenge) {
				return io.ErrShortWrite
			}
		}
		// Prefer rotation to starting another write if the queue stays full.
		select {
		case <-rotate:
			return nil
		default:
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-rotate:
			return nil
		case request = <-next:
		}
	}
}
