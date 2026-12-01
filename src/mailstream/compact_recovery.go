package mailstream

import (
	"context"
	"errors"
	"itom.local/mailstream/v160"
)

// Recover only registry-owned fenced sessions. No folder is adopted by its name.
// Open at most one recovery connection at a time and preserve all failed debts.
func RecoverCompactRegistry(ctx context.Context, r *v160.Registry, accounts []MailAccount, client bool) error {
	leases, err := r.FencedSessions()
	if err != nil {
		return err
	}
	byPhysical := make(map[string]MailAccount, len(accounts))
	for _, a := range accounts {
		byPhysical[string(retentionKey(a))] = a
	}
	var result error
	for _, lease := range leases {
		if ctx.Err() != nil {
			return errors.Join(result, ctx.Err())
		}
		result = errors.Join(result, recoverCompactLease(ctx, r, lease, byPhysical, client))
	}
	return result
}
func recoverCompactLease(ctx context.Context, r *v160.Registry, lease v160.Lease, accounts map[string]MailAccount, client bool) error {
	proofs, err := r.OwnedFolders(lease)
	if err != nil {
		return err
	}
	var result error
	byAccount := make(map[string][]v160.FolderProof)
	for _, p := range proofs {
		byAccount[p.Lease.Account] = append(byAccount[p.Lease.Account], p)
	}
	for id, folders := range byAccount {
		a, ok := accounts[id]
		if !ok {
			result = errors.Join(result, v160.ErrState)
			continue
		}
		owner, e := openCompactMailbox(ctx, a, r, client)
		if e != nil {
			result = errors.Join(result, e)
			continue
		}
		for _, f := range folders {
			e = owner.deleteOwned(ctx, f.Lease)
			if e == nil {
				r.RecordRecovery(f.Bytes)
			}
			result = errors.Join(result, e)
		}
		owner.close()
	}
	if result != nil {
		return result
	}
	return r.Release(lease)
}
