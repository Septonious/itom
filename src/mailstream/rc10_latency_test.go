package mailstream

import (
	"bytes"
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestRC10StrictIdleDoesNotQueueBehindFeedbackOrOutstandingTag(t *testing.T) {
	ctx := context.Background()
	id := SessionID{1}
	l := &IMAPLink{ctx: ctx, attached: id}
	for _, name := range []string{"first", "second", "third"} {
		a := &mailAccountState{link: l, config: MailAccount{ID: name}, id: id, ready: true,
			fast: make(chan mailWork, 8), interactive: make(chan mailWork, 8), feedbackQueue: make(chan mailWork, 8), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
		l.accounts = append(l.accounts, a)
	}
	// Feedback already accepted but held by the sole publisher is invisible
	// to len(interactive). Likewise a single tag may still be executing.
	l.accounts[0].controlQueued = 1
	l.accounts[1].controlWriter.interactiveTags <- struct{}{}
	got, err := l.send(ctx, header(sealed, id, 1), true, nil)
	if err != nil || got != l.accounts[2] {
		t.Fatalf("strict idle route: %v", err)
	}
	// Preserve fallback when the entire pool is occupied.
	got, err = l.send(ctx, header(sealed, id, 2), true, nil)
	if err != nil || got == nil {
		t.Fatalf("fallback: %v", err)
	}
}

func TestRC10ThirdCopyOnlyOnDistinctIdleFastGrantedPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		id := SessionID{1}
		l := &IMAPLink{ctx: ctx, attached: id, grantSession: id, grant: map[string]bool{"a": true, "b": true, "c": true, "d": true}}
		for _, name := range []string{"a", "b", "c", "d", "spare"} {
			reader := &mailPipe{}
			reader.latency.Store(int64(7 * time.Millisecond))
			reader.latencyAt.Store(time.Now().UnixNano())
			a := &mailAccountState{link: l, config: MailAccount{ID: name}, id: id, ready: true, control: reader,
				fast: make(chan mailWork, 8), interactive: make(chan mailWork, 8), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
			l.accounts = append(l.accounts, a)
		}
		send := func(seq uint64, want int) {
			t.Helper()
			wire := header(sealed, id, seq)
			if err := l.SendInteractive(ctx, wire); err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, a := range l.accounts {
				if len(a.interactive) > 1 {
					t.Fatal("same-account duplication")
				}
				if len(a.interactive) == 1 {
					if !l.grant[a.config.ID] {
						t.Fatal("unallocated extra copy")
					}
					if w := <-a.interactive; !bytes.Equal(w.body, wire) {
						t.Fatal("ciphertext mutated")
					}
					a.controlQueued = 0
					a.queuedBytes = 0
					n++
				}
			}
			if n != want {
				t.Fatalf("copies=%d want=%d", n, want)
			}
		}
		send(1, 3)
		send(2, 1) // same short burst, no hedge storm
		time.Sleep(55 * time.Millisecond)
		l.lastInteractive.Store(time.Now().UnixNano()) // unrelated recent interactive work
		send(5, 2)                                     // one optional strict-idle path despite other active streams
		send(6, 1)                                     // bounded independently from the ordinary hedge
		time.Sleep(110 * time.Millisecond)
		for _, a := range l.accounts {
			a.control.latency.Store(int64(90 * time.Millisecond))
			a.control.latencyAt.Store(time.Now().UnixNano())
		}
		send(3, 2) // no extra copy on slow paths
		time.Sleep(110 * time.Millisecond)
		for _, a := range l.accounts {
			a.control.latency.Store(int64(7 * time.Millisecond))
			a.control.latencyAt.Store(time.Now().Add(-6 * time.Second).UnixNano())
		}
		send(4, 2) // stale measurement is not a fast path
	})
}

func TestRC10TinyDuplicateReceiptSuppressionExpiresBeforeRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		psk := bytes.Repeat([]byte{9}, 32)
		h, hello, err := initiate(psk, "rc10-receipt")
		if err != nil {
			t.Fatal(err)
		}
		srv, reply, err := respond(psk, "rc10-receipt", hello)
		if err != nil {
			t.Fatal(err)
		}
		cli, err := h.finish(reply)
		if err != nil {
			t.Fatal(err)
		}
		// Sequence zero belongs to the handshake; skip it in the fixture.
		if _, _, err = cli.seal([]byte{1}); err != nil {
			t.Fatal(err)
		}
		s := &Session{ctx: ctx, cancel: cancel, cipher: srv, input: make(chan []byte, 8), receipts: make(chan receiptRequest, 8), streams: map[uint32]*Stream{}, closedStreams: map[uint32]*terminalStream{}, changed: make(chan struct{}), wake: make(chan struct{}, 1)}
		s.streams[1] = newStream(s, 1)
		body, err := (frame{kind: frameData, stream: 1, data: []byte("tiny")}).encode()
		if err != nil {
			t.Fatal(err)
		}
		wire, seq, err := cli.seal(body)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); s.receiveLoop() }()
		defer func() { cancel(); <-done }()
		s.input <- wire
		synctest.Wait()
		if len(s.receipts) != 1 || (<-s.receipts).sequence != seq {
			t.Fatal("missing original receipt")
		}
		s.input <- wire
		synctest.Wait()
		if len(s.receipts) != 0 {
			t.Fatal("immediate duplicate receipt")
		}
		time.Sleep(251 * time.Millisecond)
		s.input <- wire
		synctest.Wait()
		if len(s.receipts) != 1 || (<-s.receipts).sequence != seq {
			t.Fatal("later retry not acknowledged")
		}
		if s.receiveBuffered.Load() != 4 {
			t.Fatal("duplicate application bytes")
		}
	})
}
