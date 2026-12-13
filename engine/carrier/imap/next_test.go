package imap

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
)

type countedSelection struct {
	imapserver.Session
	calls *atomic.Int32
}

func (s countedSelection) Select(name string, o *protocol.SelectOptions) (*protocol.SelectData, error) {
	if o == nil || !o.ReadOnly {
		return nil, ErrUnverified
	}
	s.calls.Add(1)
	return s.Session.Select(name, o)
}

func TestReadNextOneSelectionAndRecheck(t *testing.T) {
	var calls atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return countedSelection{s, &calls} })
	writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	slot := fixtureSlot(t, reader)
	cursor := Reference{slot.Folder, slot.Validity, 0}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	checkEmpty := func() {
		t.Helper()
		ref, b, err := reader.ReadNext(ctx, cursor)
		if err != ErrNoMessage || ref != (Reference{}) || b != nil {
			t.Fatalf("expected empty, got %+v %v", ref, err)
		}
	}
	checkEmpty()
	for i := range 3 {
		if _, err := writer.Append(ctx, slot.Folder, fixtureText(i, bodyBytes)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3 {
		n := calls.Load()
		ref, b, err := reader.ReadNext(ctx, cursor)
		if err != nil || ref.UID <= cursor.UID || ref.Mailbox != slot.Folder || ref.Validity != slot.Validity || !bytes.Equal(b, fixtureText(i, bodyBytes)) || calls.Load() != n+1 {
			t.Fatalf("item %d: %+v, %v, %d selects", i, ref, err, calls.Load()-n)
		}
		// A failed downstream enqueue must allow a repeat from the same
		// accepted position, including after a physical reconnect.
		if i == 1 {
			reader.Close()
			reader = fixtureOwner(t, cfg)
			again, got, err := reader.ReadNext(ctx, cursor)
			if again != ref || err != nil || !bytes.Equal(got, b) {
				t.Fatal("cursor advanced on its own", err)
			}
		}
		cursor = ref
	}
	checkEmpty()
	cursor.Validity++
	if ref, b, err := reader.ReadNext(ctx, cursor); !errors.Is(err, ErrUnverified) || ref != (Reference{}) || b != nil {
		t.Fatal("wrong generation", err)
	}
	select {
	case <-reader.client.Closed():
	case <-time.After(time.Second):
		t.Fatal("stale reader did not close")
	}
}

func TestReadNextBounds(t *testing.T) {
	maxUID := ^protocol.UID(0)
	for _, c := range []struct {
		data         protocol.NumSet
		after, first protocol.UID
		err          error
	}{
		{protocol.UIDSet{}, 0, 0, nil},
		{protocol.UIDSetNum(7, 11, 45), 1, 7, nil},
		{protocol.UIDSetNum(maxUID), maxUID - 1, maxUID, nil},
		{protocol.UIDSetNum(5, 6), 5, 0, ErrUnverified},
		{protocol.SeqSetNum(2), 0, 0, ErrUnverified},
		{protocol.UIDSet{{Start: 2, Stop: 0}}, 0, 0, ErrUnverified},
		{protocol.UIDSet{{Start: 3, Stop: 2}}, 0, 0, ErrUnverified},
		{protocol.UIDSet{{Start: 1, Stop: maxUID}}, 0, 0, ErrSize},
		{protocol.UIDSet{{Start: 2, Stop: retention.GenerationMessages + 1}}, 0, 2, nil},
		{protocol.UIDSet{{Start: 2, Stop: retention.GenerationMessages + 1}, {Start: 200, Stop: 200}}, 0, 0, ErrSize},
	} {
		first, err := firstAfter(&protocol.SearchData{All: c.data}, c.after)
		if first != c.first || err != c.err {
			t.Fatalf("set %+v, first %v err %v", c.data, first, err)
		}
	}
	for _, after := range []Reference{{"test", 1, maxUID}, {"", 1, 0}, {"INboX", 1, 0}, {"test", 0, 1}} {
		if _, _, err := new(Mailbox).ReadNext(context.Background(), after); err != ErrUnverified {
			t.Fatal("invalid cursor", after)
		}
	}
}
