package field

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap"
	"itom.local/engine/carrier/imap/retention"
)

type pauseAppend struct {
	imapserver.Session
	count  int
	cut    string
	paused chan struct{}
	resume chan struct{}
}

func (s *pauseAppend) Append(folder string, r protocol.LiteralReader, o *protocol.AppendOptions) (*protocol.AppendData, error) {
	if folder != upFolder {
		return s.Session.Append(folder, r, o)
	}
	s.count++
	// First upload is a control. Interrupt the first data attempt before or
	// after publication, or the next reservation after a confirmed receipt.
	if (s.count == 2 && s.cut == "reservation") || (s.count == 3 && s.cut == "receipt") {
		close(s.paused)
		<-s.resume
		return nil, fmt.Errorf("fixture withheld publication")
	}
	data, err := s.Session.Append(folder, r, o)
	if err == nil && s.count == 2 && s.cut == "publication" {
		close(s.paused)
		<-s.resume
	}
	return data, err
}

type fieldInput struct {
	Phone         Config
	Address, Code string
	DER           []byte
}

func TestPhoneChild(t *testing.T) {
	if os.Getenv("ITOM_PAIR_CHILD") != "yes" {
		t.Skip("controlled by parent")
	}
	var in fieldInput
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		t.Fatal(err)
	}
	host, _, err := net.SplitHostPort(in.Address)
	if err != nil || host != "127.0.0.1" {
		t.Fatal("requires local TLS fixture")
	}
	cert, err := x509.ParseCertificate(in.DER)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	cfg := imap.TLSConfig{Address: in.Address, ServerName: host, RootCAs: roots, Timeout: timeout, MaxMessageBytes: maxLiteral}
	r := run(t.Context(), in.Phone, cfg, in.Code, nil)
	t.Fatalf("exited without barrier: %s", r.Status)
}

// This observer has the identity, the original storage limits and a path.
// There is no cut identifier, session secret, progress log or mutable owner.
func reopen(t *testing.T, c Config, host string) retention.Generation {
	t.Helper()
	account := fmt.Sprintf("%x", sha256.Sum256([]byte(host+"\x00"+c.User)))
	l := retention.Limits{Bytes: 4 << 20, Reserve: 64 << 10, Slots: 1, Records: retention.GenerationMessages}
	store, err := retention.OpenDiskStore(filepath.Join(c.Directory, "field-up.db"), account, l, false, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	generations := store.Ledger().Snapshot().Generations
	if len(generations) != 1 {
		t.Fatal("lost generation")
	}
	g := generations[0]
	if g.Retired || g.Slot.Folder != upFolder || g.Slot.Direction != "up" || g.Slot.Validity == 0 {
		t.Fatal("lost identity")
	}
	if _, err := store.Ledger().Eligible(g.Slot); err == nil {
		t.Fatal("premature collection")
	}
	return g
}

func TestFieldOwnerExit(t *testing.T) {
	for _, cut := range []string{"reservation", "publication", "receipt"} {
		t.Run(cut, func(t *testing.T) {
			phone, peer := config(t), config(t)
			paused, resume := make(chan struct{}), make(chan struct{})
			cfg, _, cert := trialFixture(t, phone, 5000000, func(s imapserver.Session) imapserver.Session {
				return &pauseAppend{Session: s, cut: cut, paused: paused, resume: resume}
			})
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			ready := make(chan string, 1)
			done := make(chan Report, 1)
			go func() { done <- run(ctx, peer, cfg, "", func(code string) error { ready <- code; return nil }) }()
			var code string
			select {
			case code = <-ready:
			case early := <-done:
				t.Fatal(early.Status)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			encoded, err := json.Marshal(fieldInput{phone, cfg.Address, code, cert})
			if err != nil {
				t.Fatal(err)
			}
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPhoneChild$")
			child.Stdin = bytes.NewReader(encoded)
			child.Env = append(os.Environ(), "ITOM_PAIR_CHILD=yes")
			if err = child.Start(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-paused:
			case <-ctx.Done():
				close(resume)
				child.Wait()
				t.Fatal(ctx.Err())
			}
			err = child.Process.Kill()
			waitErr := child.Wait()
			close(resume)
			cancel()
			if err != nil || waitErr == nil {
				t.Fatal("expected abrupt exit", err, waitErr)
			}
			if (<-done).Status == "complete" {
				t.Fatal("partial trial marked complete")
			}
			g := reopen(t, phone, cfg.ServerName)
			reader, err := imap.ConnectTLS(t.Context(), cfg, phone.User, phone.Password)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			inventory, err := reader.Inspect(t.Context(), upFolder)
			if err != nil || inventory.Validity != g.Slot.Validity {
				t.Fatal("invalid inventory", err)
			}
			n := len(g.Records)
			want, visible := 2, uint32(2)
			if cut == "receipt" {
				want = 3
			}
			if cut == "reservation" {
				visible = 1
			}
			if n != want || inventory.Messages != visible {
				t.Fatal("unexpected work", n, inventory.Messages)
			}
			for i, r := range g.Records {
				if r.Bytes == 0 || r.ID != uint64(i+1) {
					t.Fatal("missing debit")
				}
				if i == n-1 {
					if r.Received || r.Terminal || r.UID != 0 || r.ReceiptUID != 0 {
						t.Fatal("inferred progress")
					}
				} else if !r.Received || !r.Terminal || r.UID == 0 || r.UID != r.ReceiptUID {
					t.Fatal("lost confirmed progress")
				}
			}
			t.Logf("reserved=%d visible=%d confirmed-and-received=%d uncertain=1", n, visible, n-1)
		})
	}
}
