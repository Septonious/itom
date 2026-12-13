package relay

import (
	"encoding/binary"
	"errors"
	"io"
	"net"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/quicvarint"
)

// Keep a bounded, nonblocking delivery queue per association. DATAGRAM
// packets only refer to an already accepted stream on this connection.
// Stream IDs are never reused, so late packets cannot reach a new target.
func (p *peer) receiveDatagrams() {
	for {
		b, err := p.conn.ReceiveDatagram(p.conn.Context())
		if err != nil {
			return
		}
		id, n, err := quicvarint.Parse(b)
		if err != nil || len(b)-n > 65507 {
			continue
		}
		p.mu.Lock()
		q := p.flows[quic.StreamID(id)]
		p.mu.Unlock()
		select {
		case q <- b[n:]:
		default: // Unknown, closed or full. Never hold up unrelated UDP flows.
			p.packets.discarded.Add(1)
		}
	}
}

// The tunnel-facing interface uses two-byte lengths. Over UDP only the
// stream ID and payload travel in a QUIC DATAGRAM. Packets larger than the
// negotiated path MTU use this association's QUIC stream, never TCP.
func (s *streamConn) packetPipe() net.Conn {
	user, bridge := net.Pipe()
	id := s.StreamID()
	q := make(chan []byte, 16)
	p := s.peer
	p.mu.Lock()
	p.flows[id] = q
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer bridge.Close()
		defer s.Close()
		defer close(done)
		defer func() { p.mu.Lock(); delete(p.flows, id); p.mu.Unlock() }()
		prefix := quicvarint.Append(nil, uint64(id))
		offset := max(2, len(prefix))
		buf := make([]byte, offset+65507)
		copy(buf[offset-len(prefix):offset], prefix)
		var h [2]byte
		for {
			if _, err := io.ReadFull(bridge, h[:]); err != nil {
				return
			}
			n := int(binary.BigEndian.Uint16(h[:]))
			if n > 65507 {
				return
			}
			body := buf[offset : offset+n]
			if _, err := io.ReadFull(bridge, body); err != nil {
				return
			}
			err := p.conn.SendDatagram(buf[offset-len(prefix) : offset+n])
			if err == nil {
				p.packets.sent.Add(1)
				continue
			}
			var large *quic.DatagramTooLargeError
			if !errors.As(err, &large) {
				return
			}
			// Reuse the payload buffer. Keep space for the two-byte stream
			// length even for one-byte datagram IDs.
			copy(buf[offset-2:offset], h[:])
			if _, err = s.Write(buf[offset-2 : offset+n]); err != nil {
				return
			}
			p.packets.oversize.Add(1)
			copy(buf[offset-len(prefix):offset], prefix)
		}
	}()
	// net.Pipe serializes whole Writes. Both receive paths must supply a
	// complete length-prefixed frame in one Write to preserve boundaries.
	go func() {
		defer bridge.Close()
		var h [2]byte
		for {
			if _, err := io.ReadFull(s, h[:]); err != nil {
				return
			}
			n := int(binary.BigEndian.Uint16(h[:]))
			if n > 65507 {
				return
			}
			frame := make([]byte, 2+n)
			copy(frame, h[:])
			if _, err := io.ReadFull(s, frame[2:]); err != nil {
				return
			}
			if _, err := bridge.Write(frame); err != nil {
				return
			}
		}
	}()
	go func() {
		defer bridge.Close()
		for {
			select {
			case <-done:
				return
			case <-p.conn.Context().Done():
				return
			case body := <-q:
				frame := make([]byte, len(body)+2)
				binary.BigEndian.PutUint16(frame, uint16(len(body)))
				copy(frame[2:], body)
				if _, err := bridge.Write(frame); err != nil {
					return
				}
			}
		}
	}()
	return packetEnd{user, s}
}

// Closing the socket must also unblock an oversized QUIC write that is
// waiting for peer credit, even when the pipe writer cannot read its EOF.
type packetEnd struct {
	net.Conn
	stream *streamConn
}

func (p packetEnd) Close() error {
	err := p.Conn.Close()
	p.stream.Close()
	return err
}

// A UDP association has no half-close. A FIN releases its socket.
func (p packetEnd) CloseWrite() error { return p.Close() }
