package imap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	protocol "github.com/emersion/go-imap/v2"
)

// The protocol size limit includes headers; the complete message, not only
// its body, must fall exactly on the intended boundary. All data is local
// test text. This is a correctness test, not a throughput experiment.
func exactLiteralMessage(size, id int) []byte {
	msg := sizeExperimentMessage(nil, id)
	n := size - len(msg)
	if n < 2 {
		panic("invalid test literal size")
	}
	for n > 64 {
		msg = append(msg, bytes.Repeat([]byte("x"), 62)...)
		msg = append(msg, '\r', '\n')
		n -= 64
	}
	if n == 1 { // previous line can be shortened by one to retain a CRLF ending
		msg = msg[:len(msg)-3]
		msg = append(msg, '\r', '\n')
		n++
	}
	msg = append(msg, bytes.Repeat([]byte("x"), n-2)...)
	return append(msg, '\r', '\n')
}

func TestVerifiedLiteralBoundaries(t *testing.T) {
	for _, plus := range []bool{false, true} {
		t.Run(fmt.Sprintf("literal-plus=%t", plus), func(t *testing.T) {
			caps := protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}}
			if plus {
				caps[protocol.CapLiteralPlus] = struct{}{}
			}
			cfg, _ := tlsFixtureWithCaps(t, nil, caps)
			cfg.MaxMessageBytes = 65536
			ctx := context.Background()
			writer, e := ConnectTLS(ctx, cfg, "test-user", "test-password")
			if e != nil {
				t.Fatal(e)
			}
			defer writer.Close()
			reader, e := ConnectTLS(ctx, cfg, "test-user", "test-password")
			if e != nil {
				t.Fatal(e)
			}
			defer reader.Close()
			gotCaps := writer.client.Caps()
			if !gotCaps.Has(protocol.CapLiteralMinus) || gotCaps.Has(protocol.CapLiteralPlus) != plus {
				t.Fatalf("unexpected advertised capabilities: %v", gotCaps)
			}
			for i, size := range []int{4095, 4096, 4097, 65536} {
				msg := exactLiteralMessage(size, i)
				if len(msg) != size {
					t.Fatal("wrong literal size")
				}
				ref, e := writer.Append(ctx, "INBOX", msg)
				if e != nil {
					t.Fatal(e)
				}
				got, e := reader.Read(ctx, ref)
				if e != nil || !bytes.Equal(got, msg) {
					t.Fatalf("literal %d: %v", size, e)
				}
			}
			if _, e = writer.Append(ctx, "INBOX", exactLiteralMessage(65537, 7)); !errors.Is(e, ErrSize) {
				t.Fatalf("oversized literal not rejected: %v", e)
			}
			// Local pre-admission size refusal must not poison the connection.
			if _, e = writer.Append(ctx, "INBOX", exactLiteralMessage(4096, 8)); e != nil {
				t.Fatal(e)
			}
		})
	}
}
