package retention

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"go.etcd.io/bbolt"
)

const snapshotLimit = 64 << 20

var bucketName = []byte("retention-v1")
var snapshotKey = []byte("state")

type envelope struct {
	Version int
	State   Snapshot
}

// DiskStore is a reference durable backend using the existing project's bbolt
// dependency. It commits complete snapshots, not a production hot-path design.
// A store exclusively owns one account ledger until closed.
type DiskStore struct {
	db     *bbolt.DB
	ledger *Ledger
}

func (s *DiskStore) Ledger() *Ledger { return s.ledger }
func (s *DiskStore) Close() error {
	// Fence local proof issuance before relinquishing the exclusive DB lock.
	// Waiting for the ledger lock joins any already-admitted commit.
	s.ledger.mu.Lock()
	s.ledger.fenced = true
	s.ledger.mu.Unlock()
	return s.db.Close()
}

func decodeSnapshot(raw []byte) (Snapshot, error) {
	if len(raw) == 0 || len(raw) > snapshotLimit {
		return Snapshot{}, ErrState
	}
	var e envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		return Snapshot{}, err
	}
	if e.Version != 1 {
		return Snapshot{}, ErrState
	}
	// Only the exact v1 encoding produced by save is valid. Unmarshal alone
	// accepts duplicate fields, alternate casing and malformed Unicode.
	canonical, err := json.Marshal(e)
	if err != nil || !bytes.Equal(raw, canonical) {
		return Snapshot{}, ErrState
	}
	if err := validate(e.State); err != nil {
		return Snapshot{}, err
	}
	return e.State, nil
}

// bbolt normally creates a missing database and initializes a zero-length
// file. Restrict both behaviors to explicit exclusive provisioning. The
// private parent directory must remain under the caller's control.
func ledgerOpener(create bool) func(string, int, os.FileMode) (*os.File, error) {
	return func(path string, flags int, mode os.FileMode) (*os.File, error) {
		if create {
			return os.OpenFile(path, flags|os.O_CREATE|os.O_EXCL, 0600)
		}
		before, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !privateLedger(before) {
			return nil, ErrState
		}
		f, err := os.OpenFile(path, flags&^os.O_CREATE, mode)
		if err != nil {
			return nil, err
		}
		opened, err := f.Stat()
		if err != nil || !privateLedger(opened) || !os.SameFile(before, opened) {
			_ = f.Close()
			if err != nil {
				return nil, err
			}
			return nil, ErrState
		}
		return f, nil
	}
}

func privateLedger(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && info.Size() > 0
}

// OpenDiskStore never initializes or replaces an existing ledger on create,
// and never treats a missing/corrupt snapshot as empty on restore. The path
// must be in a private, already provisioned local directory. Only explicit
// new-account provisioning may set create=true.
func OpenDiskStore(path, account string, limits Limits, create bool, lockTimeout time.Duration) (*DiskStore, error) {
	if path == "" || !validIdentity(account, 256) || !validLimits(limits) || lockTimeout <= 0 {
		return nil, ErrState
	}
	db, err := bbolt.Open(path, 0600, &bbolt.Options{Timeout: lockTimeout, OpenFile: ledgerOpener(create)})
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = db.Close()
		}
	}()
	initializing := create
	save := func(s Snapshot) error {
		if s.Account != account || s.Limits != limits {
			return ErrState
		}
		if err := validate(s); err != nil {
			return err
		}
		raw, err := json.Marshal(envelope{1, s})
		if err != nil {
			return err
		}
		if len(raw) > snapshotLimit {
			return ErrCapacity
		}
		err = db.Update(func(tx *bbolt.Tx) error {
			b := tx.Bucket(bucketName)
			if b == nil {
				if !initializing {
					return ErrState
				}
				var e error
				b, e = tx.CreateBucket(bucketName)
				if e != nil {
					return e
				}
			}
			return b.Put(snapshotKey, raw)
		})
		if err == nil {
			initializing = false
		}
		return err
	}
	var l *Ledger
	if create {
		err = db.View(func(tx *bbolt.Tx) error {
			if tx.Bucket(bucketName) != nil {
				return ErrState
			}
			return nil
		})
		if err == nil {
			l, err = New(account, limits, save)
		}
	} else {
		var s Snapshot
		err = db.View(func(tx *bbolt.Tx) error {
			b := tx.Bucket(bucketName)
			if b == nil {
				return ErrState
			}
			var e error
			s, e = decodeSnapshot(b.Get(snapshotKey))
			return e
		})
		if err == nil {
			l, err = Restore(s, account, limits, save)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("open retention ledger: %w", err)
	}
	ok = true
	return &DiskStore{db, l}, nil
}
