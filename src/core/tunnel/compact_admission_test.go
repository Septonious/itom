package tunnel

import (
	"errors"
	"fmt"
	"itom.local/core/servercfg"
	"itom.local/mailstream"
	"itom.local/mailstream/v160"
	"testing"
)

func TestCompactAdmissionPrefersUnusedAccounts(t *testing.T) {
	accounts := make([]mailstream.MailAccount, 15)
	for i := range accounts {
		accounts[i].ID = fmt.Sprintf("a%02d", i+1)
	}
	a := newCompactAdmission(accounts, servercfg.Transport{AccountSessions: 16, EndpointConnections: 128})
	first := v160.Key{User: "a7K9", Session: 1}
	second := v160.Key{User: "b8L0", Session: 2}
	admit := func(k v160.Key, id string) ([]string, func(), error) {
		release, e := a.reserve(k, id)
		if e != nil {
			return nil, nil, e
		}
		defer release()
		return a.acquire(k, id)
	}
	grant, release, e := admit(first, "a01")
	if e != nil || len(grant) != 8 {
		t.Fatalf("first grant %v: %v", grant, e)
	}
	defer release()
	if _, _, e = admit(second, "a01"); !errors.Is(e, mailstream.ErrBusy) {
		t.Fatalf("shared bootstrap should retry: %v", e)
	}
	grant, releaseSecond, e := admit(second, "a09")
	if e != nil || len(grant) != 7 {
		t.Fatalf("second grant %v: %v", grant, e)
	}
	defer releaseSecond()
	for i, id := range grant {
		if id != accounts[i+8].ID {
			t.Fatalf("shared grant %v", grant)
		}
	}
	if id := a.reserveNext(second, false); id != "" {
		t.Fatalf("idle user borrowed %q", id)
	}
	if id := a.reserveNext(first, true); id != "a09" {
		t.Fatalf("expected sequential sharing under load, got %q", id)
	}
	release()
	if id := a.reserveNext(second, false); id != "a01" {
		t.Fatalf("did not recover baseline on unused account, got %q", id)
	}
	a.limits.MaxGrantAccounts = 8
	if id := a.reserveNext(second, true); id != "" {
		t.Fatalf("exceeded configured grant cap with %q", id)
	}
}
