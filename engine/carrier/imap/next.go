package imap

import (
	"context"
	"errors"
	"strings"
	"time"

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
	return m.ReadNextWait(ctx, after, 0)
}

// ReadNextWait adds one bounded wait after an empty selection. A wakeup or a
// timer only authorizes another inventory. No selection survives the wait.
// A non-IDLE server uses the timer alone. The operation deadline still wins.
func (m *Mailbox) ReadNextWait(ctx context.Context, after Reference, wait time.Duration) (Reference, []byte, error) {
	if wait < 0 || wait > m.timeout || after.Mailbox == "" || strings.EqualFold(after.Mailbox, "INBOX") || after.Validity == 0 || after.UID == ^protocol.UID(0) {
		return Reference{}, nil, ErrUnverified
	}
	var next Reference
	var body []byte
	err := m.operate(ctx, func() error {
		if wait > 0 {
			// Drain a stale hint before (never after) the authoritative check.
			select {
			case <-m.changed:
			default:
			}
		}
		selected, err := m.selectGeneration(after)
		if err != nil {
			return err
		}
		uid, err := m.nextUID(selected, after.UID)
		if err == nil && uid == 0 && wait > 0 {
			if err = m.waitForInventory(ctx, wait); err != nil {
				return err
			}
			selected, err = m.selectGeneration(after)
			if err != nil {
				return err
			}
			uid, err = m.nextUID(selected, after.UID)
		}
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

// The N live UIDs must be distinct positive numbers below UIDNEXT. If
// UIDNEXT == N+1, the entire range 1..N is present at selection time.
// This only chooses a candidate. A concurrent removal still has to fail
// the exact FETCH, and later arrivals require another call with the cursor.
func (m *Mailbox) nextUID(selected *protocol.SelectData, after protocol.UID) (protocol.UID, error) {
	if selected.NumMessages > retention.GenerationMessages {
		return 0, ErrSize
	}
	if next := selected.UIDNext; next != 0 {
		count := protocol.UID(selected.NumMessages)
		switch {
		case next <= after || next <= count:
			return 0, ErrUnverified
		case next == after+1:
			return 0, nil
		case next == count+1:
			return after + 1, nil
		}
	}

	// Unknown or sparse inventory. A numeric upper bound avoids the
	// backwards inclusive range a wildcard can produce at the tail.
	var uids protocol.UIDSet
	uids.AddRange(after+1, ^protocol.UID(0))
	data, err := m.client.UIDSearch(&protocol.SearchCriteria{UID: []protocol.UIDSet{uids}}, nil).Wait()
	if err != nil {
		return 0, err
	}
	return firstAfter(data, after)
}

func firstAfter(data *protocol.SearchData, after protocol.UID) (protocol.UID, error) {
	set, err := checkedUIDs(data, after)
	if err != nil || len(set) == 0 {
		return 0, err
	}
	return set[0].Start, nil
}

// Inspect compact ranges directly. Expanding a range into individual UIDs
// before checking the generation bound would make a sparse inventory costly.
func checkedUIDs(data *protocol.SearchData, after protocol.UID) (protocol.UIDSet, error) {
	if data == nil {
		return nil, ErrUnverified
	}
	set, ok := data.All.(protocol.UIDSet)
	if !ok || set.Dynamic() {
		return nil, ErrUnverified
	}
	if len(set) > retention.GenerationMessages {
		return nil, ErrSize
	}
	last := after
	var count uint64
	for _, r := range set {
		if r.Start <= last || r.Stop < r.Start {
			return nil, ErrUnverified
		}
		count += uint64(r.Stop-r.Start) + 1
		if count > retention.GenerationMessages {
			return nil, ErrSize
		}
		last = r.Stop
	}
	return set, nil
}

// Called only by the operation owner. Close and join IDLE before sending
// any new command, including when the client is cancelled or the socket dies.
func (m *Mailbox) waitForInventory(ctx context.Context, wait time.Duration) error {
	var done func() error
	if m.changed != nil && m.client.Caps().Has(protocol.CapIdle) {
		idle, err := m.client.Idle()
		if err != nil {
			return err
		}
		done = func() error {
			if err := idle.Close(); err != nil {
				return err
			}
			return idle.Wait()
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-m.changed:
	case <-timer.C:
	case <-ctx.Done():
	case <-m.client.Closed():
	}
	// A successful DONE is only a command acknowledgement. Cancellation of
	// the caller may still be propagating to operate's bounded context.
	var joinErr error
	if done != nil {
		joinErr = done()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return joinErr
}
