package mailstream

import "testing"

func TestBootstrapReplyPrefersListeningAccount(t *testing.T) {
	id := SessionID{1}
	l := &IMAPLink{ctx: t.Context(), receivedRoutes: make(map[receivedRoute]string)}
	for _, name := range []string{"a", "b", "c"} {
		l.accounts = append(l.accounts, &mailAccountState{link: l, ready: true, config: MailAccount{ID: name}, fast: make(chan mailWork, 4)})
	}
	check := func(kind byte, session SessionID, want string) {
		t.Helper()
		a, err := l.sendClassMode(t.Context(), header(kind, session, 0), true, nil, false, false, false)
		if err != nil {
			t.Fatal(err)
		}
		if a.config.ID != want {
			t.Errorf("kind %d sent on %s, want %s", kind, a.config.ID, want)
		}
	}
	// A cold phone has a single reader. READY must not advance the reply
	// to the second account merely because ACCEPT used the first one.
	l.note("received", "a", header(hello, id, 0), 0, true)
	check(accept, id, "a")
	l.note("received", "a", header(sealed, id, 0), 0, true)
	check(sealed, id, "a")
	// On recovery the listening account can change.
	l.note("received", "b", header(hello, id, 0), 0, true)
	check(accept, id, "b")
	l.note("received", "b", header(sealed, id, 0), 0, true)
	l.accounts[1].writerRecovering = true
	check(sealed, id, "c")
	l.accounts[1].writerRecovering = false
	check(sealed, SessionID{2}, "b") // ordinary rotation, unrelated session
	if len(l.peers) != 0 || l.peerSession != (SessionID{}) {
		t.Fatal("route hint treated as peer proof")
	}
}
