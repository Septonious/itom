package session

import (
	"bytes"
	"errors"
	"sync"
	"testing"
)

func sender(t *testing.T, w uint64) *SendCredit {
	t.Helper()
	s, e := NewSendCredit(w)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestSendReceiptDoesNotReturnApplicationCredit(t *testing.T) {
	s := sender(t, 8)
	at, e := s.Reserve(8)
	if e != nil || at != 0 {
		t.Fatal(at, e)
	}
	if e = s.Published(8); e != nil {
		t.Fatal(e)
	}
	if e = s.Received(8); e != nil {
		t.Fatal(e)
	}
	if s.Status().Available != 0 {
		t.Fatal(s.Status())
	}
	if _, e = s.Reserve(1); !errors.Is(e, ErrCredit) {
		t.Fatal(e)
	}
	if e = s.Consumed(3); e != nil {
		t.Fatal(e)
	}
	at, e = s.Reserve(3)
	if e != nil || at != 8 {
		t.Fatal(at, e)
	}
	if s.Status().Available != 0 {
		t.Fatal(s.Status())
	}
}
func TestSendRejectsUnpublishedProgressAndStaleReports(t *testing.T) {
	s := sender(t, 16)
	if _, e := s.Reserve(8); e != nil {
		t.Fatal(e)
	}
	before := s.Status()
	for _, f := range []func(uint64) error{s.Received, s.Consumed} {
		if e := f(1); !errors.Is(e, ErrProgress) {
			t.Fatal(e)
		}
	}
	if s.Status() != before {
		t.Fatal("bad progress changed ledger")
	}
	if e := s.Published(8); e != nil {
		t.Fatal(e)
	}
	if e := s.Consumed(6); e != nil {
		t.Fatal(e)
	}
	if e := s.Received(3); e != nil {
		t.Fatal(e)
	}
	if e := s.Consumed(2); e != nil {
		t.Fatal(e)
	}
	if e := s.Received(1); e != nil {
		t.Fatal(e)
	}
	if x := s.Status(); x.Consumed != 6 || x.Received != 3 || x.Available != 14 {
		t.Fatal(x)
	}
	s.Reset()
	if _, e := s.Reserve(1); !errors.Is(e, ErrReset) {
		t.Fatal(e)
	}
	if s.Status().Available != 0 {
		t.Fatal(s.Status())
	}
}
func TestSendConcurrentReservationsUnique(t *testing.T) {
	s := sender(t, 64)
	out := make(chan uint64, 100)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			at, e := s.Reserve(1)
			if e == nil {
				out <- at
			} else if !errors.Is(e, ErrCredit) {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	close(out)
	seen := map[uint64]bool{}
	for at := range out {
		if seen[at] {
			t.Fatal("duplicate", at)
		}
		seen[at] = true
	}
	if len(seen) != 64 {
		t.Fatal(len(seen))
	}
}
func TestSendReceiveSeparateDeliveryAndConsumption(t *testing.T) {
	s := sender(t, 8)
	r, b := buffer(t, 8, 8)
	payload := []byte("abcdefgh")
	at, e := s.Reserve(8)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Published(8); e != nil {
		t.Fatal(e)
	}
	put(t, r, at+4, payload[4:], 4)
	put(t, r, at, payload[:4], 4)
	if e = s.Received(8); e != nil {
		t.Fatal(e)
	}
	if s.Status().Available != 0 || b.Used() != 8 {
		t.Fatal(s.Status(), b.Used())
	}
	dst := make([]byte, 3)
	n, e := r.Read(dst)
	if e != nil || n != 3 || !bytes.Equal(dst, payload[:3]) {
		t.Fatal(n, e, dst)
	}
	if e = s.Consumed(r.Status().Consumed); e != nil {
		t.Fatal(e)
	}
	if s.Status().Available != 3 || b.Used() != 5 {
		t.Fatal(s.Status(), b.Used())
	}
	at, e = s.Reserve(3)
	if e != nil || at != 8 {
		t.Fatal(at, e)
	}
	if e = s.Published(11); e != nil {
		t.Fatal(e)
	}
	put(t, r, 8, []byte("ijk"), 3)
	got := make([]byte, 8)
	n, e = r.Read(got)
	if n != 8 || e != nil || string(got) != "defghijk" {
		t.Fatal(n, e, string(got))
	}
	if e = s.Consumed(r.Status().Consumed); e != nil {
		t.Fatal(e)
	}
	if s.Status().Available != 8 || b.Used() != 0 {
		t.Fatal(s.Status(), b.Used())
	}
}
