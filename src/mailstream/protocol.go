package mailstream

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"sync"

	"github.com/flynn/noise"
	"itom.local/mailstream/v160"
)

const (
	maxPayload = 64 << 10
	maxWire    = maxPayload + 128
	// MaxRecordWireBytes bounds one immutable retransmission, before MIME encoding.
	MaxRecordWireBytes = maxWire
	headerSize         = 29
	hello              = byte(1)
	accept             = byte(2)
	sealed             = byte(3)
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
	copy(b, "ITM6")
	b[4] = kind
	copy(b[5:21], id[:])
	binary.BigEndian.PutUint64(b[21:], sequence)
	return b
}

func parseHeader(b []byte) (byte, SessionID, uint64, error) {
	var id SessionID
	if len(b) < headerSize || len(b) > maxWire || !bytes.Equal(b[:4], []byte("ITM6")) {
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
	prologue := append([]byte("ITOM-mailstream-v160-transitional\x00"+identity+"\x00"), id[:]...)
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
	compact  *v160.ReliableChannel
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
	if c.compact != nil {
		f, err := decodeFrame(body)
		if err != nil {
			return nil, 0, err
		}
		cf, err := toCompactFrame(f)
		if err != nil {
			return nil, 0, err
		}
		w, seq, err := c.compact.Send([]v160.Frame{cf})
		return w, seq, compactError(err)
	}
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
	if c.compact != nil {
		return nil, 0, ErrProtocol
	} // compact receiver owns authenticated delivery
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
	frameGap
	frameGrantDemand
)

type frame struct {
	kind   byte
	stream uint32
	offset uint64
	data   []byte
}

// The active transport uses kind-specific canonical varints. Fixed-width
// maintenance payloads that still belong to the legacy carrier are removed
// with that carrier, not silently reinterpreted in the new format.
const maxFrameOverhead = 1 + 5 + 10 + 3

const (
	hasStream = 1 << iota
	hasOffset
	hasPayload
	hasWindow
	hasGapEnd
)

func frameFields(kind byte) int {
	switch kind {
	case frameReady, frameBusy, frameRouteReady:
		return 0
	case frameReadyAck, frameReceipt, frameControlRead, frameControlCollected, frameStorageRecovered:
		return hasPayload
	case frameOpen:
		return hasStream | hasPayload
	case frameOpenOK:
		return hasStream
	case frameData:
		return hasStream | hasOffset | hasPayload
	case frameWindow:
		return hasStream | hasOffset | hasWindow
	case frameGap:
		return hasStream | hasOffset | hasGapEnd
	case frameFIN, frameReset:
		return hasStream | hasOffset
	case framePing, framePong, frameRetired, frameCollect, frameCollected, frameSegment,
		frameStoragePressure, frameAccountPing, frameAccountPong, frameAccountSet, frameGrantUpdate, frameAccountHealth:
		return hasOffset | hasPayload
	case frameAccountSetAck, frameGrantAck, frameGrantDemand:
		return hasOffset
	default:
		return -1
	}
}

func takeCanonicalVarint(b *[]byte) (uint64, error) {
	value, n := binary.Uvarint(*b)
	if n <= 0 {
		return 0, ErrProtocol
	}
	var canonical [10]byte
	if binary.PutUvarint(canonical[:], value) != n {
		return 0, ErrProtocol
	}
	*b = (*b)[n:]
	return value, nil
}

func (f frame) encode() ([]byte, error) {
	fields := frameFields(f.kind)
	if fields < 0 || (fields&hasStream == 0) != (f.stream == 0) ||
		fields&hasOffset == 0 && f.offset != 0 ||
		fields&(hasPayload|hasWindow|hasGapEnd) == 0 && len(f.data) != 0 ||
		len(f.data) > maxPayload {
		return nil, ErrProtocol
	}
	if f.kind == frameData && (len(f.data) == 0 || f.offset > math.MaxUint64-uint64(len(f.data))) ||
		f.kind == frameOpen && (len(f.data) == 0 || len(f.data) > 256) {
		return nil, ErrProtocol
	}
	b := make([]byte, 1, min(maxPayload, maxFrameOverhead+len(f.data)))
	b[0] = f.kind
	if fields&hasStream != 0 {
		b = binary.AppendUvarint(b, uint64(f.stream))
	}
	if fields&hasOffset != 0 {
		b = binary.AppendUvarint(b, f.offset)
	}
	switch {
	case fields&hasWindow != 0:
		if len(f.data) != 4 {
			return nil, ErrProtocol
		}
		b = binary.AppendUvarint(b, uint64(binary.BigEndian.Uint32(f.data)))
	case fields&hasGapEnd != 0:
		if len(f.data) != 8 {
			return nil, ErrProtocol
		}
		end := binary.BigEndian.Uint64(f.data)
		if end <= f.offset {
			return nil, ErrProtocol
		}
		b = binary.AppendUvarint(b, end)
	case fields&hasPayload != 0:
		b = binary.AppendUvarint(b, uint64(len(f.data)))
		if len(b)+len(f.data) > maxPayload {
			return nil, ErrCapacity
		}
		b = append(b, f.data...)
	}
	return b, nil
}

func decodeFrame(b []byte) (frame, error) {
	if len(b) == 0 || len(b) > maxPayload {
		return frame{}, ErrProtocol
	}
	f := frame{kind: b[0]}
	fields := frameFields(f.kind)
	if fields < 0 {
		return frame{}, ErrProtocol
	}
	b = b[1:]
	var err error
	if fields&hasStream != 0 {
		stream, e := takeCanonicalVarint(&b)
		if e != nil || stream == 0 || stream > math.MaxUint32 {
			return frame{}, ErrProtocol
		}
		f.stream = uint32(stream)
	}
	if fields&hasOffset != 0 {
		f.offset, err = takeCanonicalVarint(&b)
		if err != nil {
			return frame{}, err
		}
	}
	switch {
	case fields&hasWindow != 0:
		value, e := takeCanonicalVarint(&b)
		if e != nil || value > math.MaxUint32 {
			return frame{}, ErrProtocol
		}
		f.data = binary.BigEndian.AppendUint32(nil, uint32(value))
	case fields&hasGapEnd != 0:
		value, e := takeCanonicalVarint(&b)
		if e != nil || value <= f.offset {
			return frame{}, ErrProtocol
		}
		f.data = binary.BigEndian.AppendUint64(nil, value)
	case fields&hasPayload != 0:
		n, e := takeCanonicalVarint(&b)
		if e != nil || n != uint64(len(b)) {
			return frame{}, ErrProtocol
		}
		if n != 0 {
			f.data = b
		}
		b = nil
	}
	if len(b) != 0 || f.kind == frameData && (len(f.data) == 0 || f.offset > math.MaxUint64-uint64(len(f.data))) ||
		f.kind == frameOpen && (len(f.data) == 0 || len(f.data) > 256) {
		return frame{}, ErrProtocol
	}
	return f, nil
}
