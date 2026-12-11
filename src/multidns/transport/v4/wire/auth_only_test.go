package wire

import (
	"bytes"
	"testing"
)

func TestAuthOnlyEnvelope(t *testing.T) {
	c := testContext()
	c.AuthOnly = true
	s, err := NewSender(c)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewReceiver(c)
	if err != nil {
		t.Fatal(err)
	}
	p := []byte{10, 1, 2, 3, 4}
	binding := []byte{1, 2, 3, 4}
	packet, err := s.SealBound(p, binding)
	if err != nil {
		t.Fatal(err)
	}
	if len(packet) != len(p)+Overhead || !bytes.Equal(packet[HeaderSize:len(packet)-TagSize], p) {
		t.Fatal("feedback is not plaintext with one tag")
	}
	modified := bytes.Clone(packet)
	modified[HeaderSize] ^= 1
	if _, err = r.OpenBound(modified, binding); err == nil {
		t.Fatal("accepted tampered plaintext")
	}
	if _, err = r.OpenBound(packet, []byte{1, 2, 3, 5}); err == nil {
		t.Fatal("accepted wrong request binding")
	}
	plain, err := r.OpenBound(packet, binding)
	if err != nil || !bytes.Equal(plain, p) {
		t.Fatal("valid packet rejected", err)
	}
	if _, err = r.OpenBound(packet, binding); err == nil {
		t.Fatal("accepted replay")
	}
	c.AuthOnly = false
	aead, err := NewReceiver(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = aead.OpenBound(packet, binding); err == nil {
		t.Fatal("encrypted receiver accepted auth-only mode")
	}
}
