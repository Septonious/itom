package servercfg

import (
	"testing"

	"itom.local/mailstream/v160"
)

func TestCompactUserIdentityContract(t *testing.T) {
	c, err := New("fixture")
	if err != nil {
		t.Fatal(err)
	}
	u, err := c.AddUser("first")
	if err != nil || !v160.UserID(u.ID).Valid() {
		t.Fatal(u.ID, err)
	}
	if err = c.RemoveUser(u.ID); err != nil {
		t.Fatal(err)
	}
	next, err := c.AddUser("second")
	if err != nil || !v160.UserID(next.ID).Valid() || next.ID == u.ID {
		t.Fatal(next.ID, err)
	}
	for _, invalid := range []string{"12345678", "abc", "abcde", "a-b_", u.ID} {
		changed := c
		changed.Users = append([]User(nil), c.Users...)
		changed.Users[0].ID = invalid
		if changed.Validate() == nil {
			t.Fatalf("accepted invalid or retired identity %q", invalid)
		}
	}
	for _, valid := range []string{"0000", "aA9z", "Z8b0"} {
		if valid == u.ID {
			continue
		}
		changed := c
		changed.Users = append([]User(nil), c.Users...)
		changed.Users[0].ID = valid
		if err = changed.Validate(); err != nil {
			t.Fatalf("rejected compact identity %q: %v", valid, err)
		}
	}
}
