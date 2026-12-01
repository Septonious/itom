package mailstream

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"itom.local/mailstream/v160"
)

func TestRC5LiveFrameCodec(t *testing.T) {
	for kind := byte(frameReady); kind <= frameGap; kind++ {
		flags := frameFields(kind)
		if kind == frameReclaimed {
			if flags >= 0 {
				t.Fatal("obsolete operation accepted")
			}
			continue
		}
		if flags < 0 {
			t.Fatal("missing live frame kind", kind)
		}
		f := frame{kind: kind}
		if flags&hasStream != 0 {
			f.stream = 131071
		}
		if flags&hasOffset != 0 {
			f.offset = 123456
		}
		if flags&hasPayload != 0 {
			f.data = []byte("fixture")
		}
		if flags&hasWindow != 0 {
			f.data = binary.BigEndian.AppendUint32(nil, 1<<20)
		}
		if flags&hasGapEnd != 0 {
			f.data = binary.BigEndian.AppendUint64(nil, f.offset+4096)
		}
		b, err := f.encode()
		if err != nil {
			t.Fatalf("kind %d: %v", kind, err)
		}
		got, err := decodeFrame(b)
		if err != nil || got.kind != f.kind || got.stream != f.stream || got.offset != f.offset || !bytes.Equal(got.data, f.data) {
			t.Fatalf("round trip %d: %v", kind, err)
		}
		if _, err = decodeFrame(append(bytes.Clone(b), 0)); err == nil {
			t.Fatalf("kind %d accepted trailing byte", kind)
		}
	}
	b, err := (frame{kind: frameData, stream: 1, data: []byte("abc")}).encode()
	if err != nil || !bytes.Equal(b, []byte{frameData, 1, 0, 3, 'a', 'b', 'c'}) {
		t.Fatal("noncanonical DATA vector", b, err)
	}
	if b, err = (frame{kind: frameReady}).encode(); err != nil || len(b) != 1 {
		t.Fatal("READY did not remove unused fields")
	}
	f := frame{kind: frameData, stream: math.MaxUint32, offset: math.MaxUint64 - (maxPayload - maxFrameOverhead), data: bytes.Repeat([]byte{1}, maxPayload-maxFrameOverhead)}
	b, err = f.encode()
	if err != nil || len(b) != maxPayload {
		t.Fatal("maximum header/size", len(b), err)
	}
	if _, err = decodeFrame(b); err != nil {
		t.Fatal(err)
	}
}

func TestRC5LiveFrameRejectsMalformedAndOldWire(t *testing.T) {
	for _, b := range [][]byte{
		{}, {255}, {frameReclaimed}, {frameData, 0, 0, 1, 'x'},
		{frameData, 0x81, 0, 0, 1, 'x'}, {frameData, 1, 0, 2, 'x'},
		{frameWindow, 1, 0, 0x80, 0}, {frameGap, 1, 2, 1},
		{frameReady, 0}, {frameOpen, 1, 0},
	} {
		if _, err := decodeFrame(b); err == nil {
			t.Fatalf("accepted malformed %x", b)
		}
	}
	old := header(hello, SessionID{1}, 0)
	copy(old, "ITM3")
	if _, _, _, err := parseHeader(old); err == nil {
		t.Fatal("old wire accepted")
	}
}

func TestRC5LiveReceiptRangePayload(t *testing.T) {
	ids := make([]uint64, 32)
	for i := range ids {
		ids[i] = uint64(i) + 1000
	}
	data, err := v160.EncodeReceipts(ids)
	if err != nil || len(data) != 3 {
		t.Fatal("receipt range", len(data), err)
	}
	b, err := (frame{kind: frameReceipt, data: data}).encode()
	if err != nil || len(b) != 5 {
		t.Fatal("receipt frame", len(b), err)
	}
	got, err := decodeFrame(b)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := v160.DecodeReceipts(got.data)
	if err != nil || len(actual) != len(ids) {
		t.Fatal(err)
	}
	for i := range ids {
		if actual[i] != ids[i] {
			t.Fatal("receipt changed")
		}
	}
}

func FuzzRC5LiveFrame(f *testing.F) {
	f.Add([]byte{frameData, 1, 0, 1, 'x'})
	f.Add([]byte{frameReady})
	f.Fuzz(func(t *testing.T, b []byte) {
		frame, err := decodeFrame(b)
		if err != nil {
			return
		}
		got, err := frame.encode()
		if err != nil || !bytes.Equal(got, b) {
			t.Fatal("noncanonical accepted frame")
		}
	})
}
