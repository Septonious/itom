package pool

import (
	"itom.local/core/wire"
	"testing"
)

func TestBudgetRetainedUntilConfirmedClean(t *testing.T) {
	const user = "12345678"
	limit := Amount{1024, 8}
	g, err := New(7, []Account{{ID: "a", Provider: "fixture", DataLimit: limit, UserShares: map[string]Amount{user: limit}}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 128; i++ {
		grant, err := g.Issue(user, wire.ID{byte(i)}, "a", limit)
		if err != nil {
			t.Fatal(err)
		}
		used := Amount{512, 3}
		if err := g.Usage(grant.Token, used); err != nil {
			t.Fatal(err)
		}
		if err := g.Close(grant.Token, used); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Issue(user, wire.ID{1}, "a", limit); err != ErrLimit {
			t.Fatal("unconfirmed reuse", err)
		}
		if err := g.Clean(grant.Token, used); err != nil {
			t.Fatal(err)
		}
		if err := g.Check(); err != nil || len(g.Outstanding()) != 0 {
			t.Fatal(err)
		}
	}
}
func TestFairBlockedCallerHasNoAccumulatedTurn(t *testing.T) {
	a, b := "12345678", "87654321"
	f, err := NewFair([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	costs := map[string]uint64{a: 32768}
	for range 64 {
		if user, ok := f.Next(costs); !ok || user != a {
			t.Fatal(user)
		}
	}
	costs[b] = 32768
	n := 0
	for range 128 {
		user, ok := f.Next(costs)
		if !ok {
			t.Fatal("missed turn")
		}
		if user == b {
			n++
		}
	}
	if n != 64 {
		t.Fatal("unequal grant count", n)
	}
}
