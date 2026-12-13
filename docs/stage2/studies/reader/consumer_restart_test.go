package imap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/session"
)

const (
	consumerExit  = 75
	consumerState = "frontiers.json"
)

var outputs = [2]string{"held.bin", "flowing.bin"}

// Private test state only. The sender never sends a cursor or a template
// for recovery. Keep the references of the held batch and the last
// observed UID. The application outputs are independent append-only oracles.
type savedConsumer struct {
	Held     []Reference
	Cursor   Reference
	Consumed [2]uint64
}

func consumerBoundary(role string) int {
	if role == "after-grant" || role == "before-grant" {
		return 1
	}
	return 0
}

func reportsBeforeExit(role string) bool {
	return role == "after" || role == "after-grant"
}

func (s savedConsumer) valid(f processFixture) bool {
	first := s.Consumed[0]
	if (first != feedbackUnit-1 && first != feedbackUnit) || s.Consumed[1] != 3*consumerWindow || len(s.Held) != 4-int(first/feedbackUnit) {
		return false
	}
	// Only this dense, isolated fixture has predetermined UIDs.
	slot := f.slot()
	want := Reference{Mailbox: slot.Folder, Validity: slot.Validity, UID: 16}
	if s.Cursor != want {
		return false
	}
	for i, x := range s.Held {
		want.UID = protocol.UID(i + 1)
		if x != want {
			return false
		}
	}
	return true
}

func saveConsumer(t *testing.T, s savedConsumer) {
	t.Helper()
	data, err := json.Marshal(s)
	assertProcessOK(t, err)
	file, err := os.OpenFile(consumerState, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	assertProcessOK(t, err)
	_, err = file.Write(data)
	assertProcessOK(t, err)
	assertProcessOK(t, file.Sync())
	assertProcessOK(t, file.Close())
}

func restoreConsumer(t *testing.T, ctx context.Context, f processFixture, m *Mailbox, b *session.ReceiveBuffer) savedConsumer {
	t.Helper()
	data, err := os.ReadFile(consumerState)
	assertProcessOK(t, err)
	var s savedConsumer
	assertProcessOK(t, json.Unmarshal(data, &s))
	if !s.valid(f) {
		t.Fatal("invalid test checkpoint")
	}
	for i, path := range outputs {
		st, err := os.Stat(path)
		assertProcessOK(t, err)
		if uint64(st.Size()) != s.Consumed[i] {
			t.Fatal("application frontier changed")
		}
	}
	// The new buffer is relative to the already consumed byte. Re-read
	// only retained bodies with a pending suffix. No new receipt is sent.
	for i, ref := range s.Held {
		msg, err := m.Read(ctx, ref)
		assertProcessOK(t, err)
		block := consumerBatches()[0].order[i]
		if !bytes.Equal(msg, f.fixtureBlock(0, block)) {
			t.Fatal("wrong retained message")
		}
		at := uint64(block * feedbackUnit)
		start := max(s.Consumed[0], at)
		body := msg[len(msg)-feedbackUnit+int(start-at):]
		if added, err := b.Insert(start-s.Consumed[0], body); err != nil || added != uint64(len(body)) {
			t.Fatal("failed to restore pending bytes", added, err)
		}
	}
	if state := b.Status(); state.Consumed != 0 || state.Queued != consumerWindow-s.Consumed[0] || state.Contiguous != state.Queued {
		t.Fatal("wrong recovered window", state)
	}
	return s
}

func TestConsumerPrefix(t *testing.T) {
	f := processFixture{Validity: 7}
	s := savedConsumer{Consumed: [2]uint64{feedbackUnit - 1, 3 * consumerWindow}, Cursor: Reference{Mailbox: f.slot().Folder, Validity: f.Validity, UID: 16}}
	for i := range 4 {
		x := s.Cursor
		x.UID = protocol.UID(i + 1)
		s.Held = append(s.Held, x)
	}
	if !s.valid(f) {
		t.Fatal("rejected complete progress")
	}
	granted := s
	granted.Consumed[0]++
	granted.Held = granted.Held[:3]
	if !granted.valid(f) {
		t.Fatal("rejected complete credit boundary")
	}
	for _, change := range []func(*savedConsumer){
		func(v *savedConsumer) { v.Held = v.Held[:3] },
		func(v *savedConsumer) { v.Cursor.UID-- },
		func(v *savedConsumer) { v.Cursor.Validity++ },
		func(v *savedConsumer) { v.Held[2] = v.Held[1] },
		func(v *savedConsumer) { v.Held[1].Mailbox = "fixture-second" },
		func(v *savedConsumer) { v.Consumed[0]++ },
		func(v *savedConsumer) { v.Consumed[0]-- },
		func(v *savedConsumer) { v.Consumed[1]-- },
	} {
		v := s
		v.Held = append([]Reference(nil), s.Held...)
		change(&v)
		if v.valid(f) {
			t.Fatal("accepted invalid checkpoint")
		}
	}
}

func runConsumer(t *testing.T, role string) {
	var reads [processCount + 1]atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return observedStore{s, &reads}
	})
	f, m := localFixtureInfo(t, cfg)
	runConsumerWith(t, role, f, m, &reads, nil)
}

func runConsumerWith(t *testing.T, role string, f processFixture, m *Mailbox, reads *[processCount + 1]atomic.Int32, verified func()) {
	bin, err := os.Executable()
	assertProcessOK(t, err)
	input, err := json.Marshal(f)
	assertProcessOK(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	dir := t.TempDir()
	var cmd *exec.Cmd
	var pipe io.ReadCloser
	var in *json.Decoder
	start := func(name string) {
		cmd = exec.CommandContext(ctx, bin, "-test.run=^TestConsumerPressure$", "--", name)
		cmd.Dir = dir
		cmd.Stdin = bytes.NewReader(input)
		cmd.Stderr = os.Stderr
		pipe, err = cmd.StdoutPipe()
		assertProcessOK(t, err)
		assertProcessOK(t, cmd.Start())
		in = json.NewDecoder(io.LimitReader(pipe, 16384))
	}
	start(role)
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	restarted := false
	reports := 0
	readProof := func(p *consumptionProof) error {
		err := in.Decode(p)
		if err == nil {
			reports++
		}
		if !errors.Is(err, io.EOF) || role == "normal" || restarted {
			return err
		}
		var exit *exec.ExitError
		if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != consumerExit {
			t.Fatal("unexpected reader exit", err)
		}
		want := 4 + consumerBoundary(role)
		if reportsBeforeExit(role) {
			want++
		}
		if reports != want {
			t.Fatalf("reader exited after %d reports, expected %d", reports, want)
		}
		for i, file := range outputs {
			st, e := os.Stat(filepath.Join(dir, file))
			assertProcessOK(t, e)
			if st.Size() != [2]int64{int64(feedbackUnit - 1 + consumerBoundary(role)), 3 * consumerWindow}[i] {
				t.Fatal("incorrect progress at exit")
			}
		}
		restarted = true
		start("resume")
		return in.Decode(p)
	}
	repeats := publishToConsumer(t, ctx, f, m, readProof)
	// Completion precedes the race runtime's exit delay. No delay or clock
	// assumption is needed to order the masked command and reverse evidence.
	if verified != nil {
		verified()
	}
	if (repeats == 1) != reportsBeforeExit(role) {
		t.Fatal("wrong repeated progress count", repeats)
	}
	tail, err := io.ReadAll(io.MultiReader(in.Buffered(), pipe))
	assertProcessOK(t, err)
	assertProcessOK(t, cmd.Wait())
	if string(bytes.TrimSpace(tail)) != "PASS" || restarted != (role != "normal") {
		t.Fatalf("unexpected terminal evidence %q", tail)
	}
	for i, file := range outputs {
		got, err := os.ReadFile(filepath.Join(dir, file))
		assertProcessOK(t, err)
		var want []byte
		for k := range [2]int{5, 12}[i] {
			msg := f.fixtureBlock(i, k)
			want = append(want, msg[len(msg)-feedbackUnit:]...)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("missing or replayed application bytes")
		}
	}
	var fetches int
	for i := 1; i < len(reads); i++ {
		var want int32
		if i <= 17 {
			want++
		}
		if restarted && i <= 4-consumerBoundary(role) {
			want++
		}
		if reads[i].Load() != want {
			t.Fatal("unexpected fetch count", i, reads[i].Load(), want)
		}
		fetches += int(want)
	}
	t.Logf("PRESSURE role=%s fetches=%d repeated=%d held=5120 flowing=12288", role, fetches, repeats)
}
