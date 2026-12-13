package retention

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
	"unicode/utf8"

	"go.etcd.io/bbolt"
	"itom.local/engine/internal/strictjson"
)

const snapshotLimit = 64 << 20

var bucketName = []byte("retention-v1")
var snapshotKey = []byte("state")

// Version 1 is retained for reading previously committed reference ledgers.
type envelope struct {
	Version int
	State   Snapshot
}

// Version 2 adds an unkeyed corruption checksum, not a MAC. The directory
// and writer must still be trusted. The state encoding is canonical JSON.
type diskEnvelope struct {
	Version     int
	StateSHA256 string `json:",omitempty"`
	State       Snapshot
}

// encodeCanonicalState builds the same canonical envelope as json.Marshal
// of diskEnvelope, but serializes State only once. The bytes are also the
// checksum input. Keep field order and spelling stable for existing v2 files.
func encodeCanonicalState(s Snapshot) ([]byte, error) {
	const prefix = `{"Version":2,"StateSHA256":"`
	const middle = `","State":`
	const stateAt = len(prefix) + 2*sha256.Size + len(middle)
	// Reserve the checksum in the output. Encoder writes the same state
	// bytes as Marshal followed by one newline, which becomes the final
	// brace of the envelope after hashing the state alone.
	var out bytes.Buffer
	out.Grow(stateAt)
	out.WriteString(prefix)
	out.Write(make([]byte, 2*sha256.Size))
	out.WriteString(middle)
	if err := json.NewEncoder(&out).Encode(s); err != nil {
		return nil, err
	}
	raw := out.Bytes()
	if len(raw) > snapshotLimit {
		return nil, ErrCapacity
	}
	last := len(raw) - 1
	if last <= stateAt || raw[last] != '\n' {
		return nil, ErrState
	}
	sum := sha256.Sum256(raw[stateAt:last])
	hex.Encode(raw[len(prefix):len(prefix)+2*sha256.Size], sum[:])
	raw[last] = '}'
	return raw, nil
}

func encodeSnapshot(s Snapshot) ([]byte, error) {
	if err := validate(s); err != nil {
		return nil, err
	}
	return encodeCanonicalState(s)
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
	var e diskEnvelope
	if err := strictjson.Decode(bytes.NewReader(raw), snapshotLimit, &e); err != nil {
		return Snapshot{}, fmt.Errorf("invalid snapshot: %w", err)
	}
	// Reject ambiguous encodings and omitted fields for both versions.
	var canonical []byte
	var err error
	switch e.Version {
	case 1:
		if e.StateSHA256 != "" {
			return Snapshot{}, ErrState
		}
		canonical, err = json.Marshal(envelope{1, e.State})
	case 2:
		canonical, err = encodeCanonicalState(e.State)
	default:
		return Snapshot{}, ErrState
	}
	if err != nil || !bytes.Equal(raw, canonical) {
		if e.Version == 2 {
			return Snapshot{}, fmt.Errorf("snapshot checksum or canonical encoding mismatch: %w", ErrState)
		}
		return Snapshot{}, ErrState
	}
	if err := validate(e.State); err != nil {
		return Snapshot{}, err
	}
	return e.State, nil
}

// openExistingPrivate validates the descriptor as well as the path. Restore
// must not create a replacement file or initialize an existing empty file.
func openExistingPrivate(path string) (*os.File, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Mode().Perm()&0077 != 0 || before.Size() == 0 {
		return nil, errors.New("ledger file not private, regular and nonempty")
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) || !after.Mode().IsRegular() || after.Mode().Perm()&0077 != 0 || after.Size() == 0 {
		_ = f.Close()
		return nil, errors.New("ledger descriptor does not match private existing file")
	}
	return f, nil
}

// OpenDiskStore never initializes or replaces an existing ledger on create,
// and never treats a missing/corrupt snapshot as empty on restore. The path
// must be in a private, already provisioned local directory. Only explicit
// new-account provisioning may set create=true.
func OpenDiskStore(path, account string, limits Limits, create bool, lockTimeout time.Duration) (*DiskStore, error) {
	if path == "" || account == "" || !utf8.ValidString(account) || len(account) > 256 || !validLimits(limits) || lockTimeout <= 0 {
		return nil, ErrState
	}
	// Give bbolt the actual exclusively created file, or an existing file
	// opened without O_CREATE. Do not initialize a zero-length restore.
	// The enclosing directory must still be private and trusted.
	db, err := bbolt.Open(path, 0600, &bbolt.Options{
		Timeout: lockTimeout,
		OpenFile: func(name string, flag int, mode os.FileMode) (*os.File, error) {
			if create {
				return os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, mode)
			}
			return openExistingPrivate(name)
		},
	})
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
		raw, err := encodeSnapshot(s)
		if err != nil {
			return err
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
