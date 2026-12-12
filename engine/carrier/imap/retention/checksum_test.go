package retention

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"go.etcd.io/bbolt"
)

func TestSnapshotChecksumDetectsStructurallyValidCorruption(t *testing.T) {
	l := open(t, lim)
	reserve(t, l, slot, 1234, false)
	state := l.Snapshot()
	raw, err := encodeSnapshot(state)
	must(t, err)
	got, err := decodeSnapshot(raw)
	must(t, err)
	if !reflect.DeepEqual(state, got) {
		t.Fatal("snapshot did not round trip")
	}
	var env diskEnvelope
	must(t, json.Unmarshal(raw, &env))
	env.State.Generations[0].Records[0].Bytes = 1233
	must(t, validate(env.State)) // Changed charge is still structurally legal.
	bad, err := json.Marshal(env)
	must(t, err)
	if _, err := decodeSnapshot(bad); !errors.Is(err, ErrState) {
		t.Fatalf("changed charge accepted: %v", err)
	}
	for _, change := range []func(*diskEnvelope){
		func(e *diskEnvelope) { e.StateSHA256 = "" },
		func(e *diskEnvelope) { e.StateSHA256 = "wrong" },
		func(e *diskEnvelope) { e.Version = 3 },
		func(e *diskEnvelope) { e.Version = 1 }, // v2 checksum cannot appear in v1.
	} {
		must(t, json.Unmarshal(raw, &env))
		change(&env)
		bad, err := json.Marshal(env)
		must(t, err)
		if _, err := decodeSnapshot(bad); err == nil {
			t.Fatal("invalid envelope accepted")
		}
	}
}

func readRawSnapshot(t *testing.T, path string) []byte {
	t.Helper()
	db, err := bbolt.Open(path, 0600, nil)
	must(t, err)
	defer db.Close()
	var raw []byte
	must(t, db.View(func(tx *bbolt.Tx) error {
		raw = append([]byte(nil), tx.Bucket(bucketName).Get(snapshotKey)...)
		return nil
	}))
	return raw
}

func writeRawSnapshot(t *testing.T, path string, raw []byte) {
	t.Helper()
	db, err := bbolt.Open(path, 0600, nil)
	must(t, err)
	defer db.Close()
	must(t, db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketName)
		if err != nil {
			return err
		}
		return b.Put(snapshotKey, raw)
	}))
}

func TestSnapshotChecksumLegacyRestoreAndUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	l := open(t, lim)
	reserve(t, l, slot, 4096, false)
	before := l.Snapshot()
	old, err := json.Marshal(envelope{1, before})
	must(t, err)
	writeRawSnapshot(t, path, old)
	s, err := OpenDiskStore(path, before.Account, lim, false, time.Second)
	must(t, err)
	if !reflect.DeepEqual(before, s.Ledger().Snapshot()) {
		t.Fatal("legacy state changed")
	}
	must(t, s.Close())
	if !bytes.Equal(old, readRawSnapshot(t, path)) {
		t.Fatal("restore alone rewrote legacy state")
	}
	s, err = OpenDiskStore(path, before.Account, lim, false, time.Second)
	must(t, err)
	if reserve(t, s.Ledger(), slot, 64, false) != 2 {
		t.Fatal("legacy sequence lost")
	}
	after := s.Ledger().Snapshot()
	must(t, s.Close())
	raw := readRawSnapshot(t, path)
	var env diskEnvelope
	must(t, json.Unmarshal(raw, &env))
	if env.Version != 2 || env.StateSHA256 == "" {
		t.Fatal("new write not checksummed")
	}
	s, err = OpenDiskStore(path, before.Account, lim, false, time.Second)
	must(t, err)
	defer s.Close()
	if !reflect.DeepEqual(after, s.Ledger().Snapshot()) {
		t.Fatal("upgraded state changed")
	}
}

func TestSnapshotChecksumFailedRestoreDoesNotRewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.db")
	l := open(t, lim)
	reserve(t, l, slot, 1234, false)
	raw, err := encodeSnapshot(l.Snapshot())
	must(t, err)
	bad := bytes.Replace(raw, []byte(`"Bytes":1234`), []byte(`"Bytes":1233`), 1)
	if bytes.Equal(raw,bad) {
		t.Fatal("fixture did not change")
	}
	writeRawSnapshot(t,path,bad)
	if store, err := OpenDiskStore(path,"fixture-account",lim,false,time.Second); err == nil {
		store.Close()
		t.Fatal("accepted checksum mismatch")
	}
	if !bytes.Equal(bad,readRawSnapshot(t,path)) {
		t.Fatal("rejected snapshot was rewritten")
	}
}
