// Package imap provides the standard mailbox-operation boundary. This
// checkpoint does not implement stream forwarding or provider-specific policy.
package imap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

var (
	ErrClosed          = errors.New("mailbox connection closed")
	ErrUnverified      = errors.New("mailbox UID or ownership could not be verified")
	ErrSize            = errors.New("message outside configured size bound")
	ErrAppendUncertain = errors.New("APPEND outcome requires reconciliation")
)

// Reference identifies a message in an exact mailbox generation.
type Reference struct {
	Mailbox  string
	Validity uint32
	UID      protocol.UID
}

// Mailbox owns one already authenticated IMAP connection. Operations are
// serialized, cancellation retires the connection, and no deletion is issued.
// A caller must supply an authorized connection and enforce TLS before login.
type Mailbox struct {
	conn    net.Conn
	client  *imapclient.Client
	token   chan struct{}
	changed <-chan struct{}
	done    chan struct{}
	once    sync.Once
	max     int64
	timeout time.Duration
}

// New takes exclusive ownership of an authenticated client and its connection.
func New(conn net.Conn, client *imapclient.Client, max int64, timeout time.Duration) (*Mailbox, error) {
	if conn == nil || client == nil || max <= 0 || max > 64<<20 || timeout <= 0 {
		return nil, errors.New("invalid mailbox configuration")
	}
	return &Mailbox{conn: conn, client: client, token: make(chan struct{}, 1), done: make(chan struct{}), max: max, timeout: timeout}, nil
}

// Close interrupts active I/O and prevents further operations.
func (m *Mailbox) Close() error {
	m.once.Do(func() {
		close(m.done)
		_ = m.conn.Close()
		// The pinned fork also cancels a decoder blocked on a response channel.
		// Closing only the socket is insufficient in that state.
		if m.client != nil {
			_ = m.client.Close()
		}
	})
	return nil
}

// The operation timeout includes time spent waiting for ownership. A
// waiter that expires before admission never closes the active connection.
func (m *Mailbox) operate(ctx context.Context, f func() error) error {
	bounded, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	if err := bounded.Err(); err != nil {
		return err
	}
	select {
	case <-bounded.Done():
		return bounded.Err()
	case <-m.done:
		return ErrClosed
	case m.token <- struct{}{}:
	}
	defer func() { <-m.token }()
	select {
	case <-m.done:
		return ErrClosed
	default:
	}
	if err := bounded.Err(); err != nil {
		return err
	}
	deadline, _ := bounded.Deadline()
	if err := m.conn.SetDeadline(deadline); err != nil {
		_ = m.Close()
		return err
	}
	finished := make(chan struct{})
	stop := context.AfterFunc(bounded, func() { _ = m.Close(); close(finished) })
	err := f()
	if !stop() {
		<-finished
	}
	if e := bounded.Err(); e != nil {
		_ = m.Close()
		return e
	}
	if err != nil {
		_ = m.Close()
		return err
	}
	if e := m.conn.SetDeadline(time.Time{}); e != nil {
		_ = m.Close()
		return e
	}
	return nil
}

// Append stores an ordinary RFC 5322 message. A successful response without
// APPENDUID is ambiguous for subsequent ownership checks and is never retried.
func (m *Mailbox) Append(ctx context.Context, mailbox string, message []byte) (ref Reference, err error) {
	if len(message) == 0 || int64(len(message)) > m.max {
		return ref, ErrSize
	}
	if mailbox == "" {
		return ref, ErrUnverified
	}
	started := false
	err = m.operate(ctx, func() error {
		started = true
		cmd := m.client.Append(mailbox, int64(len(message)), nil)
		n, e := cmd.Write(message)
		closeErr := cmd.Close()
		if e != nil {
			return e
		}
		if n != len(message) {
			return io.ErrShortWrite
		}
		if closeErr != nil {
			return closeErr
		}
		d, e := cmd.Wait()
		if e != nil {
			return e
		}
		if d == nil || d.UID == 0 || d.UIDValidity == 0 {
			return ErrUnverified
		}
		ref = Reference{mailbox, d.UIDValidity, d.UID}
		return nil
	})
	if err != nil {
		if started {
			return Reference{}, errors.Join(ErrAppendUncertain, err)
		}
		return Reference{}, err
	}
	return ref, nil
}

// Read verifies UIDVALIDITY before fetching the exact UID using a read-only
// selection. The requested literal is limited to the configured size plus one.
func (m *Mailbox) Read(ctx context.Context, ref Reference) (body []byte, err error) {
	if ref.Mailbox == "" || ref.UID == 0 || ref.Validity == 0 {
		return nil, ErrUnverified
	}
	err = m.operate(ctx, func() error {
		if _, err := m.selectGeneration(ref); err != nil {
			return err
		}
		body, err = m.fetchSelected(ref.UID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

// These two helpers require exclusive operation ownership. A selection
// cannot be reused across commands that may change the selected mailbox.
func (m *Mailbox) selectGeneration(ref Reference) (*protocol.SelectData, error) {
	s, err := m.client.Select(ref.Mailbox, &protocol.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, err
	}
	if s == nil || s.UIDValidity != ref.Validity {
		return nil, ErrUnverified
	}
	return s, nil
}

// Never expose the literal until tagged completion.
func (m *Mailbox) fetchSelected(uidWanted protocol.UID) ([]byte, error) {
	var body []byte
	var e error
	section := &protocol.FetchItemBodySection{Peek: true, Partial: &protocol.SectionPartial{Size: m.max + 1}}
	cmd := m.client.Fetch(protocol.UIDSetNum(uidWanted), &protocol.FetchOptions{UID: true, RFC822Size: true, BodySection: []*protocol.FetchItemBodySection{section}})
	complete := false
	defer func() {
		if !complete {
			_ = m.Close()
		}
		_ = cmd.Close()
	}()
	var count int
	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		count++
		if count > 1 {
			_ = m.Close()
			return nil, ErrUnverified
		}
		var uid protocol.UID
		var size int64 = -1
		var data []byte
		var bodies, uids, sizes int
		for item := msg.Next(); item != nil; item = msg.Next() {
			switch x := item.(type) {
			case imapclient.FetchItemDataUID:
				uids++
				if uids != 1 {
					return nil, ErrUnverified
				}
				uid = x.UID
			case imapclient.FetchItemDataRFC822Size:
				sizes++
				if sizes != 1 {
					return nil, ErrUnverified
				}
				size = x.Size
			case imapclient.FetchItemDataBodySection:
				bodies++
				if bodies != 1 {
					return nil, ErrUnverified
				}
				if x.Literal == nil || x.Section == nil || !x.MatchCommand(section) {
					return nil, ErrUnverified
				}
				data, e = io.ReadAll(io.LimitReader(x.Literal, m.max+1))
				if e != nil {
					return nil, e
				}
				if int64(len(data)) > m.max {
					_ = m.Close()
					return nil, ErrSize
				}
			}
		}
		if uid != uidWanted || size <= 0 || bodies != 1 || uids != 1 || sizes != 1 || int64(len(data)) != size {
			return nil, fmt.Errorf("%w: inconsistent fetch", ErrUnverified)
		}
		body = data
	}
	if e = cmd.Close(); e != nil {
		return nil, e
	}
	complete = true
	if count != 1 {
		return nil, ErrUnverified
	}
	return body, nil
}

// MailboxStatus is a read-only observation of an exact mailbox generation.
// A message count is not proof of ownership or of a completed APPEND.
type MailboxStatus struct {
	Mailbox  string
	Validity uint32
	Messages uint32
	NextUID  protocol.UID
}

// Inspect requests the fields needed for read-only inventory verification.
// Missing fields or mismatched names are rejected, including a tagged OK
// with no corresponding STATUS data. No mailbox mutation is performed.
func (m *Mailbox) Inspect(ctx context.Context, name string) (out MailboxStatus, err error) {
	if name == "" {
		return out, ErrUnverified
	}
	err = m.operate(ctx, func() error {
		d, e := m.client.Status(name, &protocol.StatusOptions{NumMessages: true, UIDNext: true, UIDValidity: true}).Wait()
		if e != nil {
			return e
		}
		if d == nil || d.Mailbox != name || d.NumMessages == nil || d.UIDValidity == 0 || d.UIDNext == 0 {
			return ErrUnverified
		}
		out = MailboxStatus{d.Mailbox, d.UIDValidity, *d.NumMessages, d.UIDNext}
		return nil
	})
	if err != nil {
		return MailboxStatus{}, err
	}
	return out, nil
}
