package mailstream

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRC3PhysicalBulkBalance(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 2)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	c, _ := compactIOPairGrant(t, ctx, accounts[0], reg, compactOwner(t, ctx, accounts[0], reg, false), strings.Join([]string{accounts[0].ID, accounts[1].ID}, ","))
	a := accounts[1]
	cr, client := c.candidate.owner.registry, c.candidate.owner.client
	compactMust(t, c.addAccount(compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), false))
	for i := range c.lanes {
		compactMust(t, c.writable(ctx, i, false))
	}
	c.tuning.physicalBulkBalance = true
	c.desktopControlPath = true
	c.writerBusy = make(map[int]compactWriterWork)
	c.writerBusy[0] = compactWriterReceipt
	for i := 1; i < len(c.lanes); i += 2 {
		c.lanes[i].sent = 1
		c.lanes[i].receiptRTT = 100 * time.Millisecond
	}
	c.nextPath[1] = 0
	got, err := c.chooseExcept(ctx, 1, false, nil, false)
	compactMust(t, err)
	if got != 3 {
		t.Fatal("bulk ignored CONTROL contention", got)
	}
	got, err = c.chooseExcept(ctx, 1, false, map[int]bool{3: true}, false)
	compactMust(t, err)
	if got != 1 {
		t.Fatal("soft cost prevented bulk admission", got)
	}
	c.nextPath[1] = 0
	got, err = c.chooseExcept(ctx, 1, false, nil, true)
	compactMust(t, err)
	if got != 1 {
		t.Fatal("small record ranking changed", got)
	}
	c.desktopControlPath = false
	c.nextPath[1] = 0
	got, err = c.chooseExcept(ctx, 1, false, nil, false)
	compactMust(t, err)
	if got != 1 {
		t.Fatal("cellular policy changed", got)
	}
}
