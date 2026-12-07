package mailstream

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestRC11OrdinaryHedgeRateLimitDoesNotStarveContinuousInteractive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		id := SessionID{1}
		l := &IMAPLink{ctx: ctx, attached: id}
		for _, name := range []string{"first", "second"} {
			a := &mailAccountState{link: l, config: MailAccount{ID: name}, id: id, ready: true, fast: make(chan mailWork, 8), interactive: make(chan mailWork, 8), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
			l.accounts = append(l.accounts, a)
		}
		for i := 0; i < 11; i++ {
			if err := l.SendInteractive(ctx, header(sealed, id, uint64(i+1))); err != nil {
				t.Fatal(err)
			}
			copies := 0
			for _, a := range l.accounts {
				if len(a.interactive) > 1 {
					t.Fatal("same-account hedge")
				}
				if len(a.interactive) == 1 {
					<-a.interactive
					copies++
					a.controlQueued = 0
					a.queuedBytes = 0
				}
			}
			want := 1
			if i%4 == 0 {
				want = 2
			}
			if copies != want {
				t.Fatalf("packet %d: copies %d, want %d", i, copies, want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
}
