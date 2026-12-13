package tunnel

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

type fragmentedExit struct {
	net.Conn
	payload  []byte
	quantum  int
	deadline time.Time
	armed    int
	end      error
}

func (f *fragmentedExit) Read(p []byte) (int, error) {
	if len(f.payload) == 0 {
		return 0, f.end
	}
	n := copy(p, f.payload[:min(f.quantum, len(f.payload))])
	f.payload = f.payload[n:]
	return n, nil
}

func (f *fragmentedExit) SetReadDeadline(at time.Time) error {
	f.deadline = at
	if !at.IsZero() {
		f.armed++
	}
	return nil
}

func TestExitBurstFragmentation(t *testing.T) {
	// Approximate the field backlog geometry. Do not equate pending packets
	// with QUIC reads, or a record-count reduction with measured goodput.
	input := bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7, 8}, 128<<10)
	for _, fragment := range []int{1200, 2048, 8192, 32768} {
		src := &fragmentedExit{payload: input, quantum: fragment, end: io.EOF}
		var stats trafficCounters
		reader := &exitBurstReader{src: src, stats: &stats}
		buf := make([]byte, 32<<10)
		calls := 0
		offset := 0
		for {
			n, err := reader.Read(buf)
			if !src.deadline.IsZero() {
				t.Fatal("deadline leaked")
			}
			if n > 0 {
				if calls == 0 && n != fragment {
					t.Fatal("first read held")
				}
				if !bytes.Equal(input[offset:offset+n], buf[:n]) {
					t.Fatal("content")
				}
				calls++
				offset += n
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		raw := (len(input) + fragment - 1) / fragment
		t.Logf("%d-byte fragments: original %d writes, grouped %d", fragment, raw, calls)
		if int(stats.exitGatherAttempts.Load()) != src.armed || fragment == 2048 && int(stats.exitExtraReads.Load())+calls != raw {
			t.Fatal("incorrect gather diagnostics")
		}
		if offset != len(input) || calls > raw || fragment <= 8192 && calls > raw/2 || fragment >= 16384 && src.armed != 0 {
			t.Fatal(offset, calls, src.armed)
		}
	}
}

func TestExitBurstTimeoutAndReset(t *testing.T) {
	for _, end := range []error{os.ErrDeadlineExceeded, io.ErrUnexpectedEOF, io.EOF} {
		src := &fragmentedExit{payload: make([]byte, 2048), quantum: 1024, end: end}
		r := &exitBurstReader{src: src, last: time.Now(), bytes: 4096}
		n, e := r.Read(make([]byte, 32768))
		if n != 2048 || src.armed != 1 || !src.deadline.IsZero() || (end == os.ErrDeadlineExceeded && e != nil) || (end != os.ErrDeadlineExceeded && !errors.Is(e, end)) {
			t.Fatal(n, e)
		}
		src.payload = make([]byte, 91)
		r.last = time.Now().Add(-time.Second)
		if n, e := r.Read(make([]byte, 1024)); n != 91 || e != nil || src.armed != 1 {
			t.Fatal("isolated request held", n, e)
		}
	}
}

func TestExitBurstLiveDeadlineClears(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	r := &exitBurstReader{src: a, last: time.Now(), bytes: 4096}
	go func() { _, _ = b.Write(make([]byte, 1100)) }()
	n, e := r.Read(make([]byte, 4096))
	if n != 1100 || e != nil {
		t.Fatal(n, e)
	}
	go func() { _, _ = b.Write([]byte{7}) }()
	if n, e = a.Read(make([]byte, 1)); n != 1 || e != nil {
		t.Fatal("next read", n, e)
	}
}
