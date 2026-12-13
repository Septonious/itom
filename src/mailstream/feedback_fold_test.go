package mailstream

import "testing"

func TestFoldFeedbackFIFOAndCharge(t *testing.T) {
	p, next := &mailPipe{}, &mailPipe{}
	work := func(seq uint64) mailWork {
		return mailWork{body: header(sealed, SessionID{1}, seq), target: p, feedback: seq > 1, charge: int(seq) + 20}
	}
	a := &mailAccountState{}
	urgent := []mailWork{work(1)}
	pending := []mailWork{work(2), work(3), work(4), work(5)}
	pending[2].target = next
	for _, w := range append(urgent, pending...) {
		a.controlQueued++
		a.queuedBytes += w.charge
	}
	batch, rest := foldFeedback(urgent, pending)
	if len(batch) != 3 || len(rest) != 2 || rest[0].target != next {
		t.Fatal("crossed writer boundary")
	}
	for i, w := range append(batch, rest...) {
		_, _, seq, err := parseHeader(w.body)
		if err != nil || seq != uint64(i+1) {
			t.Fatalf("reordered %d", i)
		}
		a.dropInteractive(w)
	}
	if a.controlQueued != 0 || a.queuedBytes != 0 {
		t.Fatal("cancel leaked charge")
	}
}

func TestFoldFeedbackRespectsBounds(t *testing.T) {
	p := &mailPipe{}
	w := mailWork{body: header(sealed, SessionID{1}, 1), target: p}
	f := mailWork{body: header(sealed, SessionID{1}, 2), target: p, feedback: true}
	for _, bad := range []mailWork{w, {target: p, feedback: true}, {body: header(sealed, SessionID{2}, 2), target: p, feedback: true}, {body: append(header(sealed, SessionID{1}, 2), make([]byte, 4096)...), target: p, feedback: true}} {
		b, r := foldFeedback([]mailWork{w}, []mailWork{bad, f})
		if len(b) != 1 || len(r) != 2 {
			t.Fatal("skipped incompatible head")
		}
	}
	var pending []mailWork
	for range 17 {
		pending = append(pending, f)
	}
	b, r := foldFeedback([]mailWork{w}, pending)
	if len(b) != 16 || len(r) != 2 {
		t.Fatal("record bound")
	}
	w.body = append(w.body, make([]byte, maxMailPlain-len(w.body)-10)...)
	b, r = foldFeedback([]mailWork{w}, pending)
	if len(b) != 1 || len(r) != 17 {
		t.Fatal("byte bound")
	}
}
