package retention

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Run only as an external study. The database seed is written outside the
// measured interval and reopened through the ordinary canonical reader.
func TestLocalCommitCost(t *testing.T) {
	for _, slots := range []int{1, 8, 64} {
		t.Run(fmt.Sprint(slots), func(t *testing.T) {
			s := validationFixture(slots, "complete")
			last := &s.Generations[slots-1]
			last.Records = nil
			s.Next -= GenerationMessages
			path := filepath.Join(t.TempDir(), "fixture.db")
			openDB := func(create bool) *DiskStore {
				db, err := OpenDiskStore(path, s.Account, s.Limits, create, time.Second)
				must(t, err)
				return db
			}
			db := openDB(true)
			defer func() {
				if db != nil {
					_ = db.Close()
				}
			}()
			must(t, db.Ledger().persist(s))
			must(t, db.Close())
			db = openDB(false)
			l := db.Ledger()
			if !reflect.DeepEqual(l.Snapshot(), s) {
				t.Fatal("seed mismatch")
			}
			var span [3 * GenerationMessages]time.Duration
			measure := func(index int, f func() error) {
				begin := time.Now()
				err := f()
				span[index] = time.Since(begin)
				must(t, err)
			}
			before := db.db.Stats()
			for i := range GenerationMessages {
				id := s.Next
				uid := uint32(i + 1)
				measure(i*3, func() error {
					got, err := l.Reserve(last.Slot, 4096, false)
					if err == nil && got != id {
						t.Fatal("unexpected reservation")
					}
					return err
				})
				receipt := func() error { return l.Receive(last.Slot, id, uid) }
				tag := func() error { return l.Confirm(last.Slot, id, uid) }
				if i%2 == 1 {
					receipt, tag = tag, receipt
				}
				measure(i*3+1, receipt)
				measure(i*3+2, tag)
				s.Next++
				last.Records = append(last.Records, Record{ID: id, Bytes: 4096, Terminal: true, Received: true, UID: uid, ReceiptUID: uid})
			}
			after := db.db.Stats()
			diff := after.Sub(&before)
			if !reflect.DeepEqual(l.Snapshot(), s) {
				t.Fatal("commit mismatch")
			}
			must(t, db.Close())
			db = openDB(false)
			if !reflect.DeepEqual(db.Ledger().Snapshot(), s) {
				t.Fatal("restart mismatch")
			}
			must(t, db.Close())
			db = nil
			st, err := os.Stat(path)
			must(t, err)
			t.Logf("COMMIT records=%d write_ns=%d file=%d", slots*GenerationMessages, diff.TxStats.GetWriteTime(), st.Size())
			for i, v := range span {
				t.Logf("COST index=%d ns=%d", i, v)
			}
		})
	}
}
