package imap

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"itom.local/engine/session"
)

// Private test barriers on stdin/stdout only. The scheduler cannot send
// message contents, UIDs or expected receipts to a reader. Each child
// derives its own sequence and uses a separate directory and TLS lease.
type budgetSetup struct {
	Fixture     processFixture
	Round, Side int
}

var budgetFolders = [...]string{"fixture-retention", "fixture-reverse", "fixture-up-2", "fixture-down-2"}

func budgetMessage(n, index int) []byte {
	return fixtureText(10+n*20+index, feedbackUnit)
}

type endpointResult struct {
	Ref       Reference
	Service   time.Duration
	Uncertain bool
}

// Include the setup exchange in the evidence, but exclude it from the
// DATA timings. Each process hashes what it wrote or actually read.
type endpointEvidence struct {
	Ref       Reference
	Digest    [sha256.Size]byte
	Uncertain bool
}

type endpointLog struct {
	Writes, Reads []endpointEvidence
}

type budgetEndpoint struct {
	log    endpointLog
	cmd    *exec.Cmd
	send   *json.Encoder
	recv   *json.Decoder
	cursor Reference
}

func (e *budgetEndpoint) call(t *testing.T, step string) endpointResult {
	t.Helper()
	assertProcessOK(t, e.send.Encode(step))
	var result endpointResult
	assertProcessOK(t, e.recv.Decode(&result))
	return result
}

func launchEndpoint(t *testing.T, ctx context.Context, setup budgetSetup) *budgetEndpoint {
	t.Helper()
	exe, err := os.Executable()
	assertProcessOK(t, err)
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestProcessBudget$", "--", "budget-endpoint")
	cmd.Dir = t.TempDir()
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	assertProcessOK(t, err)
	stdout, err := cmd.StdoutPipe()
	assertProcessOK(t, err)
	assertProcessOK(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	e := &budgetEndpoint{cmd: cmd, send: json.NewEncoder(stdin), recv: json.NewDecoder(stdout)}
	assertProcessOK(t, e.send.Encode(setup))
	e.cursor = e.call(t, "inspect").Ref
	if e.cursor.Mailbox != budgetFolders[2*setup.Round+1-setup.Side] || e.cursor.Validity == 0 || e.cursor.UID != 0 {
		t.Fatal("unexpected initial inventory")
	}
	return e
}

func (e *budgetEndpoint) join(t *testing.T) {
	t.Helper()
	assertProcessOK(t, e.cmd.Wait())
	raw, err := os.ReadFile(filepath.Join(e.cmd.Dir, "endpoint.json"))
	assertProcessOK(t, err)
	assertProcessOK(t, json.Unmarshal(raw, &e.log))
}

func serveEndpoint(t *testing.T) {
	input := json.NewDecoder(io.LimitReader(os.Stdin, 16384))
	output := json.NewEncoder(os.Stdout)
	var cfg budgetSetup
	assertProcessOK(t, input.Decode(&cfg))
	if uint(cfg.Round) > 1 || uint(cfg.Side) > 1 {
		t.Fatal("invalid fixture coordinates")
	}
	out, in := 2*cfg.Round+cfg.Side, 2*cfg.Round+1-cfg.Side
	life, err := session.NewLifecycle(t.Context(), []string{"0"})
	assertProcessOK(t, err)
	lease, err := life.AcquireAccount(1, "0")
	assertProcessOK(t, err)
	g := &grantFixture{lease: lease}
	t.Cleanup(g.close)
	assertProcessOK(t, g.openFixture(cfg.Fixture.localConfig(t), 1))
	if life.Status().Owners != 4 {
		t.Fatal("incomplete endpoint")
	}
	ctx := lease.Context()
	var log endpointLog
	var pending chan endpointResult
	var digest [sha256.Size]byte
	var cursor Reference
	sent, read := 0, 0
	for {
		var step string
		assertProcessOK(t, input.Decode(&step))
		var reply endpointResult
		switch step {
		case "inspect":
			inv, err := g.conn[session.ControlReader].Inspect(ctx, budgetFolders[in])
			assertProcessOK(t, err)
			if inv.Messages != 0 || cursor.Validity != 0 || inv.Mailbox != budgetFolders[in] {
				t.Fatal("unexpected inventory")
			}
			cursor = Reference{Mailbox: inv.Mailbox, Validity: inv.Validity}
			reply.Ref = cursor
		case "setup":
			if sent != 0 {
				t.Fatal("duplicate setup")
			}
			body := budgetMessage(out, sent)
			reply.Ref, err = g.conn[session.ControlWriter].Append(ctx, budgetFolders[out], body)
			log.Writes = append(log.Writes, endpointEvidence{Ref: reply.Ref, Digest: sha256.Sum256(body)})
			assertProcessOK(t, err)
			sent++
		case "begin":
			if pending != nil || sent == 0 {
				t.Fatal("invalid writer barrier")
			}
			body := budgetMessage(out, sent)
			digest = sha256.Sum256(body)
			sent++
			pending = make(chan endpointResult, 1)
			go func(done chan<- endpointResult) {
				start := time.Now()
				ref, err := g.conn[session.DataWriter].Append(ctx, budgetFolders[out], body)
				service := time.Since(start)
				if err != nil && !errors.Is(err, ErrAppendUncertain) {
					t.Error(err)
				}
				done <- endpointResult{Ref: ref, Service: service, Uncertain: errors.Is(err, ErrAppendUncertain)}
			}(pending)
		case "finish":
			if pending == nil {
				t.Fatal("no command")
			}
			reply = <-pending
			log.Writes = append(log.Writes, endpointEvidence{Ref: reply.Ref, Digest: digest, Uncertain: reply.Uncertain})
			pending = nil
		case "read":
			role := session.DataReader
			if read == 0 {
				role = session.ControlReader
			}
			want := budgetMessage(in, read)
			start := time.Now()
			next, body, err := g.conn[role].ReadNext(ctx, cursor)
			if err != nil || next.Mailbox != cursor.Mailbox || next.Validity != cursor.Validity || next.UID <= cursor.UID || !bytes.Equal(body, want) {
				t.Fatal("invalid delivery", err)
			}
			reply.Service = time.Since(start)
			log.Reads = append(log.Reads, endpointEvidence{Ref: next, Digest: sha256.Sum256(body)})
			reply.Ref, cursor = next, next
			read++
		case "close":
			expected := [2]int{2, 18}
			if pending != nil || sent != expected[cfg.Side] || read != expected[1-cfg.Side] {
				t.Fatal("incomplete session")
			}
			if _, _, err := g.conn[session.DataReader].ReadNext(ctx, cursor); !errors.Is(err, ErrNoMessage) {
				t.Fatal("unexpected tail", err)
			}
			g.close()
			assertProcessOK(t, life.Close(t.Context()))
			if life.Status().Owners != 0 {
				t.Fatal("leaked roles")
			}
			raw, err := json.Marshal(log)
			assertProcessOK(t, err)
			assertProcessOK(t, os.WriteFile("endpoint.json", raw, 0600))
			assertProcessOK(t, output.Encode(reply))
			return
		default:
			t.Fatal("unknown barrier")
		}
		assertProcessOK(t, output.Encode(reply))
	}
}
