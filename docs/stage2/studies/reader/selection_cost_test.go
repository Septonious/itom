package imap

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/qualification"
)

// Delay only reader commands. Both modes use the same read-only connection,
// exact UID verification, body size and folder. Unknown UIDNEXT forces the
// bounded SEARCH used by the earlier reader. This is operation cost only.
type commandDelay struct {
	imapserver.Session
	delay time.Duration
}

func (s commandDelay) Select(name string, o *protocol.SelectOptions) (*protocol.SelectData, error) {
	time.Sleep(s.delay)
	return s.Session.Select(name, o)
}

func (s commandDelay) Search(k imapserver.NumKind, c *protocol.SearchCriteria, o *protocol.SearchOptions) (*protocol.SearchData, error) {
	time.Sleep(s.delay)
	return s.Session.Search(k, c, o)
}

func (s commandDelay) Fetch(w *imapserver.FetchWriter, n protocol.NumSet, o *protocol.FetchOptions) error {
	time.Sleep(s.delay)
	return s.Session.Fetch(w, n, o)
}

func TestSelectionCost(t *testing.T) {
	for _, delay := range []time.Duration{0, 6 * time.Millisecond, 30 * time.Millisecond} {
		t.Run(fmt.Sprint(delay), func(t *testing.T) {
			var cmds readCommands
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
				return selectedInventory{commandDelay{s, delay}, &cmds, nil}
			})
			cfg.MaxMessageBytes = 128 << 10
			writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
			slot := fixtureSlot(t, reader)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cursor := Reference{slot.Folder, slot.Validity, 0}
			const n = 20
			var series [2][]time.Duration
			var late [2]int
			for i := range n {
				text := fixtureText(i, pairBulk)
				ref, err := writer.Append(ctx, slot.Folder, text)
				if err != nil {
					t.Fatal(err)
				}
				for j := range 2 {
					mode := (i + j) % 2
					start := time.Now()
					var got Reference
					var body []byte
					if mode == 0 {
						err = reader.operate(ctx, func() error {
							sel, err := reader.selectGeneration(cursor)
							if err != nil {
								return err
							}
							sel.UIDNext = 0
							uid, err := reader.nextUID(sel, cursor.UID)
							if err != nil {
								return err
							}
							if uid == 0 {
								return ErrNoMessage
							}
							body, err = reader.fetchSelected(uid)
							got = Reference{cursor.Mailbox, cursor.Validity, uid}
							return err
						})
					} else {
						got, body, err = reader.ReadNext(ctx, cursor)
					}
					if err != nil || got != ref || !bytes.Equal(body, text) {
						t.Fatal("mismatch", i, j, err)
					}
					took := time.Since(start)
					if took > 200*time.Millisecond {
						late[mode]++
					}
					series[mode] = append(series[mode], took)
					t.Logf("READ delay_ms=%d index=%d mode=%d elapsed_ns=%d", delay/time.Millisecond, i, mode, took)
				}
				cursor = ref
			}
			if cmds.selects.Load() != 2*n || cmds.fetches.Load() != 2*n || cmds.searches.Load() != n {
				t.Fatal("unexpected command mix", cmds.selects.Load(), cmds.searches.Load(), cmds.fetches.Load())
			}
			for i, v := range series {
				dist, err := qualification.RTT(v)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("COST delay=%v mode=%d payload=%d attempts=%d lost=0 late=%d distribution=%+v", delay, i, pairBulk, n, late[i], dist)
			}
		})
	}
}
