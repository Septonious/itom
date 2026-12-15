package mailstream

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/flynn/noise"
)

func measuredBatchWindow(now time.Time) deliveryWindow {
	return deliveryWindow{
		adaptive: true, last: now, rate: 16e6, limit: 6 << 20,
		base: 170 * time.Millisecond, saturatedBase: 250 * time.Millisecond,
		controlBase: 145 * time.Millisecond, controlAt: now, controlRTT: 185 * time.Millisecond,
		bulkSampleAt: now, bulkRTT: 325 * time.Millisecond,
	}
}

func TestAdaptiveBatchSafety(t *testing.T) {
	now := time.Unix(42, 0)
	for _, tc := range []struct {
		name   string
		change func(*deliveryWindow)
	}{
		{"cold", func(w *deliveryWindow) { w.newBulkEpoch = true }},
		{"unmeasured", func(w *deliveryWindow) { w.rate = 0 }},
		{"slow", func(w *deliveryWindow) { w.rate = 7_999_999 }},
		{"no control", func(w *deliveryWindow) { w.controlRTT = 0 }},
		{"control expired", func(w *deliveryWindow) { w.controlAt = now.Add(-751 * time.Millisecond) }},
		{"future", func(w *deliveryWindow) { w.bulkSampleAt = now.Add(time.Nanosecond) }},
		{"data expired", func(w *deliveryWindow) { w.bulkSampleAt = now.Add(-751 * time.Millisecond) }},
		{"long round", func(w *deliveryWindow) { w.saturatedBase = 301 * time.Millisecond }},
		{"data delay", func(w *deliveryWindow) { w.bulkRTT = 401 * time.Millisecond }},
		{"control delay", func(w *deliveryWindow) { w.controlRTT = 271 * time.Millisecond }},
		{"queue guard", func(w *deliveryWindow) { w.queueGuardUntil = now.Add(time.Millisecond) }},
		{"control guard", func(w *deliveryWindow) { w.controlSlowUntil = now.Add(time.Millisecond) }},
		{"fixed", func(w *deliveryWindow) { w.adaptive = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := measuredBatchWindow(now)
			tc.change(&w)
			if wide, _ := w.pacedPublication(StreamCopySize, true, now); wide {
				t.Fatal("unexpected expanded batch")
			}
		})
	}
	w := measuredBatchWindow(now)
	if wide, _ := w.pacedPublication(StreamCopySize, false, now); wide {
		t.Fatal("promoted retry")
	}
	if w.canExpandBatch(now, 9_999_999) {
		t.Fatal("low pace")
	}
	w = measuredBatchWindow(now)
	if wide, ready := w.pacedPublication(StreamCopySize, true, now); !ready || wide != (maxBulkMailPlain > maxMailPlain) {
		t.Fatal("measured turn", wide, ready)
	}
	if n, k := (mailWork{expanded: true, control: true}).batchLimits(); n != maxMailPlain || k != 16 {
		t.Fatal("control limits changed")
	}
}

// Use real frames, Noise, the fractional pacer and the bounded DATA
// decoder. Hold the byte count, clock and 32 MiB segment capacity fixed.
func TestAdaptiveBatchPublicationCost(t *testing.T) {
	key := make([]byte, 32)
	h, msg, err := initiate(key, "batch")
	if err != nil {
		t.Fatal(err)
	}
	peer, reply, err := respond(key, "batch", msg)
	if err != nil {
		t.Fatal(err)
	}
	sender, err := h.finish(reply)
	if err != nil {
		t.Fatal(err)
	}
	const total = 256
	for _, fresh := range []bool{false, true} {
		now := time.Unix(10, 0)
		w := measuredBatchWindow(now)
		flight, rate := w.allowanceAt(now), w.pacingRate(now)
		records, calls := 0, 0
		for records < total {
			var packets [][]byte
			var plains [][]byte
			var m mailWork
			for records < total {
				plain, e := (frame{kind: frameData, stream: 1, offset: uint64(records * StreamCopySize), data: bytes.Repeat([]byte{byte(records)}, StreamCopySize)}).encode()
				if e != nil {
					t.Fatal(e)
				}
				wire, _, e := sender.seal(plain)
				if e != nil {
					t.Fatal(e)
				}
				wide, ready := w.pacedPublication(len(wire), fresh, now)
				if !ready {
					break
				}
				w.pacer.admitted(len(wire))
				m.expanded = wide
				packets = append(packets, wire)
				plains = append(plains, plain)
				records++
			}
			if len(packets) == 0 {
				now = now.Add(5 * time.Millisecond)
				if now.Sub(w.last) > time.Second {
					t.Fatal("pacer stalled")
				}
				continue
			}
			plainLimit, packetLimit := m.batchLimits()
			if n := len(packets); n != plainLimit/(32<<10) {
				t.Fatalf("fragmented turn, %d records for %d", n, plainLimit)
			}
			raw := encodeMail(packMail(packets))
			decoded, e := decodeMailLimit(raw, plainLimit, packetLimit)
			if e != nil || len(decoded) != len(packets) {
				t.Fatal("DATA decode", e)
			}
			if m.expanded {
				if _, e := decodeMail(raw); e == nil {
					t.Fatal("CONTROL accepted DATA")
				}
			}
			for i, x := range decoded {
				plain, _, e := peer.open(x)
				if e != nil || !bytes.Equal(plain, plains[i]) {
					t.Fatal("changed frame", i, e)
				}
			}
			calls++
			now = now.Add(5 * time.Millisecond)
			if w.allowanceAt(now) != flight || w.pacingRate(now) != rate {
				t.Fatal("changed flight or rate")
			}
		}
		limit := maxMailPlain
		if fresh {
			limit = maxBulkMailPlain
		}
		if calls != total*(32<<10)/limit {
			t.Fatalf("publications %d", calls)
		}
		t.Logf("%d application bytes in %d authenticated publications at %.0f B/s", records*StreamCopySize, calls, rate)
	}
}

// A legacy peer must fail before either endpoint assumes a segment size.
func TestAdaptiveBatchRequiresMatchedGeometry(t *testing.T) {
	if bulkProfilePrologue == "" {
		t.Skip("legacy profile")
	}
	key := make([]byte, 32)
	id := SessionID{10}
	state, err := noise.NewHandshakeState(noise.Config{
		CipherSuite: noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashSHA256),
		Pattern:     noise.HandshakeNN, Initiator: true, PresharedKey: key, PresharedKeyPlacement: 0,
		Prologue: append([]byte("ITOM-mailstream-v4\x00batch\x00"), id[:]...),
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _, _, err := state.WriteMessage(header(hello, id, 0), []byte("client"))
	if err != nil {
		t.Fatal(err)
	}
	if c, _, e := respond(key, "batch", b); !errors.Is(e, ErrAuth) || c != nil {
		t.Fatalf("mixed profiles %v", e)
	}
}

func TestAdaptiveBatchAdmission(t *testing.T) {
	id := SessionID{4}
	grant := map[string]bool{"a": true, "b": true}
	l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, peers: grant, grant: grant}
	l.adaptiveAccounts.Store(true)
	for _, name := range []string{"a", "b"} {
		a := &mailAccountState{link: l, id: id, ready: true, writer: &mailPipe{}, bulk: make(chan mailWork, 4)}
		a.config.ID = name
		l.accounts = append(l.accounts, a)
	}
	for _, body := range [][]byte{header(sealed, SessionID{5}, 1), header(sealed, id, 0)} {
		if _, err := l.enqueueMail(t.Context(), body, nil, false, mailWork{expanded: true}); !errors.Is(err, ErrProtocol) {
			t.Fatalf("admitted a stale generation or handshake, got %v", err)
		}
	}
	l.lastBulk.Store(time.Now().UnixNano())
	for i, expanded := range []bool{false, true, true, false} {
		body := header(sealed, id, uint64(i+1))
		account, err := l.enqueueMail(t.Context(), body, nil, false, mailWork{expanded: expanded})
		if err != nil {
			t.Fatal(err)
		}
		want := l.accounts[[]int{0, 1, 1, 0}[i]]
		if account != want || len(want.bulk) != 1 {
			t.Fatalf("wrong writer at transition %d", i)
		}
		if w := <-want.bulk; w.expanded != expanded || w.control || !bytes.Equal(w.body, body) {
			t.Fatalf("changed queued work at transition %d", i)
		}
	}
}
