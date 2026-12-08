package mailstream

import (
	"bufio"
	"encoding/binary"
	"io"
)

// A DNS lane is an ordered, authenticated Rev4 stream. The original ITOM
// header is reconstructed losslessly before Noise authenticates the packet.
// A replacement lane starts with empty context; no cross-lane delta state.
// Full handshake packets always carry their original identity. A subsequent
// sealed record may omit the repeated 21-byte prefix and use a varint nonce.
type auxiliaryRecordWriter struct{ id SessionID }
type auxiliaryRecordReader struct {
	id SessionID
	r  *bufio.Reader
}

func (w *auxiliaryRecordWriter) appendRecord(dst, wire []byte) ([]byte, error) {
	kind, id, seq, err := parseHeader(wire)
	if err != nil {
		return dst, err
	}
	if kind == sealed && id == w.id && len(wire) >= headerSize+17 {
		var nonce [10]byte
		n := binary.PutUvarint(nonce[:], seq)
		size := n + len(wire) - headerSize
		dst = binary.AppendUvarint(dst, uint64(size)<<1|1)
		dst = append(dst, nonce[:n]...)
		return append(dst, wire[headerSize:]...), nil
	}
	dst = binary.AppendUvarint(dst, uint64(len(wire))<<1)
	w.id = id
	return append(dst, wire...), nil
}

func (r *auxiliaryRecordReader) readRecord() ([]byte, error) {
	// Bound every allocation before reading attacker-controlled length. The
	// receiver's Noise authentication still decides whether the packet is valid.
	var prefix [3]byte
	var tag uint64
	for i := range prefix {
		b, err := r.r.ReadByte()
		if err != nil {
			return nil, err
		}
		prefix[i] = b
		if b&0x80 == 0 {
			v, rest, ok := takeVarint(prefix[:i+1])
			if !ok || len(rest) != 0 {
				return nil, ErrProtocol
			}
			tag = v
			break
		}
		if i == len(prefix)-1 {
			return nil, ErrProtocol
		}
	}
	n := int(tag >> 1)
	if n == 0 || n > maxWire {
		return nil, ErrProtocol
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r.r, data); err != nil {
		return nil, err
	}
	if tag&1 == 0 {
		_, id, _, err := parseHeader(data)
		if err != nil {
			return nil, err
		}
		r.id = id
		return data, nil
	}
	if r.id == (SessionID{}) {
		return nil, ErrProtocol
	}
	seq, body, ok := takeVarint(data)
	if !ok || len(body) < 17 || len(body) > maxWire-headerSize {
		return nil, ErrProtocol
	}
	return append(header(sealed, r.id, seq), body...), nil
}
