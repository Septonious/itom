package mailstream

import (
	"testing"
)

func TestRC5UrgentCoalescingPreservesGenerationOrder(t *testing.T) {
	p, successor := &mailPipe{}, &mailPipe{}
	id, other := SessionID{1}, SessionID{2}
	work := func(p *mailPipe, id SessionID, seq uint64) mailWork {
		return mailWork{target: p, body: header(sealed, id, seq)}
	}
	first := work(p, id, 1)
	q := make(chan mailWork, 8)
	q <- work(p, id, 2)
	q <- work(successor, id, 3)
	q <- work(successor, id, 4)
	q <- work(successor, other, 5)
	q <- work(successor, other, 6)
	batch, carry := collectReadyInteractive(first, q)
	if len(batch) != 2 || carry == nil || carry.target != successor || len(q) != 3 {
		t.Fatal("writer boundary or order lost", len(batch), carry, len(q))
	}
	batch, carry = collectReadyInteractive(*carry, q)
	if len(batch) != 2 || carry == nil || len(q) != 1 {
		t.Fatal("session boundary or order lost")
	}
	batch, carry = collectReadyInteractive(*carry, q)
	if len(batch) != 2 || carry != nil || len(q) != 0 {
		t.Fatal("remaining work lost")
	}
	batch, carry = collectReadyInteractive(first, q)
	if len(batch) != 1 || carry != nil {
		t.Fatal("empty queue must publish immediately")
	}
}

func TestRC5UrgentCoalescingBound(t *testing.T) {
	id := SessionID{1}
	p := &mailPipe{}
	q := make(chan mailWork, 32)
	for i := 1; i <= 32; i++ {
		q <- mailWork{target: p, body: header(sealed, id, uint64(i))}
	}
	batch, carry := collectReadyInteractive(<-q, q)
	if len(batch) != 16 || carry != nil || len(q) != 16 {
		t.Fatal("unbounded urgent batch", len(batch), len(q))
	}
}
