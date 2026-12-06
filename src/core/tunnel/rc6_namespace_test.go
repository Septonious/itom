package tunnel

import (
	"crypto/sha256"
	"encoding/hex"
	"itom.local/core/servercfg"
	"testing"
)

func TestRC6RecoveryNamespaceDiffersFromHistorical(t *testing.T) {
	c, err := servercfg.New("fixture")
	if err != nil {
		t.Fatal(err)
	}
	u, err := c.AddUser("fixture")
	if err != nil {
		t.Fatal(err)
	}
	p := servercfg.Profile{Server: c.Server, User: u}
	b := append(append([]byte("ITOM-mailstream-profile\x00"), p.Server[:]...), []byte("\x00"+p.User.ID)...)
	digest := sha256.Sum256(b)
	id := profileIdentity(p)
	if id == hex.EncodeToString(digest[:16]) || id != profileIdentity(p) {
		t.Fatal("recovery namespace not disjoint/stable")
	}
	p.User.ID = "99999999"
	if id == profileIdentity(p) {
		t.Fatal("distinct user shared namespace")
	}
}
