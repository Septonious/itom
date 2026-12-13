package imap

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
	"itom.local/engine/session"
)

// Simulate a full local receive window between verification and acceptance.
// The offset and trusted byte oracle are test inputs. A reconnect uses the
// last accepted cursor. No fallback APPEND or implicit receipt is allowed.
func TestReaderWindowRecheck(t *testing.T) {
	cfg, _ := tlsFixture(t)
	pair := flightPair(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	first, next := fixtureText(1, bodyBytes), fixtureText(2, bodyBytes)
	limit := uint64(len(first))
	budget, err := session.NewReceiveBudget(limit)
	if err != nil {
		t.Fatal(err)
	}
	sink, err := session.NewReceiveBuffer(limit, 1, budget)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Reset()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	insert := func(offset uint64, body []byte, want uint64) {
		t.Helper()
		n, err := sink.Insert(offset, body)
		if err != nil || n != want {
			t.Fatalf("unique=%d err=%v", n, err)
		}
	}
	consume := func(want []byte) {
		t.Helper()
		got := make([]byte, len(want))
		if n, err := sink.Read(got); err != nil || n != len(want) || !bytes.Equal(got, want) || budget.Used() != 0 {
			t.Fatal("failed consumption", n, err)
		}
	}
	insert(0, first, limit)
	slot := pair.slot
	id, err := pair.ledger.Reserve(slot, uint64(len(next)), false)
	check(err)
	ref, err := pair.writer.Append(ctx, slot.Folder, next)
	check(err)
	check(pair.ledger.Confirm(slot, id, uint32(ref.UID)))
	found, got, _, err := discoverText(ctx, pair.reader, slot, 0)
	check(err)
	if found != ref || !bytes.Equal(got, next) {
		t.Fatal("wrong publication")
	}
	before := sink.Status()
	n, err := sink.Insert(limit, got)
	if n != 0 || !errors.Is(err, session.ErrWindow) || sink.Status() != before || budget.Used() != limit {
		t.Fatal("window rejection changed admission", err)
	}
	check(pair.reader.Close())
	record := pair.ledger.Snapshot().Generations[0].Records[0]
	if record.Received || !record.Terminal || record.Bytes != limit {
		t.Fatal("early receipt or lost debt")
	}
	consume(first)
	observed, body, _, err := discoverText(ctx, fixtureOwner(t, cfg), slot, 0)
	check(err)
	if observed != found || !bytes.Equal(body, next) {
		t.Fatal("lost publication on reconnect")
	}
	insert(limit, body, limit)
	check(pair.ledger.Receive(slot, id, uint32(observed.UID)))
	insert(limit, body, 0)
	if budget.Used() != limit {
		t.Fatal("receipt changed application credit")
	}
	consume(next)
	insert(limit, body, 0)
	status, err := pair.writer.Inspect(ctx, slot.Folder)
	check(err)
	if status.Messages != 1 || budget.Used() != 0 || sink.Status().Consumed != 2*limit || !pair.ledger.Snapshot().Generations[0].Records[0].Received {
		t.Fatal("duplicate or missing delivery")
	}
}

// Even a byte-perfect literal cannot substitute for successful completion
// of the enclosing command. Close the peer before the final tagged response.
func TestReaderTruncatedResponse(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	done := make(chan error, 1)
	_ = b.SetDeadline(time.Now().Add(3 * time.Second))
	go func() {
		defer b.Close()
		done <- func() error {
			in := bufio.NewReader(b)
			if _, err := io.WriteString(b, "* PREAUTH [CAPABILITY IMAP4rev1] local\r\n"); err != nil {
				return err
			}
			line, err := in.ReadString('\n')
			if err != nil {
				return err
			}
			tag, cmd, ok := strings.Cut(line, " ")
			if !ok || !strings.HasPrefix(cmd, "EXAMINE ") {
				return fmt.Errorf("unexpected command %q", line)
			}
			if _, err = fmt.Fprintf(b, "* 1 EXISTS\r\n* OK [UIDVALIDITY 42] valid\r\n%s OK selected\r\n", tag); err != nil {
				return err
			}
			line, err = in.ReadString('\n')
			if err != nil {
				return err
			}
			if !strings.Contains(line, " UID FETCH 7 ") {
				return fmt.Errorf("unexpected fetch %q", line)
			}
			_, err = io.WriteString(b, "* 1 FETCH (BODY[]<0> {3}\r\nabc RFC822.SIZE 3 UID 7)\r\n")
			return err
		}()
	}()
	client := imapclient.New(a, nil)
	m, err := New(a, client, 128, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	body, err := m.Read(context.Background(), Reference{"fixture-retention", 42, 7})
	if peerErr := <-done; peerErr != nil {
		t.Fatal(peerErr)
	}
	if body != nil || err == nil {
		t.Fatal("accepted incomplete response")
	}
	select {
	case <-client.Closed():
	case <-time.After(time.Second):
		t.Fatal("decoder still active")
	}
}
