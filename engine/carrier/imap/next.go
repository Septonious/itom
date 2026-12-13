package imap

import (
	"context"
	"errors"
	"strings"

	protocol "github.com/emersion/go-imap/v2"
	"itom.local/engine/carrier/imap/retention"
)

// ErrNoMessage means this inventory had no later UID. It does not establish
// durable delivery, peer liveness, or that a writer has finished.
var ErrNoMessage = errors.New("no subsequent message in selected generation")

// ReadNext checks one authorized, bounded retention folder. after.UID is the
// last accepted UID, or zero to start. No polling, implicit cursor advance or
// destructive operation occurs. Validate ownership and accept the body before
// advancing the caller's cursor. A UID by itself is not a trusted receipt.
func (m *Mailbox) ReadNext(ctx context.Context, after Reference) (Reference, []byte, error) {
	if after.Mailbox == "" || strings.EqualFold(after.Mailbox, "INBOX") || after.Validity == 0 || after.UID == ^protocol.UID(0) {
		return Reference{}, nil, ErrUnverified
	}
	var next Reference
	var body []byte
	err := m.operate(ctx, func() error {
		selected, err := m.selectGeneration(after)
		if err != nil {
			return err
		}
		if selected.NumMessages > retention.GenerationMessages {
			return ErrSize
		}
		if selected.UIDNext != 0 && selected.UIDNext <= after.UID {
			return ErrUnverified
		}
		// An explicit numeric upper bound avoids the inclusive backwards
		// range that a wildcard can produce at the mailbox tail.
		var uids protocol.UIDSet
		uids.AddRange(after.UID+1, ^protocol.UID(0))
		data, err := m.client.UIDSearch(&protocol.SearchCriteria{UID: []protocol.UIDSet{uids}}, nil).Wait()
		if err != nil {
			return err
		}
		uid, err := firstAfter(data, after.UID)
		if err != nil || uid == 0 {
			return err
		}
		body, err = m.fetchSelected(uid)
		if err != nil {
			return err
		}
		next = Reference{Mailbox: after.Mailbox, Validity: after.Validity, UID: uid}
		return nil
	})
	if err != nil {
		return Reference{}, nil, err
	}
	if next.UID == 0 {
		return Reference{}, nil, ErrNoMessage
	}
	return next, body, nil
}

// Inspect compact ranges directly. Expanding a range into individual UIDs
// before checking the generation bound would make a sparse inventory costly.
func firstAfter(data *protocol.SearchData, after protocol.UID) (protocol.UID, error) {
	if data == nil {
		return 0, ErrUnverified
	}
	set, ok := data.All.(protocol.UIDSet)
	if !ok || set.Dynamic() {
		return 0, ErrUnverified
	}
	if len(set) > retention.GenerationMessages {
		return 0, ErrSize
	}
	last := after
	var count uint64
	for _, r := range set {
		if r.Start <= last || r.Stop < r.Start {
			return 0, ErrUnverified
		}
		count += uint64(r.Stop-r.Start) + 1
		if count > retention.GenerationMessages {
			return 0, ErrSize
		}
		last = r.Stop
	}
	if len(set) == 0 {
		return 0, nil
	}
	return set[0].Start, nil
}
