package imap

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"itom.local/engine/carrier/imap/retention"
)

// The script owns the peer end of a pipe. Deliberately leave holes in UIDs
// and put the UID after the literal. EXISTS is a hint, never a message ID.
func discoveryScript(peer net.Conn, mode string) error {
	in := bufio.NewReader(peer)
	if _, err := io.WriteString(peer, "* PREAUTH [CAPABILITY IMAP4rev1 IDLE] fixture\r\n"); err != nil {
		return err
	}
	exchange := func(want, reply string) error {
		line, err := in.ReadString('\n')
		if err != nil {
			return err
		}
		tag, cmd, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || (cmd != want && !strings.HasPrefix(cmd, want+" ")) {
			return fmt.Errorf("expected %s, got %q", want, line)
		}
		if _, err = io.WriteString(peer, reply); err != nil {
			return err
		}
		if want == "IDLE" {
			done, err := in.ReadString('\n')
			if err != nil || done != "DONE\r\n" {
				return fmt.Errorf("expected DONE, got %q (%v)", done, err)
			}
		}
		_, err = fmt.Fprintf(peer, "%s OK done\r\n", tag)
		return err
	}
	selectBox := func(n int) error {
		return exchange("EXAMINE", fmt.Sprintf("* %d EXISTS\r\n* OK [UIDVALIDITY 42] valid\r\n", n))
	}
	if err := selectBox(1); err != nil {
		return err
	}
	hint := ""
	switch mode {
	case "during-fetch":
		hint = "* 2 EXISTS\r\n"
	case "coalesced":
		hint = "* 2 EXISTS\r\n* 3 EXISTS\r\n"
	}
	if err := exchange("UID FETCH 1", "* 1 FETCH (BODY[]<0> {3}\r\nabc RFC822.SIZE 3 UID 1)\r\n"+hint); err != nil {
		return err
	}
	if mode == "before-idle-ack" {
		if err := exchange("IDLE", "* 2 EXISTS\r\n+ idling\r\n"); err != nil {
			return err
		}
	}
	inventory := "* SEARCH 1 7\r\n"
	uids := []int{7}
	if mode == "coalesced" {
		inventory = "* SEARCH 1 7 9\r\n"
		uids = append(uids, 9)
	}
	for i, uid := range uids {
		if err := selectBox(len(uids) + 1); err != nil {
			return err
		}
		if err := exchange("UID SEARCH", inventory); err != nil {
			return err
		}
		if err := selectBox(len(uids) + 1); err != nil {
			return err
		}
		if err := exchange(fmt.Sprintf("UID FETCH %d", uid), fmt.Sprintf("* %d FETCH (BODY[]<0> {3}\r\nv%02d RFC822.SIZE 3 UID %d)\r\n", i+2, uid, uid)); err != nil {
			return err
		}
	}
	return nil
}

// Test a one-slot notification latch on the pinned decoder. The missing
// notification case explicitly supplies one independent final inventory check.
func TestDiscoveryNotifications(t *testing.T) {
	for _, tc := range []struct {
		name   string
		events int
	}{
		{"during-fetch", 1}, {"before-idle-ack", 1}, {"coalesced", 2}, {"missing-tail", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := net.Pipe()
			_ = b.SetDeadline(time.Now().Add(4 * time.Second))
			done := make(chan error, 1)
			go func() { done <- discoveryScript(b, tc.name) }()
			defer func() {
				a.Close()
				b.Close()
				if err := <-done; err != nil {
					t.Error(err)
				}
			}()
			wake := make(chan struct{}, 1)
			var events atomic.Int32
			client := imapclient.New(a, &imapclient.Options{UnilateralDataHandler: &imapclient.UnilateralDataHandler{
				Mailbox: func(update *imapclient.UnilateralDataMailbox) {
					if update.NumMessages != nil {
						events.Add(1)
						select {
						case wake <- struct{}{}:
						default:
						}
					}
				},
			}})
			m, err := New(a, client, 128, 2*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			slot := retention.Slot{Folder: "fixture-retention", Validity: 42}
			data, err := m.Read(ctx, Reference{slot.Folder, slot.Validity, 1})
			if err != nil || string(data) != "abc" {
				t.Fatal("first read", err)
			}
			if tc.name == "before-idle-ack" {
				idle, err := client.Idle()
				if err != nil {
					t.Fatal(err)
				}
				if err = idle.Close(); err != nil {
					t.Fatal(err)
				}
				if err = idle.Wait(); err != nil {
					t.Fatal(err)
				}
			}
			if int(events.Load()) != tc.events || len(wake) != min(tc.events, 1) {
				t.Fatalf("events %d, wakeups %d", events.Load(), len(wake))
			}
			if tc.events > 0 {
				<-wake
			}
			previous := protocol.UID(1)
			for i := 0; i < max(tc.events, 1); i++ {
				ref, body, queries, err := discoverText(ctx, m, slot, previous)
				if err != nil || queries != 1 || int(ref.UID) != 7+2*i || string(body) != fmt.Sprintf("v%02d", ref.UID) {
					t.Fatalf("recheck %d, ref %+v, body %q, err %v", i, ref, body, err)
				}
				previous = ref.UID
			}
			if len(wake) != 0 {
				t.Fatal("unexpected second wakeup")
			}
		})
	}
}
