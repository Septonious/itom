package mailstream

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"itom.local/mailstream/v160"
)

// RebindPaths moves a live client session onto the network selected by its
// dialer. Only one extra provider login is in flight. All encrypted records,
// stream offsets, pending receipts and mailbox leases stay in the same session.
func (c *CompactConnection) RebindPaths(ctx context.Context) error {
	c.migration.Lock()
	defer c.migration.Unlock()
	if !c.io.candidate.owner.client || c.io.roster == nil {
		return v160.ErrState
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.Session.ctx, cancel)
	defer func() { stop(); cancel() }()
	reply := make(chan []*compactMailbox, 1)
	select {
	case c.io.roster.snapshots <- reply:
	case <-ctx.Done():
		return ctx.Err()
	}
	var roles []*compactMailbox
	select {
	case roles = <-reply:
	case <-ctx.Done():
		return ctx.Err()
	}
	for _, role := range roles {
		cfg := c.accounts[role.account]
		if err := role.rebind(ctx, c.Session.ctx, cfg, role.currentPipe()); err != nil {
			return err
		}
	}
	return nil
}

func (m *compactMailbox) rebind(ctx, life context.Context, cfg MailAccount, expected *mailPipe) error {
	attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	started := time.Now()
	fresh, err := openMailPipeAttempt(attempt, life, cfg)
	m.trace.connect.observe(time.Since(started), 0, 1, err != nil)
	if err != nil {
		if m.currentPipe() != expected {
			return nil
		}
		return err
	}
	// The old role can finish an APPEND while the replacement logs in. Never
	// replay an uncertain write, and never swap in the middle of a command.
	m.mu.Lock()
	defer m.mu.Unlock()
	installed := false
	defer func() {
		if !installed {
			fresh.close()
		}
	}()
	if err := attempt.Err(); err != nil {
		return err
	}
	if m.pipe != expected {
		return nil
	} // Another owner already replaced this generation.
	if m.pipe.invalid.Load() {
		return v160.ErrConflict
	}
	if m.selectedName != "" {
		stop := context.AfterFunc(attempt, fresh.close)
		box, err := fresh.client.Select(m.selectedName, &imap.SelectOptions{ReadOnly: true}).Wait()
		if err == nil && (box == nil || box.UIDValidity != m.selectedValidity || box.NumMessages < m.anchorSeq) {
			err = v160.ErrConflict
		}
		if err == nil && m.anchorSeq != 0 {
			messages, e := fresh.client.Fetch(imap.SeqSetNum(m.anchorSeq), &imap.FetchOptions{UID: true}).Collect()
			err = e
			if err == nil && (len(messages) != 1 || messages[0].UID != m.anchorUID || messages[0].SeqNum != m.anchorSeq) {
				err = v160.ErrConflict
			}
		}
		if !stop() {
			return attempt.Err()
		}
		if err != nil {
			return err
		}
	}
	if err := attempt.Err(); err != nil {
		return err
	}
	if fresh.invalid.Load() || m.pipe.invalid.Load() {
		return v160.ErrConflict
	}
	old := m.pipe
	m.pipeMu.Lock()
	m.pipe = fresh
	m.pipeMu.Unlock()
	installed = true
	old.close()
	return nil
}

func recoverableSocketError(err error) bool {
	var network *net.OpError
	return errors.Is(err, ErrClosed) || errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.As(err, &network)
}
