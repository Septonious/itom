package imap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// All inputs and progress files are private to the loopback test. The
// reader has no sender inventory or indication of the final sender fault.
const (
	halfway    = processCount / 2
	readerExit = 74
	prefixFile = "prefix.json"
	resultFile = "observed.json"
)

// The fixture has a fresh, dense generation. Independently count every
// fetch at the server, including the unrelated tail and any replay.
type observedStore struct {
	imapserver.Session
	reads *[processCount + 1]atomic.Int32
}

func (s observedStore) Fetch(w *imapserver.FetchWriter, set protocol.NumSet, opts *protocol.FetchOptions) error {
	uids, ok := set.(protocol.UIDSet)
	if !ok || len(uids) != 1 || uids[0].Start != uids[0].Stop || uids[0].Start == 0 || uids[0].Start > processCount {
		return errors.New("expected one fixture UID")
	}
	s.reads[uids[0].Start].Add(1)
	return s.Session.Fetch(w, set, opts)
}

func saveReceipts(t *testing.T, name string, proof []processReceipt) {
	t.Helper()
	b, err := json.Marshal(proof)
	assertProcessOK(t, err)
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	assertProcessOK(t, err)
	_, err = f.Write(b)
	assertProcessOK(t, err)
	assertProcessOK(t, f.Sync())
	assertProcessOK(t, f.Close())
}

func (f processFixture) validPrefix(items []processReceipt) bool {
	if len(items) != halfway-1 && len(items) != halfway {
		return false
	}
	slot := f.slot()
	for i, ref := range items {
		if ref.Operation != uint64(i+1) || ref.Validity != slot.Validity || ref.Mailbox != slot.Folder ||
			ref.UID == 0 || i > 0 && ref.UID <= items[i-1].UID {
			return false
		}
	}
	return true
}

func loadReceipts(t *testing.T, path string) []processReceipt {
	t.Helper()
	b, err := os.ReadFile(path)
	assertProcessOK(t, err)
	var proof []processReceipt
	assertProcessOK(t, json.Unmarshal(b, &proof))
	return proof
}

// The first reader exits after checking body 64, immediately before or
// after its operation is included in the persisted test evidence. The
// replacement only sees its own prefix. No clock crosses process boundaries.
func (f processFixture) observeWhileWriting(t *testing.T, m *Mailbox, role string) {
	slot := f.slot()
	cursor := Reference{Mailbox: slot.Folder, Validity: slot.Validity}
	var proof []processReceipt
	if role == "resume" {
		proof = loadReceipts(t, prefixFile)
		if !f.validPrefix(proof) {
			t.Fatal("malformed checkpoint")
		}
		cursor = proof[len(proof)-1].Reference
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	for i := len(proof) + 1; i <= processCount; {
		next, body, err := m.ReadNext(ctx, cursor)
		if errors.Is(err, ErrNoMessage) {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(2 * time.Millisecond):
			}
			continue
		}
		assertProcessOK(t, err)
		if next.Mailbox != cursor.Mailbox || next.Validity != cursor.Validity || next.UID <= cursor.UID {
			t.Fatal("invalid receipt")
		}
		if !bytes.Equal(body, fixtureText(i, 1024)) {
			if i != processCount || !bytes.Equal(body, fixtureText(900, 1024)) {
				t.Fatal("wrong message")
			}
			// The unrelated tail must never advance the application proof.
			if _, _, err := m.ReadNext(ctx, next); !errors.Is(err, ErrNoMessage) {
				t.Fatal("unexpected extra body", err)
			}
			break
		}
		proof = append(proof, processReceipt{uint64(i), next})
		cursor = next
		if i == halfway && role != "resume" {
			if role == "uncommitted" {
				proof = proof[:halfway-1]
			}
			saveReceipts(t, prefixFile, proof)
			os.Exit(readerExit)
		}
		i++
	}
	if role != "resume" {
		t.Fatal("missed reader exit")
	}
	if len(proof) == processCount {
		if _, _, err := m.ReadNext(ctx, cursor); !errors.Is(err, ErrNoMessage) {
			t.Fatal("unexpected extra body", err)
		}
	}
	saveReceipts(t, resultFile, proof)
}

// Always wait for the child, including when a check aborts a blocked test.
func (f processFixture) startPeer(t *testing.T, dir, role string) func(int) {
	t.Helper()
	binary, err := os.Executable()
	assertProcessOK(t, err)
	input, err := json.Marshal(f)
	assertProcessOK(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestOverlappingProcesses$", "--", "observations", role)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(input)
	var log bytes.Buffer
	cmd.Stderr, cmd.Stdout = &log, &log
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	wait := sync.OnceValue(cmd.Wait)
	t.Cleanup(func() { cancel(); _ = wait() })
	return func(want int) {
		t.Helper()
		err := wait()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want || (want == 0 && err != nil) ||
			ctx.Err() != nil || bytes.Contains(log.Bytes(), []byte("WARNING: DATA RACE")) {
			t.Fatalf("%s expected exit %d, got %v (%v) %s", role, want, err, ctx.Err(), log.Bytes())
		}
	}
}

func TestOverlappingProcesses(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" && os.Args[3] == "observations" {
		switch role := os.Args[4]; role {
		case "before", "after":
			runLocalChild(t, role)
		case "uncommitted", "committed", "resume":
			f, m := localFixtureInput(t)
			f.observeWhileWriting(t, m, role)
		default:
			t.Fatal("unknown child")
		}
		return
	}
	for _, writer := range []string{"before", "after"} {
		for _, reader := range []string{"uncommitted", "committed"} {
			t.Run(writer+"/"+reader, func(t *testing.T) {
				exerciseOverlap(t, writer, reader)
			})
		}
	}
}

func exerciseOverlap(t *testing.T, writer, reader string) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	mid, final := make(chan struct{}), make(chan struct{})
	var commits atomic.Int32
	var reads [processCount + 1]atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{observedStore{s, &reads}, &commits, func() bool {
			n := commits.Load()
			if n == halfway || (n == processCount && writer == "after") {
				gate := mid
				if n == processCount {
					gate = final
				}
				select {
				case <-ctx.Done():
					return true
				case <-gate:
				}
				return n == processCount
			}
			return false
		}}
	})
	f, peer := localFixtureInfo(t, cfg)
	readDir, writeDir := t.TempDir(), t.TempDir()
	first := f.startPeer(t, readDir, reader)
	sender := f.startPeer(t, writeDir, writer)
	first(readerExit)
	prefix := loadReceipts(t, filepath.Join(readDir, prefixFile))
	count := halfway
	if reader == "uncommitted" {
		count--
	}
	if commits.Load() != halfway || reads[halfway].Load() != 1 || len(prefix) != count || !f.validPrefix(prefix) {
		t.Fatal("wrong stop boundary")
	}
	// Negative controls exercise the same prefix checks used on reopen.
	for _, wrong := range []func(*processReceipt){
		func(r *processReceipt) { r.Validity++ }, func(r *processReceipt) { r.Mailbox += "x" },
		func(r *processReceipt) { r.Operation-- }, func(r *processReceipt) { r.UID = prefix[0].UID },
	} {
		invalid := slices.Clone(prefix)
		wrong(&invalid[1])
		if f.validPrefix(invalid) {
			t.Fatal("accepted malformed checkpoint")
		}
	}
	replacement := f.startPeer(t, readDir, "resume")
	close(mid)
	want := processCount
	if writer == "before" {
		sender(processExit)
		want--
		if commits.Load() != processCount-1 {
			t.Fatal("unexpected final publication")
		}
		_, err := peer.Append(t.Context(), f.slot().Folder, fixtureText(900, 1024))
		assertProcessOK(t, err)
	}
	replacement(0)
	proof := loadReceipts(t, filepath.Join(readDir, resultFile))
	if len(proof) != want || !slices.Equal(proof[:count], prefix) || commits.Load() != processCount {
		t.Fatal("lost, changed or repeated publication")
	}
	if writer == "after" {
		close(final)
		sender(processExit)
	}
	f.reconcile(t, writeDir, proof, peer)
	if commits.Load() != processCount || ctx.Err() != nil {
		t.Fatal("invalid close or repeated send", ctx.Err())
	}
	var fetches int
	for uid := 1; uid <= processCount; uid++ {
		n := int(reads[uid].Load())
		expected := 1
		if uid == halfway && reader == "uncommitted" {
			expected++
		}
		if n != expected {
			t.Fatalf("uid %d fetched %d times, wanted %d", uid, n, expected)
		}
		fetches += n
	}
	t.Logf("OVERLAP published=%d retained=%d fetches=%d reread=%d verified=%d unrelated=%d", commits.Load(), count, fetches, reads[halfway].Load()-1, len(proof), processCount-want)
}
