package tunnel

import (
	"fmt"
	"testing"

	"itom.local/core/servercfg"
	"itom.local/mailstream"
	"itom.local/mailstream/v160"
)

func TestCompactSessionNegotiatedAccountCeiling(t *testing.T) {
	accounts := make([]mailstream.MailAccount, 15)
	for i := range accounts {
		accounts[i].ID = fmt.Sprintf("a%02d", i+1)
	}
	a := newCompactAdmission(accounts, servercfg.Transport{AccountSessions: 16, EndpointConnections: 128})
	for i, requested := range []int{3, 5, 10, 15} {
		key := v160.Key{User: "a7K9", Session: v160.SessionID(i+1)}
		cancel, err := a.reserve(key, "a01")
		if err != nil {
			t.Fatal(err)
		}
		ids, cap, release, err := a.acquireLimited(key, "a01", requested)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if cap != requested || len(ids) != min(8, requested) {
			t.Fatalf("requested=%d effective=%d initial=%v", requested, cap, ids)
		}
		for n := len(ids); n < requested; n++ {
			if a.reserveNext(key, true) == "" {
				t.Fatalf("grant stopped at %d below cap %d", n, requested)
			}
		}
		if id := a.reserveNext(key, true); id != "" {
			t.Fatalf("grant exceeded cap: %s", id)
		}
		release()
		if _, ok := a.caps[key]; ok {
			t.Fatal("session ceiling leaked after release")
		}
	}
	a.limits.MaxGrantAccounts = 9
	key := v160.Key{User: "a7K9", Session: 9}
	cancel, err := a.reserve(key, "a01")
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	ids, cap, release, err := a.acquireLimited(key, "a01", 15)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if cap != 9 || len(ids) != 8 {
		t.Fatalf("server cap not negotiated: %d %v", cap, ids)
	}
	if a.reserveNext(key, true) == "" || a.reserveNext(key, true) != "" {
		t.Fatal("server cap bypass")
	}
}

