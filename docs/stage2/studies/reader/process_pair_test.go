package imap

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/carrier/imap/retention"
)

const (
	processAccount = "fixture-account"
	processDB      = "writer.db"
	processCount   = retention.GenerationMessages
	processExit    = 73
)

// Fixture coordinates only. The reader receives no sender tags, ledger,
// messages, record IDs or indication of which fault the writer encountered.
type processFixture struct {
	Address  string
	Cert     []byte
	Validity uint32
	Reverse  bool `json:",omitempty"`
}

func (f processFixture) slot() retention.Slot {
	if f.Reverse {
		return retention.Slot{Folder: "fixture-reverse", Session: "test-session", Direction: "down", Generation: 1, Validity: f.Validity}
	}
	return retention.Slot{Folder: "fixture-retention", Session: "test-session", Direction: "up", Generation: 1, Validity: f.Validity}
}

func processLimits() retention.Limits {
	return retention.Limits{Records: processCount, Slots: 1, Bytes: uint64(len(fixtureText(1, 1024))) * processCount}
}

func assertProcessOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Exit without closing the database. Both cases leave the very same
// number of durable reservations, but only one published the last body.
func (f processFixture) publish(t *testing.T, m *Mailbox, before bool) {
	store, err := retention.OpenDiskStore(processDB, processAccount, processLimits(), true, time.Second)
	assertProcessOK(t, err)
	slot := f.slot()
	ledger := store.Ledger()
	assertProcessOK(t, ledger.Open(slot))
	for i := 1; i <= processCount; i++ {
		msg := fixtureText(i, 1024)
		id, err := ledger.Reserve(slot, uint64(len(msg)), false)
		assertProcessOK(t, err)
		if id != uint64(i) {
			t.Fatal("wrong fixture intent")
		}
		if i == processCount && before {
			os.Exit(processExit)
		}
		tag, err := m.Append(t.Context(), slot.Folder, msg)
		if i == processCount {
			if !errors.Is(err, ErrAppendUncertain) || !errors.Is(err, ErrUnverified) || tag != (Reference{}) {
				t.Fatal("expected missing final tag", err)
			}
			os.Exit(processExit)
		}
		assertProcessOK(t, err)
		if tag.Mailbox != slot.Folder || tag.Validity != slot.Validity {
			t.Fatal("wrong owner")
		}
		assertProcessOK(t, ledger.Confirm(slot, id, uint32(tag.UID)))
	}
	t.Fatal("did not reach exit boundary")
}

// In this single-generation fixture each body encodes a deterministic
// operation index. The verified operation identifies the reservation.
// Mailbox position and the inventory alone never authorize settlement.
type processReceipt struct {
	Operation uint64
	Reference
}

func (f processFixture) discover(t *testing.T, m *Mailbox) {
	slot := f.slot()
	cursor := Reference{Mailbox: slot.Folder, Validity: slot.Validity}
	var proof []processReceipt
	for i := 1; i <= processCount; i++ {
		next, got, err := m.ReadNext(t.Context(), cursor)
		assertProcessOK(t, err)
		if next.Validity != cursor.Validity || next.Mailbox != cursor.Mailbox || next.UID <= cursor.UID {
			t.Fatal("invalid cursor")
		}
		want := fixtureText(i, 1024)
		if !bytes.Equal(got, want) {
			if i != processCount || len(got) != len(want) {
				t.Fatal("unexpected mismatch")
			}
			break
		}
		cursor = next
		proof = append(proof, processReceipt{uint64(i), next})
	}
	if len(proof) == processCount {
		if _, _, err := m.ReadNext(t.Context(), cursor); !errors.Is(err, ErrNoMessage) {
			t.Fatal("unexpected tail", err)
		}
	}
	data, err := json.Marshal(proof)
	assertProcessOK(t, err)
	assertProcessOK(t, os.WriteFile("verified.json", data, 0600))
}

func localFixtureInput(t *testing.T) (processFixture, *Mailbox) {
	var f processFixture
	assertProcessOK(t, json.NewDecoder(io.LimitReader(os.Stdin, 8192)).Decode(&f))
	return f, fixtureOwner(t, f.localConfig(t))
}

func (f processFixture) localConfig(t *testing.T) TLSConfig {
	t.Helper()
	a, err := netip.ParseAddrPort(f.Address)
	if err != nil || a.Addr() != netip.MustParseAddr("127.0.0.1") || f.Validity == 0 {
		t.Fatal("expected local fixture")
	}
	cert, err := x509.ParseCertificate(f.Cert)
	assertProcessOK(t, err)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return TLSConfig{Address: a.String(), ServerName: "fixture.example.test", RootCAs: roots, Timeout: 3 * time.Second, MaxMessageBytes: 4096}
}

func runLocalChild(t *testing.T, role string) {
	f, m := localFixtureInput(t)
	switch role {
	case "before", "after":
		f.publish(t, m, role == "before")
	case "read":
		f.discover(t, m)
	default:
		t.Fatal("unknown child role")
	}
}

func (f processFixture) child(t *testing.T, dir, role string) {
	t.Helper()
	binary, err := os.Executable()
	assertProcessOK(t, err)
	data, err := json.Marshal(f)
	assertProcessOK(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestProcessPairEvidence$", "--", "pair-evidence", role)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.CombinedOutput()
	if role == "read" {
		if err != nil {
			t.Fatalf("reader: %v %s", err, out)
		}
	} else {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != processExit {
			t.Fatalf("writer: %v %s", err, out)
		}
	}
}

func (f processFixture) reconcile(t *testing.T, dir string, proof []processReceipt, peer *Mailbox) {
	slot := f.slot()
	open := func() *retention.DiskStore {
		db, err := retention.OpenDiskStore(filepath.Join(dir, processDB), processAccount, processLimits(), false, time.Second)
		assertProcessOK(t, err)
		return db
	}
	full := len(proof) == processCount
	// Restart reconciliation halfway, then replay the complete proof twice.
	for pass, n := range []int{processCount / 2, len(proof), len(proof)} {
		db := open()
		l := db.Ledger()
		state := l.Snapshot()
		if len(state.Generations) != 1 {
			t.Fatal("missing generation")
		}
		records := state.Generations[0].Records
		if len(records) != processCount || state.Generations[0].Slot != slot {
			t.Fatal("missing durable intent")
		}
		audit, err := peer.ReviewRetention(t.Context(), l, processAccount, slot)
		assertProcessOK(t, err)
		if audit.Visible != processCount || audit.Missing.Records != 0 {
			t.Fatal("unexpected inventory", audit)
		}
		if pass == 0 && (audit.Tagged.Records != processCount-1 || audit.Reserved.Records != 1 || audit.Unmatched != 1) {
			t.Fatal("unexpected pre-recovery evidence", audit)
		}
		if pass == 0 {
			stale := slot
			stale.Validity++
			if !errors.Is(l.Receive(stale, proof[0].Operation, uint32(proof[0].UID)), retention.ErrEvidence) ||
				!errors.Is(l.Receive(slot, proof[0].Operation, uint32(proof[1].UID)), retention.ErrEvidence) ||
				!reflect.DeepEqual(state, l.Snapshot()) {
				t.Fatal("incorrect receipt changed ledger")
			}
		}
		if pass == 1 && audit.Both.Records != processCount/2 {
			t.Fatal("lost partial progress", audit)
		}
		for i, ref := range proof[:n] {
			if ref.Operation != records[i].ID || ref.Mailbox != slot.Folder || ref.Validity != slot.Validity || ref.UID == 0 {
				t.Fatal("wrong receipt generation")
			}
			// The independent fixture reader matched the exact message
			// for each expected application operation before advancing.
			assertProcessOK(t, l.Receive(slot, ref.Operation, uint32(ref.UID)))
		}
		if pass == 2 && !reflect.DeepEqual(state, l.Snapshot()) {
			t.Fatal("receipt replay changed state")
		}
		if _, err := l.Eligible(slot); !errors.Is(err, retention.ErrEvidence) {
			t.Fatal("premature reuse", err)
		}
		assertProcessOK(t, db.Close())
	}
	db := open()
	defer db.Close()
	l := db.Ledger()
	audit, err := peer.ReviewRetention(t.Context(), l, processAccount, slot)
	assertProcessOK(t, err)
	if audit.Both.Records != processCount-1 || audit.Tagged.Records != 0 || audit.Missing.Records != 0 ||
		audit.Both.Bytes+audit.Received.Bytes+audit.Reserved.Bytes != processLimits().Bytes {
		t.Fatal("incorrect final debt", audit)
	}
	if full {
		if audit.Unmatched != 0 || audit.Received.Records != 1 || audit.Reserved.Records != 0 {
			t.Fatal("missing receipt", audit)
		}
		assertProcessOK(t, l.Retire(slot))
	} else if audit.Unmatched != 1 || audit.Reserved.Records != 1 || audit.Received.Records != 0 || !errors.Is(l.Retire(slot), retention.ErrEvidence) {
		t.Fatal("foreign body settled debt", audit)
	}
	if _, err := l.Eligible(slot); !errors.Is(err, retention.ErrEvidence) {
		t.Fatal("missing tag allowed reuse", err)
	}
	t.Logf("RECOVERY visible=%d both=%d received_only=%d unresolved=%d unmatched=%d charged=%d", audit.Visible, audit.Both.Records, audit.Received.Records, audit.Reserved.Records, audit.Unmatched, processLimits().Bytes)
}

func localFixtureInfo(t *testing.T, cfg TLSConfig) (processFixture, *Mailbox) {
	t.Helper()
	// Extract only the public certificate through a verified
	// loopback handshake. No child receives the fixture private key.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", cfg.Address,
		&tls.Config{RootCAs: cfg.RootCAs, ServerName: cfg.ServerName, MinVersion: tls.VersionTLS12})
	assertProcessOK(t, err)
	cert := conn.ConnectionState().PeerCertificates[0].Raw
	conn.Close()
	peer := fixtureOwner(t, cfg)
	slot := fixtureSlot(t, peer)
	f := processFixture{Address: cfg.Address, Cert: cert, Validity: slot.Validity}
	return f, peer
}

func TestProcessPairEvidence(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" && os.Args[3] == "pair-evidence" {
		runLocalChild(t, os.Args[4])
		return
	}
	for _, role := range []string{"before", "after"} {
		t.Run(role, func(t *testing.T) {
			var commits atomic.Int32
			cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
				return appendFault{s, &commits, func() bool { return role == "after" && commits.Load() == processCount }}
			})
			f, peer := localFixtureInfo(t, cfg)
			writer, reader := t.TempDir(), t.TempDir()
			f.child(t, writer, role)
			want := processCount
			if role == "before" {
				if commits.Load() != processCount-1 {
					t.Fatal("unexpected final send")
				}
				// Same literal size and position as the missing message.
				_, err := peer.Append(t.Context(), f.slot().Folder, fixtureText(900, 1024))
				assertProcessOK(t, err)
				want--
			}
			f.child(t, reader, "read")
			raw, err := os.ReadFile(filepath.Join(reader, "verified.json"))
			assertProcessOK(t, err)
			var proof []processReceipt
			assertProcessOK(t, json.Unmarshal(raw, &proof))
			if len(proof) != want {
				t.Fatal("bad receiver proof", len(proof), want)
			}
			f.reconcile(t, writer, proof, peer)
			if commits.Load() != processCount {
				t.Fatal("unexpected resend")
			}
		})
	}
}
