package main

import (
	"errors"
	"testing"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

type readerSession struct {
	imapserver.Session
	err error
}

func (s *readerSession) Fetch(*imapserver.FetchWriter, imap.NumSet, *imap.FetchOptions) error {
	return s.err
}
func (s *readerSession) Close() error    { return nil }
func (s *readerSession) Unselect() error { return nil }

func TestLiveControlReaders(t *testing.T) {
	stats := &counts{live: map[string]int{}, commands: map[string]uint64{}, controlReaders: map[string]int{}}
	base := &readerSession{}
	s := session{Session: base, counts: stats, user: "a09", selectedFolder: "abcd-CU-123456-A"}
	body := &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{{Peek: true}}}
	fetch := func(s *session, o *imap.FetchOptions) {
		t.Helper()
		if err := s.Fetch(nil, imap.UIDSet{}, o); err != base.err {
			t.Fatal(err)
		}
	}
	fetch(&s, body) // client socket
	s.serverSide = true
	fetch(&s, &imap.FetchOptions{})
	base.err = errors.New("failed FETCH")
	fetch(&s, body)
	base.err = nil
	other := s
	other.selectedFolder = "abcd-DU-123456-A"
	fetch(&other, body)
	if len(stats.controlReaders) != 0 {
		t.Fatal("only successful server CONTROL body fetches count")
	}
	duplicate := s
	fetch(&s, body)
	fetch(&s, body)
	fetch(&duplicate, body)
	if len(stats.controlReaders) != 1 || stats.controlReaders[s.user] != 2 {
		t.Fatal("expected one distinct account with two live readers")
	}
	if err := s.Unselect(); err != nil || len(stats.controlReaders) != 1 {
		t.Fatal("lost the remaining reader")
	}
	if err := duplicate.Close(); err != nil || len(stats.controlReaders) != 0 {
		t.Fatal("counted closed reader")
	}
}
