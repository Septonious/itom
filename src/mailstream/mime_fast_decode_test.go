package mailstream

import (
	"bytes"
	"encoding/ascii85"
	"math/rand"
	"testing"
)

func TestRC3FastASCII85DecoderMatchesStandard(t *testing.T) {
	rng := rand.New(rand.NewSource(27))
	body := make([]byte, 384<<10)
	_, _ = rng.Read(body)
	clear(body[380:388])
	for _, size := range []int{0, 1, 2, 3, 4, 5, 383, 384, 385, 768, 4096, 65536, len(body)} {
		raw := encodeMail(body[:size])[len(ascii85MIMEHeader):]
		variants := [][]byte{raw, bytes.ReplaceAll(raw, []byte("\r\n"), []byte(" \n\t")), append(bytes.Clone(raw), '~'), append(bytes.Clone(raw), '!')}
		for _, input := range variants {
			for _, cap := range []int{0, 1, 4, max(0, size-1), size, size + 4, size + 16} {
				want, got := make([]byte, cap), make([]byte, cap)
				wn, wc, we := ascii85.Decode(want, input, true)
				gn, gc, ge := decodeASCII85Fast(got, input)
				if wn != gn || wc != gc || (we != nil) != (ge != nil) || !bytes.Equal(want[:wn], got[:gn]) || (we != nil && we.Error() != ge.Error()) {
					t.Fatalf("size=%d cap=%d standard=(%d,%d,%v) fast=(%d,%d,%v)", size, cap, wn, wc, we, gn, gc, ge)
				}
			}
		}
	}
}

func FuzzRC3FastASCII85Decoder(f *testing.F) {
	for _, p := range [][]byte{[]byte("!!!!!\r\nzz\n"), []byte("uuuuu"), []byte("!\n!\t!!!"), []byte("!!!"), []byte("z!~"), []byte("\r\n!!!!"), []byte("!!!!!\r\n~")} {
		f.Add(p, uint16(64))
	}
	f.Fuzz(func(t *testing.T, input []byte, capacity uint16) {
		if len(input) > 1<<20 {
			t.Skip()
		}
		want, got := make([]byte, int(capacity)), make([]byte, int(capacity))
		wn, wc, we := ascii85.Decode(want, input, true)
		gn, gc, ge := decodeASCII85Fast(got, input)
		if wn != gn || wc != gc || (we != nil) != (ge != nil) || !bytes.Equal(want[:wn], got[:gn]) || (we != nil && we.Error() != ge.Error()) {
			t.Fatalf("standard=(%d,%d,%v) fast=(%d,%d,%v)", wn, wc, we, gn, gc, ge)
		}
	})
}

func BenchmarkRC3ASCII85Decode(b *testing.B) {
	body := make([]byte, 384<<10)
	_, _ = rand.New(rand.NewSource(27)).Read(body)
	src := encodeMail(body)[len(ascii85MIMEHeader):]
	dst := make([]byte, len(body)+4)
	for _, fast := range []bool{false, true} {
		name := "standard"
		if fast {
			name = "fast"
		}
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if fast {
					_, _, _ = decodeASCII85Fast(dst, src)
				} else {
					_, _, _ = ascii85.Decode(dst, src, true)
				}
			}
		})
	}
}
