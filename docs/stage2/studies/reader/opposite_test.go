package imap

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// A single local account has two pre-created, independently owned folders.
// A UID is meaningful only after selecting its folder. Count operations at
// the server even if a test client never receives the associated response.
type oppositeCounts struct {
	writes  [2]atomic.Int32
	reads   [2][processCount + 1]atomic.Int32
	waiting atomic.Bool
	ctx     context.Context
	release chan struct{}
	finish  chan struct{}
}

type oppositeStore struct {
	imapserver.Session
	c        *oppositeCounts
	selected string
}

func (s *oppositeStore) Select(folder string, opts *protocol.SelectOptions) (*protocol.SelectData, error) {
	s.selected = ""
	data, err := s.Session.Select(folder, opts)
	if err == nil {
		s.selected = folder
	}
	return data, err
}

func (s *oppositeStore) Fetch(w *imapserver.FetchWriter, set protocol.NumSet, opts *protocol.FetchOptions) error {
	var index int
	switch s.selected {
	case "fixture-retention":
	case "fixture-reverse":
		index = 1
	default:
		return errors.New("unexpected session selection")
	}
	return (observedStore{s.Session, &s.c.reads[index]}).Fetch(w, set, opts)
}

func (s *oppositeStore) Append(folder string, r protocol.LiteralReader, opts *protocol.AppendOptions) (*protocol.AppendData, error) {
	c := s.c
	switch folder {
	case "fixture-reverse":
		if !c.waiting.Load() || c.writes[0].Load() != halfway {
			return nil, errors.New("outside interruption")
		}
		data, err := s.Session.Append(folder, r, opts)
		if err == nil {
			c.writes[1].Add(1)
		}
		return data, err
	case "fixture-retention":
		return (appendFault{s.Session, &c.writes[0], func() bool {
			var gate chan struct{}
			switch c.writes[0].Load() {
			case halfway:
				c.waiting.Store(true)
				defer c.waiting.Store(false)
				gate = c.release
			case processCount:
				gate = c.finish
			default:
				return false
			}
			select {
			case <-c.ctx.Done():
				return true
			case <-gate:
				return gate == c.finish
			}
		}}).Append(folder, r, opts)
	default:
		return nil, errors.New("unexpected test folder")
	}
}

func TestOppositeProgress(t *testing.T) {
	for _, reader := range []string{"committed", "uncommitted"} {
		for _, role := range []string{"normal", "before", "after", "before-grant", "after-grant"} {
			t.Run(reader+"/"+role, func(t *testing.T) { exerciseOpposite(t, reader, role) })
		}
	}
}

func exerciseOpposite(t *testing.T, reader, role string) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	c := &oppositeCounts{ctx: ctx, release: make(chan struct{}), finish: make(chan struct{})}
	cfg, _ := tlsFixtureWithCaps(t, func(s imapserver.Session) imapserver.Session {
		return &oppositeStore{Session: s, c: c}
	}, protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}}, "fixture-reverse")
	up, peer := localFixtureInfo(t, cfg)
	inventory, err := peer.Inspect(ctx, "fixture-reverse")
	assertProcessOK(t, err)
	down := up
	down.Reverse, down.Validity = true, inventory.Validity
	if inventory.Messages != 0 || down.Validity == 0 || inventory.Mailbox != down.slot().Folder {
		t.Fatal("unexpected reverse generation")
	}
	readDir, writeDir := t.TempDir(), t.TempDir()
	first := up.startPeer(t, readDir, reader)
	sender := up.startPeer(t, writeDir, "after")
	first(readerExit)
	saved := loadReceipts(t, filepath.Join(readDir, prefixFile))
	prefixCount := halfway
	if reader == "uncommitted" {
		prefixCount--
	}
	if len(saved) != prefixCount || !up.validPrefix(saved) || !c.waiting.Load() || c.writes[0].Load() != halfway || c.reads[0][halfway].Load() != 1 {
		t.Fatal("forward reader did not stop at the held command")
	}
	var resume func(int)
	var duringPause int32
	runConsumerWith(t, role, down, peer, &c.reads[1], func() {
		duringPause = c.writes[1].Load()
		if !c.waiting.Load() || c.writes[0].Load() != halfway || duringPause != 17 {
			t.Fatal("reverse evidence did not finish inside the pause")
		}
		// Every reverse UID must already have been fetched. The caller
		// checks the exact per-UID multiplicity when the child exits.
		for i := 1; i <= int(duringPause); i++ {
			if c.reads[1][i].Load() == 0 {
				t.Fatal("missing reverse fetch at release", i)
			}
		}
		// Independent reverse evidence is complete before either releasing
		// the held command or starting the forward replacement.
		resume = up.startPeer(t, readDir, "resume")
		close(c.release)
	})
	resume(0)
	proof := loadReceipts(t, filepath.Join(readDir, resultFile))
	if len(proof) != processCount || !slices.Equal(saved, proof[:prefixCount]) || c.writes[0].Load() != processCount {
		t.Fatal("lost prefix or unexpected publication")
	}
	close(c.finish)
	sender(processExit)
	up.reconcile(t, writeDir, proof, peer)
	fetches := 0
	for i := 1; i <= processCount; i++ {
		want := int32(1)
		if i == halfway && reader == "uncommitted" {
			want++
		}
		if n := c.reads[0][i].Load(); n != want {
			t.Fatal("unexpected forward fetch count", i, n, want)
		}
		fetches += int(want)
	}
	if c.writes[0].Load() != processCount || c.writes[1].Load() != 17 || c.waiting.Load() || ctx.Err() != nil {
		t.Fatal("unexpected final state", ctx.Err())
	}
	t.Logf("OPPOSITE forward=%s reverse=%s observed=%d prior=%d fetches=%d during_pause=%d", reader, role, len(proof), prefixCount, fetches, duringPause)
}
