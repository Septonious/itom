package mailstream

import (
	"bytes"
	"testing"
)

// Field at 20:22:26.867 UTC: sixteen new opens, ~245 kbps aggregate
// payload, no outstanding bulk. The independent publisher must be able to
// collapse waiting small records into physical messages, not just ACKs.
func TestRC4BurstOrdinaryInteractiveBatch(t *testing.T) {
	for _, streams := range []int{16, 21} {
		q := make(chan mailWork, 32)
		target := &mailPipe{}
		for i := 0; i < streams; i++ {
			q <- mailWork{target: target, control: true, body: header(sealed, SessionID{1}, uint64(i+1)), charge: 512}
		}
		var packets, messages, charges int
		for len(q) > 0 {
			batch, carry := collectInteractiveBatch(<-q, q)
			if carry != nil || len(batch) > 8 {
				t.Fatal("unexpected carry or unbounded batch")
			}
			bodies := make([][]byte, len(batch))
			for i, w := range batch {
				bodies[i] = w.body
				charges += w.charge
			}
			decoded, err := decodeMail(encodeMail(packMail(bodies)))
			if err != nil || len(decoded) != len(batch) {
				t.Fatalf("physical bundle: %v", err)
			}
			for i, w := range decoded {
				if !bytes.Equal(w, bodies[i]) {
					t.Fatal("changed authenticated ciphertext")
				}
			}
			messages++
			packets += len(batch)
		}
		if packets != streams || charges != 512*streams || messages != (streams+7)/8 {
			t.Fatalf("packets=%d charges=%d messages=%d", packets, charges, messages)
		}
	}
}
func TestRC4BurstBoundaryAndIsolated(t *testing.T) {
	target := &mailPipe{}
	first := mailWork{target: target, control: true, body: header(sealed, SessionID{1}, 1)}
	q := make(chan mailWork, 4)
	b, c := collectInteractiveBatch(first, q)
	if len(b) != 1 || c != nil {
		t.Fatal("isolated record held or changed")
	}
	for _, next := range []mailWork{
		{target: &mailPipe{}, body: first.body},
		{target: target, body: header(sealed, SessionID{2}, 2)},
		{target: target, body: first.body, recovery: true},
	} {
		q <- next
		b, c = collectInteractiveBatch(first, q)
		if len(b) != 1 || c == nil || c.target != next.target || !bytes.Equal(c.body, next.body) {
			t.Fatal("lost FIFO boundary")
		}
	}
}

func TestRC4MixedFeedbackSharesPhysicalMessage(t *testing.T) {
	target := &mailPipe{}
	first := mailWork{target: target, control: true, body: header(sealed, SessionID{1}, 1)}
	q := make(chan mailWork, 8)
	for i := 2; i <= 8; i++ {
		q <- mailWork{target: target, control: true, feedback: i%2 == 0, body: header(sealed, SessionID{1}, uint64(i))}
	}
	b, c := collectInteractiveBatch(first, q)
	if c != nil || len(b) != 8 {
		t.Fatal("mixed feedback split or lost")
	}
	for i, w := range b {
		if !bytes.Equal(w.body, header(sealed, SessionID{1}, uint64(i+1))) {
			t.Fatal("reordered ciphertext")
		}
	}
}
