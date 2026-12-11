package session

import (
	"testing"
)

// These are in-process data-structure benchmarks, not IMAP or VPN goodput.
func benchBuffer(b *testing.B, size int, fragments int, reverse bool) {
	b.Helper()
	budget, e := NewReceiveBudget(1 << 20)
	if e != nil {
		b.Fatal(e)
	}
	r, e := NewReceiveBuffer(1<<20, 256, budget)
	if e != nil {
		b.Fatal(e)
	}
	defer r.Reset()
	payload := make([]byte, size)
	dst := make([]byte, size*fragments)
	b.SetBytes(int64(size * fragments))
	b.ReportAllocs()
	var offset uint64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := 0; j < fragments; j++ {
			k := j
			if reverse {
				k = fragments - j - 1
			}
			n, e := r.Insert(offset+uint64(k*size), payload)
			if e != nil || n != uint64(size) {
				b.Fatal(n, e)
			}
		}
		n, e := r.Read(dst)
		if e != nil || n != len(dst) {
			b.Fatal(n, e)
		}
		offset += uint64(n)
	}
}
func BenchmarkReceiveOrdered1K(b *testing.B)    { benchBuffer(b, 1024, 1, false) }
func BenchmarkReceiveOrdered16K(b *testing.B)   { benchBuffer(b, 16<<10, 1, false) }
func BenchmarkReceiveReverse16x1K(b *testing.B) { benchBuffer(b, 1024, 16, true) }
