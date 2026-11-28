package mailstream

import (
	"context"
	"testing"
	"time"
)

// The RC4 field capture showed 283ms heartbeat RTT with only 3.64Mbps
// aggregate payload and one last-observed tag wait of 2.32 seconds. Test the
// concrete routing condition independently of the timing correlation: a busy
// reserved partition must not force an isolated request behind occupied tags
// when another granted account can publish immediately.
func rc5LaneFixture() *IMAPLink {
	id := SessionID{1}
	l := &IMAPLink{ctx: context.Background(), attached: id}
	for i := 0; i < 8; i++ {
		a := &mailAccountState{link: l, id: id, ready: true, config: MailAccount{ID: string(rune('a' + i))}, fast: make(chan mailWork, 16), interactive: make(chan mailWork, 16), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
		a.observeControlPublication(60 * time.Millisecond)
		l.accounts = append(l.accounts, a)
	}
	return l
}
func TestRC5ResponsiveUsesFreeGrantedWriter(t *testing.T) {
	l := rc5LaneFixture()
	for _, a := range l.accounts[:3] {
		a.controlWriter.interactiveTags <- struct{}{}
		a.controlWriter.interactiveTags <- struct{}{}
	}
	if err := l.SendResponsive(l.ctx, header(sealed, l.attached, 1)); err != nil {
		t.Fatal(err)
	}
	for i, a := range l.accounts[:3] {
		if len(a.interactive) > 0 {
			t.Fatalf("responsive request queued behind occupied reserved writer %d", i)
		}
	}
	n := 0
	for _, a := range l.accounts[3:] {
		n += len(a.interactive)
	}
	if n < 1 {
		t.Fatal("free ordinary writers ignored")
	}
}
func TestRC5ResponsiveDoesNotHedgeEveryEstablishedRecord(t *testing.T) {
	l := rc5LaneFixture()
	// Immediate consecutive records must not triple publication pressure.
	if err := l.SendResponsive(l.ctx, header(sealed, l.attached, 1)); err != nil {
		t.Fatal(err)
	}
	// Model the first batch completing immediately, leaving all tags free.
	// The time-based hedge budget must still limit a burst.
	for _, a := range l.accounts {
		for len(a.interactive) > 0 {
			w := <-a.interactive
			a.controlQueued--
			a.queuedBytes -= w.charge
		}
	}
	if err := l.SendResponsive(l.ctx, header(sealed, l.attached, 2)); err != nil {
		t.Fatal(err)
	}
	copies := 0
	for _, a := range l.accounts {
		for len(a.interactive) > 0 {
			w := <-a.interactive
			_, _, seq, e := parseHeader(w.body)
			if e != nil {
				t.Fatal(e)
			}
			if seq == 2 {
				copies++
			}
		}
	}
	if copies != 1 {
		t.Fatalf("second responsive packet copied %d times, want one", copies)
	}
}
