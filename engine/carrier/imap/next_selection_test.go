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

type readCommands struct {
	selects, searches, fetches atomic.Int32
}

type selectedInventory struct {
	imapserver.Session
	calls  *readCommands
	adjust func(*protocol.SelectData)
}

func (s selectedInventory) Select(name string, o *protocol.SelectOptions) (*protocol.SelectData, error) {
	if o == nil || !o.ReadOnly {
		return nil, ErrUnverified
	}
	s.calls.selects.Add(1)
	d, err := s.Session.Select(name, o)
	if err == nil && s.adjust != nil {
		s.adjust(d)
	}
	return d, err
}

func (s selectedInventory) Search(k imapserver.NumKind, c *protocol.SearchCriteria, o *protocol.SearchOptions) (*protocol.SearchData, error) {
	s.calls.searches.Add(1)
	return s.Session.Search(k, c, o)
}

func (s selectedInventory) Fetch(w *imapserver.FetchWriter, n protocol.NumSet, o *protocol.FetchOptions) error {
	s.calls.fetches.Add(1)
	return s.Session.Fetch(w, n, o)
}

func TestReadNextSelectionEvidence(t *testing.T) {
	for _, c := range []struct {
		name              string
		adjust            func(*protocol.SelectData)
		after             protocol.UID
		searches, fetches int32
		want              error
	}{
		{"first", nil, 0, 0, 1, nil},
		{"second", nil, 1, 0, 1, nil},
		{"caught-up", nil, 2, 0, 0, ErrNoMessage},
		{"expired-UID", nil, 3, 0, 0, ErrUnverified},
		{"count-too-high", func(d *protocol.SelectData) { d.NumMessages++ }, 0, 0, 0, ErrUnverified},
		{"oversize", func(d *protocol.SelectData) { d.NumMessages = retention.GenerationMessages + 1 }, 0, 0, 0, ErrSize},
		// The next predicted UID need not follow the highest stored UID.
		{"gap", func(d *protocol.SelectData) { d.UIDNext += 4 }, 1, 1, 1, nil},
		{"gap-at-tail", func(d *protocol.SelectData) { d.UIDNext += 4 }, 2, 1, 0, ErrNoMessage},
		// A vanished message after a dense selection must still fail closed.
		{"vanished", func(d *protocol.SelectData) { d.NumMessages++; d.UIDNext++ }, 2, 0, 1, ErrUnverified},
	} {
		t.Run(c.name, func(t *testing.T) {
			var calls readCommands
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return selectedInventory{s, &calls, c.adjust} })
			writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
			slot := fixtureSlot(t, reader)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			for i := range 2 {
				if _, err := writer.Append(ctx, slot.Folder, fixtureText(i, bodyBytes)); err != nil {
					t.Fatal(err)
				}
			}
			ref, body, err := reader.ReadNext(ctx, Reference{slot.Folder, slot.Validity, c.after})
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if c.want == nil {
				if ref.UID != c.after+1 || !bytes.Equal(body, fixtureText(int(c.after), bodyBytes)) {
					t.Fatalf("unexpected body %+v", ref)
				}
			} else if body != nil || ref != (Reference{}) {
				t.Fatal("unverified result escaped")
			}
			if calls.selects.Load() != 1 || calls.searches.Load() != c.searches || calls.fetches.Load() != c.fetches {
				t.Errorf("EXAMINE %d, SEARCH %d, FETCH %d", calls.selects.Load(), calls.searches.Load(), calls.fetches.Load())
			}
		})
	}
}

// Servers that omit UIDNEXT give the client no proof of a dense range.
// Keep using bounded discovery even if EXISTS happens to match the cursor.
func TestReadNextUnknownNext(t *testing.T) {
	var calls readCommands
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session { return selectedInventory{s, &calls, nil} })
	writer, reader := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
	slot := fixtureSlot(t, reader)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ref, err := writer.Append(ctx, slot.Folder, fixtureText(1, bodyBytes))
	if err != nil {
		t.Fatal(err)
	}
	err = reader.operate(ctx, func() error {
		selected, err := reader.selectGeneration(ref)
		if err != nil {
			return err
		}
		selected.UIDNext = 0
		for _, after := range []protocol.UID{0, ref.UID} {
			next, err := reader.nextUID(selected, after)
			if err != nil {
				return err
			}
			if after == 0 && next != ref.UID || after > 0 && next != 0 {
				return ErrUnverified
			}
		}
		return nil
	})
	if err != nil || calls.searches.Load() != 2 {
		t.Fatalf("missing UIDNEXT: %d searches, err %v", calls.searches.Load(), err)
	}
}
