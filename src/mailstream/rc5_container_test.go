package mailstream

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestRC5ContainerCanonicalLengths(t *testing.T) {
	id := SessionID{1}
	for _, sizes := range [][]int{{0, 0}, {1, 99}, {99, 16384}, {65536, 65536, 65536}} {
		var records [][]byte
		for i, n := range sizes {
			records = append(records, append(header(sealed, id, uint64(i)), make([]byte, n)...))
		}
		raw := packMail(records)
		want := containerHeaderSize
		for _, record := range records {
			want += containerPacketSize(record)
		}
		if len(raw) != want {
			t.Fatalf("container accounting got %d want %d", len(raw), want)
		}
		decoded, err := decodeMail(encodeMail(raw))
		if err != nil || len(decoded) != len(records) {
			t.Fatalf("decode: %v", err)
		}
		for i := range records {
			if !bytes.Equal(records[i], decoded[i]) {
				t.Fatal("record changed")
			}
		}
	}
}

func TestRC5ContainerRejectsMalformedLengths(t *testing.T) {
	record := header(sealed, SessionID{1}, 0)
	valid := packMail([][]byte{record, record})
	prefix := []byte{'I', 'T', 'B', '6', 2}
	// The former fixed-width envelope is no longer a valid representation.
	legacy := append([]byte{'I', 'T', 'B', '6', 0, 2}, binary.BigEndian.AppendUint32(nil, uint32(len(record)))...)
	legacy = append(legacy, record...)
	legacy = append(legacy, binary.BigEndian.AppendUint32(nil, uint32(len(record)))...)
	legacy = append(legacy, record...)
	cases := [][]byte{legacy, valid[:len(valid)-1], append(bytes.Clone(valid), 0), append(bytes.Clone(prefix), 0), append(bytes.Clone(prefix), 0xff), append(bytes.Clone(prefix), 0x9d, 0x00), append(bytes.Clone(prefix), binary.AppendUvarint(nil, 1<<40)...), append([]byte{'I', 'T', 'B', '6', 17}, valid[5:]...)}
	for i, v := range cases {
		if _, err := unpackMail(v); err == nil {
			t.Fatalf("malformed container %d accepted", i)
		}
	}
}

func FuzzRC5Container(f *testing.F) {
	record := header(sealed, SessionID{1}, 0)
	f.Add(packMail([][]byte{record, record}))
	f.Add([]byte("ITB6\x02\x80"))
	f.Fuzz(func(t *testing.T, b []byte) {
		records, err := unpackMail(b)
		if err == nil && !bytes.Equal(packMail(records), b) {
			t.Fatal("noncanonical container accepted")
		}
	})
}
