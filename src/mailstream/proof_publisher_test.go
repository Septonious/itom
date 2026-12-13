package mailstream

import (
	"context"
	"errors"
	"testing"
)

func TestCommittedProofUsesOneControlOwner(t *testing.T) {
	ctx := context.Background()
	id := SessionID{42}
	for _, tc := range []struct {
		name            string
		sequence        uint64
		changing, owned bool
	}{
		{"proof", 9, false, true}, {"grant transition", 9, true, false}, {"bootstrap", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := &IMAPLink{ctx: ctx, client: true, attached: id, grantSession: id, peerSession: id, grantChanging: tc.changing, grant: map[string]bool{"a": true}, peers: map[string]bool{"a": true}}
			l.adaptiveAccounts.Store(true)
			p := &mailPipe{interactiveTags: make(chan struct{}, 2)}
			a := &mailAccountState{link: l, ready: true, id: id, controlWriter: p, fast: make(chan mailWork, 32), interactive: make(chan mailWork, 16)}
			a.config.ID = "a"
			l.accounts = []*mailAccountState{a}
			a.maintenance.initialMessages = controlMessageLimit + controlRecoveryMessages - 1
			a.maintenance.initialOut = uidWatermark{77, 5000}
			wire := header(sealed, id, tc.sequence)
			a.reclaiming.Store(true)
			if err := l.SendHousekeeping(ctx, wire); !errors.Is(err, ErrCapacity) {
				t.Fatal("collection exclusion", err)
			}
			a.reclaiming.Store(false)
			if err := l.SendHousekeeping(ctx, wire); err != nil {
				t.Fatal(err)
			}
			var w mailWork
			if tc.owned || rc35RecoveryPublisherEnabled {
				if len(a.fast) != 0 || len(a.interactive) != 1 {
					t.Fatal("wrong owner")
				}
				w = <-a.interactive
				if w.target != p {
					t.Fatal("wrong pipe")
				}
			} else {
				if len(a.fast) != 1 || len(a.interactive) != 0 {
					t.Fatal("bootstrap ownership changed")
				}
				w = <-a.fast
			}
			if !w.recovery || !w.control || a.controlQueued != 1 || a.queuedBytes != w.charge {
				t.Fatal("unreserved proof")
			}
			if err := l.SendHousekeeping(ctx, wire); !errors.Is(err, ErrCapacity) {
				t.Fatal("recovery reserve", err)
			}
		})
	}
}
