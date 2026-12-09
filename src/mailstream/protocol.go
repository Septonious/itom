package mailstream

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"sync"

	"github.com/flynn/noise"
)

const (
	wireMagic  = "ITM4"
	maxPayload = 64 << 10
	maxWire    = maxPayload + 128
	headerSize = 29
	hello      = byte(1)
	accept     = byte(2)
	sealed     = byte(3)
)

var (
	ErrProtocol = errors.New("MAILSTREAM_PROTOCOL")
	ErrAuth     = errors.New("MAILSTREAM_AUTHENTICATION")
	ErrClosed   = errors.New("MAILSTREAM_CLOSED")
	ErrCapacity = errors.New("MAILSTREAM_CAPACITY")
	ErrBusy     = errors.New("MAILSTREAM_SERVER_BUSY")
)

type SessionID [16]byte

func header(kind byte, id SessionID, sequence uint64) []byte {
	b := make([]byte, headerSize)
	copy(b, wireMagic)
	b[4] = kind
	copy(b[5:21], id[:])
	binary.BigEndian.PutUint64(b[21:], sequence)
	return b
}

func parseHeader(b []byte) (byte, SessionID, uint64, error) {
	var id SessionID
	if len(b) < headerSize || len(b) > maxWire || !bytes.Equal(b[:4], []byte(wireMagic)) {
		return 0, id, 0, ErrProtocol
	}
	copy(id[:], b[5:21])
	if id == (SessionID{}) || b[4] < hello || b[4] > sealed {
		return 0, id, 0, ErrProtocol
	}
	return b[4], id, binary.BigEndian.Uint64(b[21:]), nil
}

type handshake struct {
	id    SessionID
	state *noise.HandshakeState
}

func newHandshake(psk []byte, identity string, id SessionID, client bool) (*handshake, error) {
	if len(psk) != 32 || len(identity) == 0 || len(identity) > 64 || id == (SessionID{}) {
		return nil, ErrProtocol
	}
	prologue := append([]byte("ITOM-mailstream-v4\x00"+identity+"\x00"+bulkProfilePrologue), id[:]...)
	s, err := noise.NewHandshakeState(noise.Config{CipherSuite: noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashSHA256), Pattern: noise.HandshakeNN, Initiator: client, PresharedKey: psk, PresharedKeyPlacement: 0, Prologue: prologue})
	if err != nil {
		return nil, ErrAuth
	}
	return &handshake{id, s}, nil
}

func initiate(psk []byte, identity string) (*handshake, []byte, error) {
	var id SessionID
	if _, err := rand.Read(id[:]); err != nil {
		return nil, nil, err
	}
	h, err := newHandshake(psk, identity, id, true)
	if err != nil {
		return nil, nil, err
	}
	b, _, _, err := h.state.WriteMessage(header(hello, id, 0), []byte("client"))
	if err != nil {
		return nil, nil, ErrAuth
	}
	return h, b, nil
}

func respond(psk []byte, identity string, b []byte) (*cipherPair, []byte, error) {
	kind, id, seq, err := parseHeader(b)
	if err != nil || kind != hello || seq != 0 {
		return nil, nil, ErrProtocol
	}
	h, err := newHandshake(psk, identity, id, false)
	if err != nil {
		return nil, nil, err
	}
	payload, _, _, err := h.state.ReadMessage(nil, b[headerSize:])
	if err != nil || !bytes.Equal(payload, []byte("client")) {
		return nil, nil, ErrAuth
	}
	reply, c2s, s2c, err := h.state.WriteMessage(header(accept, id, 0), []byte("server"))
	if err != nil {
		return nil, nil, ErrAuth
	}
	return newCipherPair(id, s2c, c2s), reply, nil
}

func (h *handshake) finish(b []byte) (*cipherPair, error) {
	kind, id, seq, err := parseHeader(b)
	if err != nil || kind != accept || id != h.id || seq != 0 {
		return nil, ErrProtocol
	}
	payload, c2s, s2c, err := h.state.ReadMessage(nil, b[headerSize:])
	if err != nil || !bytes.Equal(payload, []byte("server")) {
		return nil, ErrAuth
	}
	return newCipherPair(id, c2s, s2c), nil
}

// Each direction has a Noise split key and one monotonic sequence owner.
// Retransmission repeats the identical encrypted packet; it never encrypts
// different plaintext under a reused nonce. A new VPN session has new Noise
// ephemeral keys and a fresh random session ID. No cipher state is restored.
type cipherPair struct {
	id       SessionID
	mu       sync.Mutex
	send     noise.Cipher
	recv     noise.Cipher
	sequence uint64
}

func newCipherPair(id SessionID, send, recv *noise.CipherState) *cipherPair {
	return &cipherPair{id: id, send: send.Cipher(), recv: recv.Cipher()}
}
func (c *cipherPair) seal(body []byte) ([]byte, uint64, error) {
	if len(body) == 0 || len(body) > maxPayload {
		return nil, 0, ErrCapacity
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sequence == math.MaxUint64 {
		return nil, 0, ErrCapacity
	}
	seq := c.sequence
	c.sequence++
	h := header(sealed, c.id, seq)
	return c.send.Encrypt(h, seq, h, body), seq, nil
}
func (c *cipherPair) open(b []byte) ([]byte, uint64, error) {
	kind, id, seq, err := parseHeader(b)
	if err != nil || kind != sealed || id != c.id {
		return nil, 0, ErrProtocol
	}
	plain, err := c.recv.Decrypt(nil, seq, b[:headerSize], b[headerSize:])
	if err != nil || len(plain) == 0 || len(plain) > maxPayload {
		return nil, 0, ErrAuth
	}
	return plain, seq, nil
}

const (
	frameReady byte = iota + 1
	frameReadyAck
	frameOpen
	frameOpenOK
	frameData
	frameWindow
	frameFIN
	frameReset
	framePing
	framePong
	frameReceipt
	frameRetired
	frameBusy
	frameCollect
	frameCollected
	frameRouteReady
	frameReclaimed
	frameSegment
	frameControlRead
	frameControlCollected
	frameStorageRecovered
	frameStoragePressure
	frameAccountPing
	frameAccountPong
	frameAccountSet
	frameAccountSetAck
	frameGrantUpdate
	frameGrantAck
	frameAccountHealth
	frameCapacityReport
	frameDNSCapacity
)

type frame struct {
	kind   byte
	stream uint32
	offset uint64
	data   []byte
}

// Frames use five kind bits and two presence bits. Zero fields are omitted;
// nonzero stream identifiers and offsets are canonical unsigned varints.
// The last flag is reserved for a kind-specific compact payload. Encryption,
// the outer sequence, and the session identifier are unchanged in strength.
const (
	frameKindMask     = 31
	frameHasStream    = 1 << 5
	frameHasOffset    = 1 << 6
	frameCompact      = 1 << 7
	maxReceiptEntries = 128
)

func takeVarint(b []byte) (uint64, []byte, bool) {
	v, n := binary.Uvarint(b)
	if n <= 0 || n > 1 && b[n-1] == 0 {
		return 0, nil, false
	}
	return v, b[n:], true
}

func (f frame) encode() ([]byte, error) {
	if f.kind < frameReady || f.kind > frameDNSCapacity || len(f.data) > maxPayload-13 {
		return nil, ErrProtocol
	}
	tag := f.kind
	body := f.data
	switch f.kind {
	case frameReceipt:
		if f.stream != 0 || f.offset != 0 {
			return nil, ErrProtocol
		}
		compact, ranges, err := encodeReceipt(body)
		if err != nil {
			return nil, err
		}
		body = compact
		if ranges {
			tag |= frameCompact
		}
	case frameWindow:
		if len(body) != 4 {
			return nil, ErrProtocol
		}
		// Both normal window values fit without a payload byte. Other valid
		// values retain an explicit varint; decodeFrame restores the old API.
		switch binary.BigEndian.Uint32(body) {
		case initialStreamWindow:
			body = nil
		case streamWindow:
			body = nil
			tag |= frameCompact
		default:
			body = binary.AppendUvarint(nil, uint64(binary.BigEndian.Uint32(body)))
		}
	}
	b := make([]byte, 1, 13+len(body))
	if f.stream != 0 {
		tag |= frameHasStream
		b = binary.AppendUvarint(b, uint64(f.stream))
	}
	if f.offset != 0 {
		tag |= frameHasOffset
		b = binary.AppendUvarint(b, f.offset)
	}
	b[0] = tag
	b = append(b, body...)
	if len(b) > maxPayload {
		return nil, ErrCapacity
	}
	return b, nil
}

func decodeFrame(b []byte) (frame, error) {
	if len(b) == 0 || len(b) > maxPayload {
		return frame{}, ErrProtocol
	}
	tag := b[0]
	f := frame{kind: tag & frameKindMask}
	if f.kind < frameReady || f.kind > frameDNSCapacity {
		return frame{}, ErrProtocol
	}
	b = b[1:]
	if tag&frameHasStream != 0 {
		v, rest, ok := takeVarint(b)
		if !ok || v == 0 || v > math.MaxUint32 {
			return frame{}, ErrProtocol
		}
		f.stream, b = uint32(v), rest
	}
	if tag&frameHasOffset != 0 {
		v, rest, ok := takeVarint(b)
		if !ok || v == 0 {
			return frame{}, ErrProtocol
		}
		f.offset, b = v, rest
	}
	switch f.kind {
	case frameReceipt:
		if f.stream != 0 || f.offset != 0 {
			return frame{}, ErrProtocol
		}
		var err error
		b, err = decodeReceipt(b, tag&frameCompact != 0)
		if err != nil {
			return frame{}, err
		}
	case frameWindow:
		var v uint64
		if tag&frameCompact != 0 {
			if len(b) != 0 {
				return frame{}, ErrProtocol
			}
			v = streamWindow
		} else if len(b) == 0 {
			v = initialStreamWindow
		} else {
			value, rest, ok := takeVarint(b)
			if !ok || len(rest) != 0 || value > math.MaxUint32 || value == initialStreamWindow || value == streamWindow {
				return frame{}, ErrProtocol
			}
			v = value
		}
		b = binary.BigEndian.AppendUint32(nil, uint32(v))
	default:
		if tag&frameCompact != 0 {
			return frame{}, ErrProtocol
		}
	}
	f.data = b
	return f, nil
}
