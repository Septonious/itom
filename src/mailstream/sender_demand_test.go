package mailstream

import (
	"testing"
	"time"
)

func TestRC3SenderDemandAuthenticatedReportOrdering(t *testing.T) {
	now := time.Unix(100, 0)
	s := &Session{server: true}
	first := SenderDemand{Delivered: 46080724, Retries: 160, Unsent: 26950146, Queued: 6785851}
	if err := s.observeSenderDemand(5, first.encode(), now); err != nil {
		t.Fatal(err)
	}
	second := SenderDemand{Delivered: 59843420, Retries: 186, Unsent: 18546690, Queued: 4654198}
	if err := s.observeSenderDemand(6, second.encode(), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := s.observeSenderDemand(5, first.encode(), now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if s.peerUpload.Sequence != 6 || s.peerUpload.Delivered != second.Delivered || !s.peerUploadAt.Equal(now.Add(time.Second)) {
		t.Fatal("stale report replaced fresh counters")
	}
	if err := s.observeSenderDemand(7, first.encode(), now); err == nil {
		t.Fatal("accepted counter rollback")
	}
	second.Unsent = maxPendingBytes + 1
	if err := s.observeSenderDemand(8, second.encode(), now); err == nil {
		t.Fatal("accepted oversized pending report")
	}
	if _, err := decodeSenderDemand(0, first.encode()); err == nil {
		t.Fatal("accepted zero sequence")
	}
}
