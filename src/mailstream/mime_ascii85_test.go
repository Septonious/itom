package mailstream

import (
	"bytes"
	"encoding/ascii85"
	"math/rand"
	"testing"
)

func TestASCII85WireMatchesStandardEncoder(t *testing.T) {
	random := rand.New(rand.NewSource(42))
	body := make([]byte, 3*ascii85PlainBlock+3)
	_, _ = random.Read(body)
	copy(body, []byte{0xff, 0xff, 0xff, 0xff})
	// Exercise zero shorthands across a line boundary as well as every
	// final partial-word width. Write the reference envelope line by line.
	clear(body[ascii85PlainBlock-4 : ascii85PlainBlock+4])
	for size := 0; size <= len(body); size++ {
		var want bytes.Buffer
		want.WriteString(ascii85MIMEHeader)
		for offset := 0; offset < size; offset += ascii85PlainBlock {
			block := body[offset:min(size, offset+ascii85PlainBlock)]
			out := make([]byte, ascii85.MaxEncodedLen(len(block)))
			n := ascii85.Encode(out, block)
			want.Write(out[:n])
			want.WriteString("\r\n")
		}
		if got := encodeMail(body[:size]); !bytes.Equal(got, want.Bytes()) {
			t.Fatalf("MIME wire changed for %d payload bytes", size)
		}
	}
}
