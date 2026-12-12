package retention

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.etcd.io/bbolt"
)

func TestDiskStoreRestartAndExclusiveOwner(t *testing.T) {
	p := filepath.Join(t.TempDir(), "account.db")
	s, e := OpenDiskStore(p, "fixture-account", lim, true, time.Second)
	must(t, e)
	defer s.Close()
	l := s.Ledger()
	must(t, l.Open(slot))
	id := reserve(t, l, slot, 1234, false)
	if id != 1 {
		t.Fatal(id)
	}
	must(t, l.Receive(slot, id, 7))
	if x, e := OpenDiskStore(p, "fixture-account", lim, true, time.Second); e == nil {
		x.Close()
		t.Fatal("existing ledger overwritten")
	}
	if x, e := OpenDiskStore(p, "fixture-account", lim, false, 50*time.Millisecond); e == nil {
		x.Close()
		t.Fatal("second writer opened")
	}
	must(t, s.Close())
	_, e = l.Reserve(slot, 1, false)
	reject(t, e)
	restored, e := OpenDiskStore(p, "fixture-account", lim, false, time.Second)
	must(t, e)
	defer restored.Close()
	r := restored.Ledger().Snapshot().Generations[0].Records[0]
	if r.Bytes != 1234 || r.Terminal || !r.Received || r.ReceiptUID != 7 {
		t.Fatal(r)
	}
	must(t, restored.Ledger().Confirm(slot, id, 7))
	if reserve(t, restored.Ledger(), slot, 2, false) != 2 {
		t.Fatal("id reused")
	}
}
func TestDiskStoreRejectsMissingWrongOrCorrupt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "account.db")
	if s, e := OpenDiskStore(p, "fixture-account", lim, false, time.Second); e == nil {
		s.Close()
		t.Fatal("missing file initialized")
	}
	s, e := OpenDiskStore(p, "fixture-account", lim, true, time.Second)
	must(t, e)
	must(t, s.Close())
	if s, e := OpenDiskStore(p, "different-account", lim, false, time.Second); e == nil {
		s.Close()
		t.Fatal("wrong account accepted")
	}
	must(t, os.Chmod(p, 0644))
	if s, e := OpenDiskStore(p, "fixture-account", lim, false, time.Second); e == nil {
		s.Close()
		t.Fatal("insecure permissions accepted")
	}
	must(t, os.Chmod(p, 0600))
	db, e := bbolt.Open(p, 0600, nil)
	must(t, e)
	must(t, db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketName).Put(snapshotKey, []byte(`{"Version":1,"State":{}}`))
	}))
	must(t, db.Close())
	if s, e := OpenDiskStore(p, "fixture-account", lim, false, time.Second); e == nil {
		s.Close()
		t.Fatal("corruption treated as empty")
	}
}
func TestDiskStoreRejectsUnknownSchema(t *testing.T) {
	for _, raw := range []string{``, `{"Version":2}`, `{"Version":1,"Unknown":true}`, `{} {}`, `not json`} {
		if _, e := decodeSnapshot([]byte(raw)); e == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

// This is an abrupt process-exit check, not a power-loss simulation. The child
// deliberately exits after the committed reservation without running Close.
func TestDiskStoreAbruptExitRetainsCharge(t *testing.T) {
	if path := os.Getenv("ITOM_RETENTION_CHILD_PATH"); path != "" {
		s, e := OpenDiskStore(path, "fixture-account", lim, true, time.Second)
		must(t, e)
		must(t, s.Ledger().Open(slot))
		reserve(t, s.Ledger(), slot, 4096, false)
		os.Exit(0)
	}
	path := filepath.Join(t.TempDir(), "abrupt.db")
	cmd := exec.Command(os.Args[0], "-test.run=^TestDiskStoreAbruptExitRetainsCharge$")
	cmd.Env = append(os.Environ(), "ITOM_RETENTION_CHILD_PATH="+path, "GORACE=atexit_sleep_ms=0")
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("child: %v %s", e, out)
	}
	s, e := OpenDiskStore(path, "fixture-account", lim, false, time.Second)
	must(t, e)
	defer s.Close()
	r := s.Ledger().Snapshot().Generations[0].Records
	if len(r) != 1 || r[0].Bytes != 4096 || r[0].Terminal || r[0].Received {
		t.Fatal(r)
	}
	if reserve(t, s.Ledger(), slot, 1, false) != 2 {
		t.Fatal("durable sequence lost")
	}
}

func TestDiskStoreCloseFencesOwnershipEvidence(t *testing.T) {
	p := filepath.Join(t.TempDir(), "account.db")
	s, e := OpenDiskStore(p, "fixture-account", lim, true, time.Second)
	must(t, e)
	l := s.Ledger()
	must(t, l.Open(slot))
	complete(t, l, slot, false)
	_, e = l.Eligible(slot)
	must(t, e)
	must(t, s.Close())
	_, e = l.Eligible(slot)
	reject(t, e)
	r, e := OpenDiskStore(p, "fixture-account", lim, false, time.Second)
	must(t, e)
	defer r.Close()
	_, e = r.Ledger().Eligible(slot)
	must(t, e)
}

func TestRestorePreservesEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.db")
	must(t, os.WriteFile(path, nil, 0600))
	if store, err := OpenDiskStore(path, "fixture", lim, false, time.Second); err == nil {
		store.Close()
		t.Fatal("restored empty database")
	}
	info, err := os.Stat(path)
	must(t, err)
	if info.Size() != 0 {
		t.Fatalf("restore wrote %d bytes to an empty file", info.Size())
	}
}

func TestIdentitySurvivesPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.db")
	if store, err := OpenDiskStore(path, "bad\xff", lim, true, time.Second); err == nil {
		store.Close()
		t.Fatal("created ledger with lossy account name")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("invalid provisioning created a file")
	}
	l := open(t, lim)
	for _, field := range []string{"session", "folder"} {
		s := slot
		s.Generation++
		s.Folder = "fixture-2"
		if field == "session" {
			s.Session = "bad\xff"
		} else {
			s.Folder = "bad\xff"
		}
		reject(t, l.Open(s))
	}
}

func TestSnapshotRejectsAmbiguousEncoding(t *testing.T) {
	raw, err := json.Marshal(envelope{1, open(t, lim).Snapshot()})
	must(t, err)
	_, err = decodeSnapshot(raw)
	must(t, err)
	for _, bad := range []string{`"Version":0,"Version":1`, `"version":1`, `"Version":null,"Version":1`} {
		changed := bytes.Replace(raw, []byte(`"Version":1`), []byte(bad), 1)
		if _, err := decodeSnapshot(changed); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
