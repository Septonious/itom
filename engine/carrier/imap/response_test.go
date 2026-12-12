package imap

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// A pipe-only test double for the client boundary, with no external target.
// This verifies that inconsistent response fields cannot be accepted as data.
func TestMailboxFetchResponseShape(t *testing.T) {
	cases := []struct {
		name, reply string
		valid       bool
	}{
		{"normal", "UID 1 RFC822.SIZE 3 BODY[]<0> {3}\r\nabc", true},
		{"body first", "BODY[]<0> {3}\r\nabc RFC822.SIZE 3 UID 1", true},
		{"duplicate UID", "UID 1 UID 1 RFC822.SIZE 3 BODY[]<0> {3}\r\nabc", false},
		{"duplicate size", "UID 1 RFC822.SIZE 3 RFC822.SIZE 3 BODY[]<0> {3}\r\nabc", false},
		{"wrong origin", "UID 1 RFC822.SIZE 3 BODY[]<1> {3}\r\nabc", false},
		{"wrong section", "UID 1 RFC822.SIZE 3 BODY[TEXT]<0> {3}\r\nabc", false},
		{"wrong size", "UID 1 RFC822.SIZE 4 BODY[]<0> {3}\r\nabc", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b := net.Pipe()
			defer b.Close()
			_ = b.SetDeadline(time.Now().Add(2 * time.Second))
			done := make(chan struct{})
			go func() {
				defer close(done)
				r := bufio.NewReader(b)
				if _, e := io.WriteString(b, "* PREAUTH [CAPABILITY IMAP4rev1] local fixture\r\n"); e != nil {
					return
				}
				line, e := r.ReadString('\n')
				if e != nil {
					return
				}
				p := strings.Fields(line)
				if len(p) < 2 || p[1] != "EXAMINE" {
					return
				}
				if _, e = fmt.Fprintf(b, "* 1 EXISTS\r\n* OK [UIDVALIDITY 42] valid\r\n%s OK [READ-ONLY] selected\r\n", p[0]); e != nil {
					return
				}
				line, e = r.ReadString('\n')
				if e != nil {
					return
				}
				p = strings.Fields(line)
				if len(p) < 3 || p[1] != "UID" || p[2] != "FETCH" {
					return
				}
				_, _ = fmt.Fprintf(b, "* 1 FETCH (%s)\r\n%s OK fetched\r\n", c.reply, p[0])
			}()
			client := imapclient.New(a, nil)
			m, e := New(a, client, 128, time.Second)
			if e != nil {
				t.Fatal(e)
			}
			defer m.Close()
			got, e := m.Read(context.Background(), Reference{"fixture-retention", 42, protocol.UID(1)})
			if c.valid {
				if e != nil || string(got) != "abc" {
					t.Fatalf("valid result %q %v", got, e)
				}
			} else {
				if got != nil || !errors.Is(e, ErrUnverified) {
					t.Fatalf("inconsistent response accepted: %q %v", got, e)
				}
				select {
				case <-client.Closed():
				case <-time.After(time.Second):
					t.Fatal("decoder not joined")
				}
			}
			m.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("peer not joined")
			}
		})
	}
}
