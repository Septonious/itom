package mailstream

import (
	"context"
	"errors"
	"itom.local/mailstream/v160"
	"path/filepath"
	"testing"
	"time"
)

func TestRC3GroupInventoryRecoveryAtomic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	m := compactOwner(t, ctx, accounts[0], reg, true)
	fl, e := m.create(ctx, compactLease(t, reg, 1), v160.ControlUp, 0)
	compactMust(t, e)
	_, e = m.publish(ctx, fl, [][]byte{[]byte("known predecessor")}, false)
	compactMust(t, e)
	jobs := make([]*compactPipelineRequest, 2)
	for i, body := range [][]byte{[]byte("uncertain first"), []byte("uncertain second")} {
		b := encodeMail(body)
		res, e := reg.Reserve(fl, []int{len(b)}, false)
		compactMust(t, e)
		name, _ := fl.Folder.Name()
		cmd, e := m.currentPipe().startAppend(name, b)
		compactMust(t, e)
		_, e = cmd.Wait()
		compactMust(t, e)
		// Simulate a lost tag after provider commit, retaining the durable debt.
		compactMust(t, reg.UnknownAppend(res[0]))
		jobs[i] = &compactPipelineRequest{fl: fl, body: body, res: res}
	}
	original := jobs[1].body
	jobs[1].body = []byte("different ciphertext")
	if e = m.confirmObservedGroup(ctx, jobs); !errors.Is(e, v160.ErrConflict) {
		t.Fatal("wrong ciphertext accepted", e)
	}
	proof, e := reg.Proof(fl)
	compactMust(t, e)
	if proof.Confirmed != 1 || proof.Uncertain != 2 {
		t.Fatal("partial settlement", proof)
	}
	jobs[1].body = original
	compactMust(t, m.confirmObservedGroup(ctx, jobs))
	proof, e = reg.Proof(fl)
	compactMust(t, e)
	if proof.Confirmed != 3 || proof.Uncertain != 0 || proof.Reserved != 0 || proof.Messages != 3 {
		t.Fatal("lost durable debt", proof)
	}
}
