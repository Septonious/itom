package mailstream

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

func receiptBytes(seqs ...uint64) []byte {
	var b []byte
	for _, v := range seqs {
		b = binary.BigEndian.AppendUint64(b, v)
	}
	return b
}

func TestCompactFrameSizes(t *testing.T) {
	tests := []struct {
		name string
		f    frame
		max  int
	}{
		{"open-ok", frame{kind: frameOpenOK, stream: 1}, 2},
		{"reset", frame{kind: frameReset, stream: 127}, 2},
		{"receipt", frame{kind: frameReceipt, data: receiptBytes(1000)}, 3},
		{"window", frame{kind: frameWindow, stream: 1, offset: 65536, data: binary.BigEndian.AppendUint32(nil, streamWindow)}, 5},
		{"ping", frame{kind: framePing, offset: 100}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := tt.f.encode()
			if err != nil || len(b) > tt.max {
				t.Fatalf("size %d: %v", len(b), err)
			}
			g, err := decodeFrame(b)
			if err != nil || g.kind != tt.f.kind || g.stream != tt.f.stream || g.offset != tt.f.offset || !bytes.Equal(g.data, tt.f.data) {
				t.Fatal("frame round trip", err)
			}
			t.Logf("old plain %d bytes; compact %d; authenticated full wire %d", 13+len(tt.f.data), len(b), headerSize+16+len(b))
		})
	}
	seqs := make([]uint64, 32)
	for i := range seqs {
		seqs[i] = 1000 + uint64(i)
	}
	f := frame{kind: frameReceipt, data: receiptBytes(seqs...)}
	b, e := f.encode()
	if e != nil || len(b) != 4 {
		t.Fatalf("consecutive receipt size %d: %v", len(b), e)
	}
	g, e := decodeFrame(b)
	if e != nil || !bytes.Equal(g.data, f.data) {
		t.Fatal("ranges", e)
	}
	t.Logf("32 consecutive receipts: old %d bytes; compact %d bytes; full authenticated wire %d bytes", 13+len(f.data), len(b), headerSize+16+len(b))
}

func TestCompactReceiptSparseSetsAndBounds(t *testing.T) {
	for _, input := range [][]uint64{{0}, {9, 2, 9, 4, 3}, {math.MaxUint64, 0, 1}, {math.MaxUint64 - 1, math.MaxUint64}, {3, 8, 13, 1000000000, math.MaxUint64}} {
		b, e := (frame{kind: frameReceipt, data: receiptBytes(input...)}).encode()
		if e != nil {
			t.Fatal(e)
		}
		f, e := decodeFrame(b)
		want := slices.Clone(input)
		slices.Sort(want)
		want = slices.Compact(want)
		if e != nil || !bytes.Equal(f.data, receiptBytes(want...)) {
			t.Fatal("receipt changed membership", input, e)
		}
	}
	bad := [][]byte{{frameReceipt}, {frameReceipt, 0x80}, {frameReceipt, 0x80, 0}, {frameReceipt, 1, 0}, {frameReceipt | frameCompact, 1, byte(maxReceiptEntries>>7)|0x80, byte(maxReceiptEntries>>7)}, {frameReceipt | frameCompact, 1, 0, 0, 0}, {frameReceipt | frameHasStream, 1, 1}, {frameOpenOK | frameHasStream, 0}, {frameOpenOK | frameCompact}}
	for _, b := range bad {
		if _, e := decodeFrame(b); e == nil {
			t.Fatalf("accepted malformed %x", b)
		}
	}
	b := append([]byte{frameReceipt}, bytes.Repeat([]byte{1}, maxReceiptEntries+1)...)
	if _, e := decodeFrame(b); e == nil {
		t.Fatal("unbounded receipt")
	}
}

func TestCompactDNSRecordsPreserveAuthentication(t *testing.T) {
	psk := bytes.Repeat([]byte{7}, 32)
	hs, hello, e := initiate(psk, "compact-dns")
	if e != nil {
		t.Fatal(e)
	}
	server, reply, e := respond(psk, "compact-dns", hello)
	if e != nil {
		t.Fatal(e)
	}
	client, e := hs.finish(reply)
	if e != nil {
		t.Fatal(e)
	}
	f := frame{kind: frameReceipt, data: receiptBytes(100, 101, 102)}
	plain, e := f.encode()
	if e != nil {
		t.Fatal(e)
	}
	a, _, e := client.seal(plain)
	if e != nil {
		t.Fatal(e)
	}
	b, _, e := client.seal(plain)
	if e != nil {
		t.Fatal(e)
	}
	w := auxiliaryRecordWriter{}
	var stream []byte
	for _, wire := range [][]byte{hello, a, b, a} {
		stream, e = w.appendRecord(stream, wire)
		if e != nil {
			t.Fatal(e)
		}
	}
	r := auxiliaryRecordReader{r: bufio.NewReader(bytes.NewReader(stream))}
	for i, want := range [][]byte{hello, a, b, a} {
		got, e := r.readRecord()
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("wire reconstruction", i, e)
		}
		if i > 0 {
			decoded, _, e := server.open(got)
			if e != nil || !bytes.Equal(decoded, plain) {
				t.Fatal("auth", e)
			}
		}
	}
	packed, e := w.appendRecord(nil, b)
	if e != nil || len(packed) >= len(b)-20 {
		t.Fatal("header not compact", len(packed), len(b), e)
	}
	t.Logf("established DNS receipt: %d bytes including record prefix; legacy ITOM receipt %d bytes", len(packed), 58+len(f.data))
	// A new physical lane cannot use a previous lane's context.
	bad := auxiliaryRecordReader{r: bufio.NewReader(bytes.NewReader(packed))}
	if _, e = bad.readRecord(); e == nil {
		t.Fatal("accepted compact record without session context")
	}
	// Altering the implicit identity/nonce must not authenticate.
	wrong := auxiliaryRecordReader{id: SessionID{9}, r: bufio.NewReader(bytes.NewReader(packed))}
	got, e := wrong.readRecord()
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = server.open(got); e == nil {
		t.Fatal("wrong implicit context authenticated")
	}
}

func FuzzCompactFrame(f *testing.F) {
	f.Add([]byte{frameReceipt, 1})
	f.Add([]byte{frameReceipt | frameCompact, 1, 31})
	f.Add([]byte{frameWindow | frameCompact | frameHasStream, 1})
	f.Fuzz(func(t *testing.T, b []byte) {
		x, e := decodeFrame(b)
		if e != nil {
			return
		}
		wire, e := x.encode()
		if e != nil {
			return
		}
		y, e := decodeFrame(wire)
		if e != nil || x.kind != y.kind || x.stream != y.stream || x.offset != y.offset || !bytes.Equal(x.data, y.data) {
			t.Fatal("non-round-trippable decoded frame")
		}
	})
}

func TestCompactReceipt128Consecutive(t *testing.T) {
	seqs:=make([]uint64,maxReceiptEntries)
	for i:=range seqs {seqs[i]=1000+uint64(i)}
	f:=frame{kind:frameReceipt,data:receiptBytes(seqs...)}
	b,err:=f.encode()
	if err!=nil || len(b)>5 {t.Fatal("range encoding",len(b),err)}
	g,err:=decodeFrame(b)
	if err!=nil || !bytes.Equal(g.data,f.data){t.Fatal("receipt membership",err)}
}
