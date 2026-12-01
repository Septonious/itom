package servercfg

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"itom.local/core/mailbox"
	"itom.local/mailstream/v160"
)

// The configured identity ceiling is distinct from online-session admission.
// Ten configured users need a sufficient explicit physical socket budget in
// the transitional carrier. Do not silently increase the provider's limits.
func TestRC5CanonicalUserIdentityAndCapacity(t *testing.T) {
	c, err := New("fixture")
	if err != nil {
		t.Fatal(err)
	}
	c.Transport = Transport{AccountSessions: 80, EndpointConnections: 1024}
	c.Accounts = []Account{{ID: "a", Mail: mailbox.Config{Host: "fixture.invalid", Port: 993, TLS: "tls", Username: "fixture", Password: "fixture-only"}}}
	seen := map[string]bool{}
	for range MaxUsers {
		u, err := c.AddUser("fixture")
		if err != nil || !v160.UserID(u.ID).Valid() || seen[u.ID] {
			t.Fatalf("invalid user: %v", err)
		}
		seen[u.ID] = true
	}
	if _, err := c.AddUser("excess"); !errors.Is(err, ErrConfig) || len(c.Users) != MaxUsers {
		t.Fatal("accepted eleventh user or mutated config")
	}
	if c.TransportForUsers().Participants != MaxUsers {
		t.Fatal("wrong participant count")
	}
	u := c.Users[0]
	link, err := c.AndroidLink(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(link, "itom://import#"))
	if err != nil {
		t.Fatal(err)
	}
	var invite struct {
		Profile struct {
			User string `json:"user_id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(raw, &invite); err != nil || invite.Profile.User != u.ID {
		t.Fatal("invitation lost canonical user ID", err)
	}
	for _, invalid := range []string{"12345678", "a7K", "a7K9x", "a-K9", "é7K9", ""} {
		bad := c
		bad.Users = append([]User(nil), c.Users...)
		bad.Users[0].ID = invalid
		if bad.Validate() == nil {
			t.Fatalf("accepted invalid user ID %q", invalid)
		}
	}
	if err := c.RemoveUser(u.ID); err != nil {
		t.Fatal(err)
	}
	next, err := c.AddUser("replacement")
	if err != nil || seen[next.ID] {
		t.Fatal("retired user identity reused", err)
	}
}

func TestRC5UserAdmissionFailureDoesNotMutateConfig(t *testing.T) {
	c, err := New("fixture")
	if err != nil {
		t.Fatal(err)
	}
	c.Transport = Transport{AccountSessions: 2}
	if _, err := c.AddUser("first"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddUser("second"); err == nil || len(c.Users) != 1 {
		t.Fatal("over-budget add must fail atomically")
	}
}
