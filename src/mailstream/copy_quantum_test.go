package mailstream

import (
	"testing"
	"time"
)

// Verify actual frame/AEAD/bundle sizes instead of assuming 32 KiB of
// application payload still takes 32 KiB after sealing.
func TestHomeSealedQuantum(t *testing.T) {
	key := make([]byte, 32)
	h, hello, err := initiate(key, "quantum")
	if err != nil {
		t.Fatal(err)
	}
	_, reply, err := respond(key, "quantum", hello)
	if err != nil {
		t.Fatal(err)
	}
	c, err := h.finish(reply)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{32 << 10, StreamCopySize} {
		var packets [][]byte
		for i := range 8 {
			f := frame{kind: frameData, stream: 131071, offset: ^uint64(0) - uint64(size*(8-i)), data: make([]byte, size)}
			plain, err := f.encode()
			if err != nil {
				t.Fatal(err)
			}
			b, _, err := c.seal(plain)
			if err != nil {
				t.Fatal(err)
			}
			packets = append(packets, b)
		}
		n := len(packMail(packets))
		t.Logf("read %d x 8, authenticated bundle %d, capacity %d", size, n, maxMailPlain)
		if size == StreamCopySize {
			last := len(packets[7])
			if waitForBulkFill(n, last, maxMailPlain) || !waitForBulkFill(n-last-4, last, maxMailPlain) {
				t.Fatal("only the unfilled batch should wait", n, last)
			}
		}
		if (size == StreamCopySize) != (n <= maxMailPlain) {
			t.Fatal(n)
		}
	}
}

func TestHomeLateDispatchPreservesQuantum(t *testing.T) {
	for _, rate := range []float64{16e6, 24e6, 32e6} {
		var p bulkPacer
		now := time.Unix(500, 0)
		for range 200 {
			count := 0
			for p.ready(StreamCopySize+59, rate, now) {
				p.admitted(StreamCopySize + 59)
				count++
				if count > 8 {
					t.Fatalf("rate %.0f: late dispatch spilled a partial second envelope", rate)
				}
			}
			now = now.Add(5 * time.Millisecond)
		}
	}
}
