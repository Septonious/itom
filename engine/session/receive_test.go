package session

import (
	"bytes"
	"errors"
	"io"
	"math/rand"
	"sync"
	"testing"
)

func buffer(t *testing.T, window uint64, segments int) (*ReceiveBuffer, *ReceiveBudget) {
	t.Helper()
	b, e := NewReceiveBudget(window)
	if e != nil {
		t.Fatal(e)
	}
	r, e := NewReceiveBuffer(window, segments, b)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(r.Reset)
	return r, b
}
func put(t *testing.T, r *ReceiveBuffer, offset uint64, data []byte, want uint64) {
	t.Helper()
	n, e := r.Insert(offset, data)
	if e != nil || n != want {
		t.Fatalf("insert offset=%d got %d,%v want %d", offset, n, e, want)
	}
}
func TestReceiveOutOfOrderAndApplicationCredit(t *testing.T) {
	r, b := buffer(t, 16, 16)
	put(t, r, 4, []byte("efgh"), 4)
	put(t, r, 2, []byte("cdef"), 2)
	put(t, r, 2, []byte("cdef"), 0)
	if n, e := r.Read(make([]byte, 8)); n != 0 || !errors.Is(e, ErrGap) {
		t.Fatal(n, e)
	}
	if b.Used() != 6 || r.Status().Consumed != 0 || r.Status().WindowLimit != 16 {
		t.Fatal(r.Status())
	}
	put(t, r, 0, []byte("abcd"), 2)
	out := make([]byte, 8)
	n, e := r.Read(out)
	if e != nil || n != 8 || string(out) != "abcdefgh" || b.Used() != 0 || r.Status().WindowLimit != 24 {
		t.Fatal(n, e, string(out), r.Status())
	}
	put(t, r, 0, []byte("abcdefgh"), 0)
}
func TestReceiveConflictAtomic(t *testing.T) {
	r, b := buffer(t, 16, 16)
	put(t, r, 3, []byte("def"), 3)
	before := r.Status()
	if _, e := r.Insert(0, []byte("abcXefg")); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if r.Status() != before || b.Used() != 3 {
		t.Fatal("conflict mutated state")
	}
	put(t, r, 0, []byte("abcdefg"), 4)
	got := make([]byte, 7)
	if n, e := r.Read(got); n != 7 || e != nil || string(got) != "abcdefg" {
		t.Fatal(n, e, string(got))
	}
}
func TestReceiveFinalOffsetAndReset(t *testing.T) {
	r, b := buffer(t, 16, 16)
	put(t, r, 3, []byte("def"), 3)
	if e := r.Finish(6); e != nil {
		t.Fatal(e)
	}
	if e := r.Finish(7); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e := r.Insert(6, []byte("g")); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	put(t, r, 0, []byte("abc"), 3)
	dst := make([]byte, 2)
	var got []byte
	for {
		n, e := r.Read(dst)
		got = append(got, dst[:n]...)
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	if string(got) != "abcdef" || b.Used() != 0 {
		t.Fatal(string(got), b.Used())
	}
	r.Reset()
	r.Reset()
	if _, e := r.Read(dst); !errors.Is(e, ErrReset) {
		t.Fatal(e)
	}
}
func TestReceiveSharedBudgetAndSegmentBound(t *testing.T) {
	b, e := NewReceiveBudget(12)
	if e != nil {
		t.Fatal(e)
	}
	r, e := NewReceiveBuffer(6, 2, b)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Reset()
	q, e := NewReceiveBuffer(6, 2, b)
	if e != nil {
		t.Fatal(e)
	}
	defer q.Reset()
	if _, e = NewReceiveBuffer(1, 2, b); !errors.Is(e, ErrBudget) {
		t.Fatal("overcommitted window", e)
	}
	if b.Committed() != 12 {
		t.Fatal(b.Committed())
	}
	put(t, r, 0, []byte("abcd"), 4)
	put(t, q, 0, []byte("efgh"), 4)
	put(t, q, 0, []byte("efgh"), 0)
	put(t, q, 4, []byte("i"), 1)
	put(t, q, 5, []byte("j"), 1)
	if b.Used() != 10 {
		t.Fatal(b.Used())
	}
	q.Reset()
	r.Reset()
	if b.Used() != 0 || b.Committed() != 0 {
		t.Fatal(b.Used(), b.Committed())
	}
}
func TestReceiveSegmentLimitPreservesLeadingProgress(t *testing.T) {
	r, b := buffer(t, 16, 3)
	put(t, r, 4, []byte("e"), 1)
	put(t, r, 8, []byte("i"), 1)
	if _, e := r.Insert(12, []byte("m")); !errors.Is(e, ErrBudget) {
		t.Fatal("out-of-order consumed progress slot", e)
	}
	put(t, r, 0, []byte("abcd"), 4)
	dst := make([]byte, 16)
	n, e := r.Read(dst)
	if n != 5 || e != nil || string(dst[:n]) != "abcde" {
		t.Fatal(n, e, string(dst[:n]))
	}
	put(t, r, 5, []byte("fgh"), 3)
	n, e = r.Read(dst)
	if n != 4 || e != nil || string(dst[:n]) != "fghi" || b.Used() != 0 {
		t.Fatal(n, e, b.Used())
	}
}
func TestReceiveWindowOverflowAndTrim(t *testing.T) {
	r, _ := buffer(t, 8, 8)
	if _, e := r.Insert(^uint64(0), []byte("x")); !errors.Is(e, ErrWindow) {
		t.Fatal(e)
	}
	if _, e := r.Insert(7, []byte("xy")); !errors.Is(e, ErrWindow) {
		t.Fatal(e)
	}
	put(t, r, 0, []byte("abcd"), 4)
	if _, e := r.Read(make([]byte, 3)); e != nil {
		t.Fatal(e)
	}
	put(t, r, 1, []byte("bcdef"), 2)
	dst := make([]byte, 3)
	if n, e := r.Read(dst); n != 3 || e != nil || string(dst) != "def" {
		t.Fatal(n, e, string(dst))
	}
}
func TestReceiveRandomPermutationsAndDuplicates(t *testing.T) {
	for seed := int64(0); seed < 20; seed++ {
		r, b := buffer(t, 1024, 256)
		want := make([]byte, 1024)
		rng := rand.New(rand.NewSource(seed))
		_, _ = rng.Read(want)
		order := rng.Perm(64)
		for _, i := range order {
			from := i * 16
			put(t, r, uint64(from), want[from:from+16], 16)
			put(t, r, uint64(from), want[from:from+16], 0)
		}
		if e := r.Finish(1024); e != nil {
			t.Fatal(e)
		}
		got := make([]byte, 1024)
		n, e := r.Read(got)
		if n != len(want) || e != nil || !bytes.Equal(got, want) || b.Used() != 0 {
			t.Fatal(seed, n, e)
		}
	}
}
func TestReceiveConcurrentDisjointFragments(t *testing.T) {
	r, b := buffer(t, 256, 256)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			want := bytes.Repeat([]byte{byte(i)}, 4)
			n, e := r.Insert(uint64(i*4), want)
			if n != 4 || e != nil {
				t.Errorf("%d %d %v", i, n, e)
			}
		}(i)
	}
	wg.Wait()
	out := make([]byte, 256)
	if n, e := r.Read(out); n != 256 || e != nil {
		t.Fatal(n, e)
	}
	for i, v := range out {
		if v != byte(i/4) {
			t.Fatal(i, v)
		}
	}
	if b.Used() != 0 {
		t.Fatal(b.Used())
	}
}

// Model-check unique coverage and exact reconstruction under arbitrary local
// overlap patterns. The reference receives no network data in this test.
func FuzzReceiveOverlap(f *testing.F) {
	f.Add([]byte("abcdefghij"), []byte{2, 4, 0, 3, 7, 5})
	f.Add([]byte("a"), []byte{0, 1, 0, 1})
	f.Fuzz(func(t *testing.T, payload, pattern []byte) {
		if len(payload) == 0 || len(payload) > 1024 || len(pattern) > 2048 {
			return
		}
		r, b := buffer(t, uint64(len(payload)), 1024)
		seen := make([]bool, len(payload))
		for i := 0; i+1 < len(pattern); i += 2 {
			from := int(pattern[i]) % len(payload)
			n := 1 + int(pattern[i+1])%(len(payload)-from)
			unique := 0
			for j := from; j < from+n; j++ {
				if !seen[j] {
					unique++
					seen[j] = true
				}
			}
			put(t, r, uint64(from), payload[from:from+n], uint64(unique))
			if b.Used() != r.Status().Queued {
				t.Fatal("budget disagrees with unique buffered bytes")
			}
		}
		missing := 0
		for _, yes := range seen {
			if !yes {
				missing++
			}
		}
		put(t, r, 0, payload, uint64(missing))
		if e := r.Finish(uint64(len(payload))); e != nil {
			t.Fatal(e)
		}
		got := make([]byte, len(payload))
		n, e := r.Read(got)
		if e != nil || n != len(payload) || !bytes.Equal(got, payload) || b.Used() != 0 {
			t.Fatal("reconstruction or credit mismatch", n, e)
		}
		r.Reset()
		if b.Committed() != 0 {
			t.Fatal("window reservation leaked")
		}
	})
}

func TestReceiveReusesMetadataAfterDrain(t *testing.T) {
	r, b := buffer(t, 16<<10, 16)
	chunk := make([]byte, 1024)
	dst := make([]byte, 16<<10)
	var offset uint64
	allocations := testing.AllocsPerRun(100, func() {
		for i := 15; i >= 0; i-- {
			chunk[0] = byte(i)
			n, err := r.Insert(offset+uint64(i*1024), chunk)
			if err != nil || n != 1024 {
				t.Fatal(n, err)
			}
		}
		n, err := r.Read(dst)
		if err != nil || n != len(dst) || b.Used() != 0 {
			t.Fatal(n, err, b.Used())
		}
		for i := 0; i < 16; i++ {
			if dst[i*1024] != byte(i) {
				t.Fatal("out of order or aliased payload")
			}
		}
		offset += uint64(n)
	})
	// Each insertion owns one payload copy. A drained batch can reuse the
	// descriptor storage on its next cycle.
	if allocations > 16 {
		t.Fatalf("%.1f allocations for 16 fragments", allocations)
	}
}
