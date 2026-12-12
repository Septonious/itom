package session

import (
	"bytes"
	"io"
	"testing"
)

func TestReceivePartialReadStorage(t *testing.T) {
	const size, tail = 1 << 20, 1024
	for _, step := range []int{size - tail, 4096} {
		r, budget := buffer(t, size, 1)
		input := bytes.Repeat([]byte{0x5a}, size)
		put(t, r, 0, input, size)
		clear(input)
		original := r.parts[0].data
		dst := make([]byte, step)
		for left := size - tail; left > 0; {
			want := min(left, step)
			if n, err := r.Read(dst[:want]); err != nil || n != want {
				t.Fatal(n, err)
			}
			left -= want
		}
		if budget.Used() != tail || budget.Committed() != size || r.Status().Queued != tail {
			t.Fatal("incorrect credit", r.Status())
		}
		if &original[size-tail] == &r.parts[0].data[0] {
			t.Errorf("step %d retains original %d-byte allocation for %d bytes", step, size, tail)
		}
		if _, err := r.Insert(size-tail, []byte{0}); err != ErrConflict {
			t.Fatal("overlap lost", err)
		}
		if err := r.Finish(size); err != nil {
			t.Fatal(err)
		}
		if n, err := r.Read(dst); n != tail || err != nil || !bytes.Equal(dst[:n], bytes.Repeat([]byte{0x5a}, tail)) {
			t.Fatal("tail corrupted", n, err)
		}
		if n, err := r.Read(dst); n != 0 || err != io.EOF {
			t.Fatal(n, err)
		}
		r.Reset()
		if budget.Used() != 0 || budget.Committed() != 0 {
			t.Fatal("leaked credit")
		}
	}
}

// A merge replaces the head allocation. A small subsequent read must not
// cause an unnecessary second copy based on the old allocation's prefix.
func TestReceivePartialReadAcrossMerge(t *testing.T) {
	const size = 128 << 10
	r, _ := buffer(t, size, 1)
	put(t, r, 0, make([]byte, size), size)
	dst := make([]byte, size*2/3)
	if n, err := r.Read(dst); err != nil || n != len(dst) {
		t.Fatal(n, err)
	}
	put(t, r, size, []byte{7}, 1)
	head := r.parts[0].data
	if n, err := r.Read(dst[:20<<10]); err != nil || n != 20<<10 {
		t.Fatal(n, err)
	}
	if &r.parts[0].data[0] != &head[20<<10] {
		t.Fatal("obsolete prefix was counted after merge")
	}
	if n, err := r.Read(dst); err != nil || n != len(head)-20<<10 || dst[n-1] != 7 {
		t.Fatal(n, err)
	}
}

func BenchmarkReceivePartialTail(b *testing.B) {
	const size = 1 << 20
	budget, err := NewReceiveBudget(size)
	if err != nil {
		b.Fatal(err)
	}
	r, err := NewReceiveBuffer(size, 1, budget)
	if err != nil {
		b.Fatal(err)
	}
	defer r.Reset()
	input, dst := make([]byte, size), make([]byte, size-1024)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := r.Insert(uint64(i)*size, input); err != nil {
			b.Fatal(err)
		}
		if n, err := r.Read(dst); n != len(dst) || err != nil {
			b.Fatal(n, err)
		}
		if n, err := r.Read(dst); n != 1024 || err != nil {
			b.Fatal(n, err)
		}
	}
}
