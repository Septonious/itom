package mailstream

import (
	"encoding/binary"
	"math"

	"itom.local/mailstream/v160"
)

// Convert the application multiplexor's internal operations to the new record
// vocabulary. This is not an alternate wire decoder. Legacy physical mailbox
// operations are deliberately not representable in compact records.
func toCompactFrame(f frame) (v160.Frame, error) {
	c := v160.Frame{Stream: f.stream, Offset: f.offset, Payload: f.data}
	switch f.kind {
	case frameGrantDemand:
		c.Kind = v160.GrantDemand
	case frameGrantUpdate:
		c.Kind = v160.Grant
	case frameGrantAck:
		c.Kind = v160.GrantAck
	case frameOpen:
		c.Kind = v160.Open
	case frameOpenOK:
		c.Kind = v160.OpenOK
	case frameData:
		c.Kind = v160.Data
	case frameWindow:
		if len(f.data) != 4 || f.offset > math.MaxUint64-uint64(binary.BigEndian.Uint32(f.data)) {
			return v160.Frame{}, ErrProtocol
		}
		c.Kind, c.Payload, c.Value = v160.Window, nil, f.offset+uint64(binary.BigEndian.Uint32(f.data))
	case frameGap:
		if len(f.data) != 8 {
			return v160.Frame{}, ErrProtocol
		}
		c.Kind, c.Payload, c.Value = v160.Gap, nil, binary.BigEndian.Uint64(f.data)
	case frameFIN:
		c.Kind = v160.FIN
	case frameReset:
		c.Kind = v160.Reset
	case framePing:
		c.Kind = v160.Ping
	case framePong:
		c.Kind = v160.Pong
	default:
		return v160.Frame{}, ErrProtocol
	}
	return c, nil
}

func fromCompactFrame(c v160.Frame) (frame, error) {
	f := frame{stream: c.Stream, offset: c.Offset, data: c.Payload}
	switch c.Kind {
	case v160.Open:
		f.kind = frameOpen
	case v160.OpenOK:
		f.kind = frameOpenOK
	case v160.Data:
		f.kind = frameData
	case v160.Window:
		if c.Value < c.Offset || c.Value-c.Offset > math.MaxUint32 {
			return frame{}, ErrProtocol
		}
		f.kind, f.data = frameWindow, binary.BigEndian.AppendUint32(nil, uint32(c.Value-c.Offset))
	case v160.Gap:
		if c.Value <= c.Offset {
			return frame{}, ErrProtocol
		}
		f.kind, f.data = frameGap, binary.BigEndian.AppendUint64(nil, c.Value)
	case v160.FIN:
		f.kind = frameFIN
	case v160.Reset:
		f.kind = frameReset
	case v160.Ping:
		f.kind = framePing
	case v160.Pong:
		f.kind = framePong
	default:
		return frame{}, ErrProtocol
	}
	return f, nil
}

func compactError(err error) error {
	if err == nil {
		return nil
	}
	if err == v160.ErrCapacity {
		return ErrCapacity
	}
	return err
}
