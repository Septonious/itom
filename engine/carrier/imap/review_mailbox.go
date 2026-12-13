package imap

import (
	"context"

	protocol "github.com/emersion/go-imap/v2"
	"itom.local/engine/carrier/imap/retention"
)

// ReviewRetention reads only the UID inventory of one previously registered
// slot. Use a quiescent, independently authorized account connection during
// recovery. The caller must bind the supplied local account ID to that
// connection. No receipt, retry, collection decision or cursor is produced.
func (m *Mailbox) ReviewRetention(ctx context.Context, ledger *retention.Ledger, account string, slot retention.Slot) (retention.Review, error) {
	if ledger == nil {
		return retention.Review{}, retention.ErrState
	}
	return ledger.Review(account, slot, func(s retention.Slot) ([]uint32, error) {
		var ids []uint32
		err := m.operate(ctx, func() error {
			selected, err := m.selectGeneration(Reference{Mailbox: s.Folder, Validity: s.Validity})
			if err != nil {
				return err
			}
			if selected.NumMessages > retention.GenerationMessages {
				return ErrSize
			}
			data, err := m.client.UIDSearch(&protocol.SearchCriteria{}, nil).Wait()
			if err != nil {
				return err
			}
			ids, err = boundedInventory(selected, data)
			return err
		})
		return ids, err
	})
}

// Verify range cardinality before expansion. A changed count or a UID at
// or beyond the prior prediction invalidates this inventory comparison.
func boundedInventory(selected *protocol.SelectData, data *protocol.SearchData) ([]uint32, error) {
	ranges, err := checkedUIDs(data, 0)
	if err != nil {
		return nil, err
	}
	if selected.NumMessages > retention.GenerationMessages {
		return nil, ErrSize
	}
	ids := make([]uint32, 0, int(selected.NumMessages))
	for _, r := range ranges {
		if selected.UIDNext != 0 && r.Stop >= selected.UIDNext {
			return nil, ErrUnverified
		}
		for i := range uint32(r.Stop-r.Start) + 1 {
			ids = append(ids, uint32(r.Start)+i)
		}
	}
	if len(ids) != int(selected.NumMessages) {
		return nil, ErrUnverified
	}
	return ids, nil
}
