package mailstream

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/emersion/go-imap/v2"
	"itom.local/mailstream/v160"
)

var errCompactAppendUnobserved = errors.New("uncertain APPEND not yet visible")

// A fresh authenticated writer can prove a lost reply using the exact
// ciphertext on the existing UIDVALIDITY. Missing visibility never refunds
// the uncertain reservation or authorizes another physical APPEND.
func (m *compactMailbox) confirmObservedAppend(ctx context.Context, res v160.Reservation, body []byte) (err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(res.Folder); err != nil {
		return err
	}
	proof, err := m.registry.Proof(res.Folder)
	if err != nil {
		return err
	}
	if proof.Stage != v160.Writing || proof.Uncertain != 1 || proof.Reserved != 0 {
		return v160.ErrState
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return err
	}
	defer stop()

	name, err := res.Folder.Folder.Name()
	if err != nil {
		return err
	}
	box, err := m.pipe.client.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return err
	}
	defer func() {
		if e := m.pipe.client.Unselect().Wait(); e != nil {
			err = errors.Join(err, e)
		}
	}()
	if box == nil || box.UIDValidity == 0 || box.UIDValidity != proof.UIDValidity || m.pipe.invalid.Load() {
		return v160.ErrConflict
	}
	if int(box.NumMessages) == proof.Confirmed {
		return errCompactAppendUnobserved
	}
	if int(box.NumMessages) != proof.Confirmed+1 {
		return v160.ErrConflict
	}
	messages, err := m.fetchCompactSelected(box.NumMessages, box.NumMessages, box.UIDValidity, len(body))
	if err != nil {
		return err
	}
	msg := messages[0]
	if uint32(msg.uid) <= proof.HighestConfirmedUID || !bytes.Equal(msg.body, body) {
		return v160.ErrConflict
	}
	return m.registry.ConfirmAppend(res, box.UIDValidity, uint32(msg.uid))
}

func (m *compactMailbox) observeUncertainAppend(ctx context.Context, res v160.Reservation, body []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for attempt := 0; attempt < 3; attempt++ {
		err := m.confirmObservedAppend(ctx, res, body)
		if err != errCompactAppendUnobserved || attempt == 2 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 75 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return errCompactAppendUnobserved
}

// A carrier publication is one physical message. Recovery never resends an
// uncertain write. A prior decoder close is checked before issuing APPEND.
func (m *compactMailbox) publishCarrier(ctx context.Context, fl v160.FolderLease, body []byte, recovery bool, cfg *MailAccount, class string, first, last uint64, timing *compactAppendTiming) ([]v160.Reservation, error) {
	failed := m.currentPipe()
	res, err := m.publish(ctx, fl, [][]byte{body}, recovery, timing)
	return m.recoverCarrierAppend(ctx, fl, body, recovery, cfg, class, first, last, timing, failed, res, err)
}

func (m *compactMailbox) recoverCarrierAppend(ctx context.Context, fl v160.FolderLease, body []byte, recovery bool, cfg *MailAccount, class string, first, last uint64, timing *compactAppendTiming, failed *mailPipe, res []v160.Reservation, err error) ([]v160.Reservation, error) {
	if err == nil || errors.Is(err, v160.ErrCapacity) && len(res) == 0 {
		return res, err
	}
	fault := newCompactWriteFailure(fl, class, first, last, len(body), *timing, failed, len(res), err)
	defer func() { m.trace.recordWriteFailure(fault) }()

	if cfg == nil || ctx.Err() != nil || !recoverableSocketError(err) {
		return res, err
	}
	if len(res) > 1 || timing.tagOK {
		return res, err
	}
	failed.close()
	if e := m.rebind(ctx, ctx, *cfg, failed); e != nil {
		fault.Outcome, fault.RecoveryError = "rebind_failed", compactWriteError(e)
		return res, errors.Join(err, e)
	}
	fault.Replacement = m.currentPipe().traceID
	if len(res) == 0 {
		*timing = compactAppendTiming{}
		res, retryErr := m.publish(ctx, fl, [][]byte{body}, recovery, timing)
		fault.Outcome = "retried_unstarted"
		if retryErr != nil {
			fault.Outcome, fault.RecoveryError = "retry_failed", compactWriteError(retryErr)
			fault.RetryPhase = timing.phase
			fault.RetryReservation = timing.reservation
		}
		return res, retryErr
	}
	if e := m.observeUncertainAppend(ctx, res[0], body); e != nil {
		fault.Outcome, fault.RecoveryError = "unresolved", compactWriteError(e)
		return res, errors.Join(err, e)
	}
	fault.Outcome = "confirmed_by_inventory"
	return res, nil
}
