package mailstream

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRC7CompactDiscoveryPartialWarm(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 3)
	accounts[2].Password = "wrong"
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	d, err := OpenCompactDiscovery(ctx, r, accounts, 3)
	compactMust(t, err)
	defer d.Close()
	if s := d.Snapshot(); s.Accounts != 3 || s.Ready != 2 {
		t.Fatalf("partial warm state: %d/%d", s.Ready, s.Accounts)
	}
}
