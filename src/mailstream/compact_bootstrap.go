package mailstream

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"itom.local/mailstream/v160"
)

// One bootstrap candidate belongs to one deterministic physical account and
// one durable key. Retry after a failed/ambiguous mutation must use a fresh
// session token, never adopt an existing name. These primitives intentionally
// do not activate the legacy Link or spawn a long-lived discovery goroutine.
type compactCandidate struct {
	owner        *compactMailbox
	lease        v160.Lease
	out          v160.FolderLease
	peer         v160.Folder
	peerValidity uint32
	peerUIDs     []uint32
	grant        []byte
	requestedMax int
	maxAccounts  int
	ioBound      bool
	initiator    *v160.Initiator
	cipher       *v160.RecordCipher
	phase        uint8
	release      func()
}

const (
	compactHelloSent uint8 = iota + 1
	compactAcceptSent
	compactReadySent
	compactActive
	compactFailed
)

func beginCompactClient(ctx context.Context, owner *compactMailbox, user v160.UserID, psk []byte) (*compactCandidate, error) {
	if owner == nil || !owner.client || !user.Valid() || len(psk) != 32 {
		return nil, v160.ErrProtocol
	}
	var lease v160.Lease
	var err error
	for range 16 {
		id, randomErr := v160.RandomSession()
		if randomErr != nil {
			return nil, randomErr
		}
		lease, err = owner.registry.Begin(v160.Key{User: user, Session: id})
		if errors.Is(err, v160.ErrConflict) {
			continue
		}
		break
	}
	if err != nil {
		return nil, err
	}
	c := &compactCandidate{owner: owner, lease: lease, peer: v160.Folder{Key: lease.Key, Type: v160.ControlDown, Slot: 0}}
	var hello []byte
	c.initiator, hello, err = v160.Begin(lease.Key, psk)
	if err != nil {
		return nil, c.fail(err)
	}
	c.out, err = owner.create(ctx, lease, v160.ControlUp, 0)
	if err != nil {
		return nil, c.fail(err)
	}
	if _, err = owner.publish(ctx, c.out, [][]byte{hello}, false); err != nil {
		return nil, c.fail(err)
	}
	c.phase = compactHelloSent
	return c, nil
}

// Accept authenticates the discovered HELLO before allocating a server lease
// or creating CD. Replayed HELLO for the same session key cannot create a
// second server candidate, even on another physical account.
func acceptCompactBootstrap(ctx context.Context, owner *compactMailbox, folder v160.Folder, psk []byte) (*compactCandidate, error) {
	if owner == nil || owner.client || folder.Type != v160.ControlUp || folder.Slot != 0 || len(psk) != 32 {
		return nil, v160.ErrProtocol
	}
	msg, err := owner.readCompactMessage(ctx, folder, 1, 0, 128)
	if err != nil {
		return nil, err
	}
	cipher, reply, err := v160.Accept(folder.Key, psk, msg.body)
	if err != nil {
		return nil, err
	}
	lease, err := owner.registry.Begin(folder.Key)
	if err != nil {
		return nil, err
	}
	c := &compactCandidate{owner: owner, lease: lease, peer: folder, peerValidity: msg.validity, peerUIDs: []uint32{uint32(msg.uid)}, cipher: cipher}
	c.out, err = owner.create(ctx, lease, v160.ControlDown, 0)
	if err != nil {
		return nil, c.fail(err)
	}
	if _, err := owner.publish(ctx, c.out, [][]byte{reply}, false); err != nil {
		return nil, c.fail(err)
	}
	c.phase = compactAcceptSent
	return c, nil
}

// The first encrypted messages prove both peers hold the fresh Noise keys.
// No DATA folder can be prepared until the relevant durable lease is Active.
func (c *compactCandidate) sendReady(ctx context.Context) error {
	if !c.owner.client || c.phase != compactHelloSent {
		return v160.ErrState
	}
	if err := c.owner.waitBootstrapReply(ctx, c.peer); err != nil {
		return err
	}
	msg, err := c.owner.readCompactMessage(ctx, c.peer, 1, 0, 128)
	if err != nil {
		return err // discovery can retry a not-yet-visible reply
	}
	c.peerValidity = msg.validity
	c.peerUIDs = []uint32{uint32(msg.uid)}
	c.cipher, err = c.initiator.Finish(msg.body)
	c.initiator = nil
	if err != nil {
		return c.fail(err)
	}
	frame := v160.Frame{Kind: v160.Ready}
	if c.requestedMax > 0 {
		frame = v160.Frame{Kind: v160.ReadyLimit, Value: uint64(c.requestedMax)}
	}
	ready, seq, err := c.cipher.Seal([]v160.Frame{frame})
	if err != nil || seq != 0 {
		return c.fail(errors.Join(v160.ErrProtocol, err))
	}
	if _, err = c.owner.publish(ctx, c.out, [][]byte{ready}, false); err != nil {
		return c.fail(err)
	}
	c.phase = compactReadySent
	return nil
}

// admit is the server resource gate. A successful callback returns the exact
// authenticated initial grant and an idempotent release function. Before
// READY no server resources other than the bounded candidate are allocated.
func (c *compactCandidate) confirmReady(ctx context.Context, admit func(v160.Key) ([]byte, func(), error)) error {
	if admit == nil {
		return v160.ErrState
	}
	return c.confirmReadyWithLimit(ctx, func(key v160.Key, requested int) ([]byte, int, func(), error) {
		if requested != 0 {
			return nil, 0, nil, v160.ErrProtocol
		}
		grant, release, err := admit(key)
		return grant, 0, release, err
	})
}

// ReadyLimit is encrypted by the same fresh session keys as READY. The
// server returns its effective ceiling before activating the DATA roster.
func (c *compactCandidate) confirmReadyWithLimit(ctx context.Context, admit func(v160.Key, int) ([]byte, int, func(), error)) error {
	if c.owner.client || c.phase != compactAcceptSent || admit == nil {
		return v160.ErrState
	}
	msg, err := c.owner.readCompactMessage(ctx, c.peer, 2, c.peerValidity, 128)
	if err != nil {
		return err
	}
	if len(c.peerUIDs) != 1 || uint32(msg.uid) <= c.peerUIDs[0] {
		return c.fail(v160.ErrConflict)
	}
	frames, seq, err := c.cipher.Open(msg.body)
	if err != nil || seq != 0 || len(frames) != 1 || (frames[0].Kind != v160.Ready && frames[0].Kind != v160.ReadyLimit) {
		return c.fail(errors.Join(v160.ErrProtocol, err))
	}
	requested := 0
	if frames[0].Kind == v160.ReadyLimit {
		requested = int(frames[0].Value)
	}
	c.requestedMax = requested
	grant, effective, release, err := admit(c.lease.Key, requested)
	if err != nil {
		if release != nil {
			release()
		}
		if errors.Is(err, ErrBusy) {
			ack, seq, e := c.cipher.Seal([]v160.Frame{{Kind: v160.ReadyAck, Payload: []byte("!BUSY")}})
			if e == nil && seq == 0 {
				_, e = c.owner.publish(ctx, c.out, [][]byte{ack}, false)
			}
			return c.fail(errors.Join(err, e))
		}
		return c.fail(err)
	}
	c.release = release
	if len(grant) == 0 || len(grant) > 4096 {
		return c.fail(v160.ErrProtocol)
	}
	payload := grant
	if requested > 0 {
		ids, e := parseCompactGrant(grant)
		if e != nil || effective <= 0 || effective > requested || len(ids) > effective {
			return c.fail(v160.ErrProtocol)
		}
		payload = []byte("@" + strconv.Itoa(effective) + ":" + string(grant))
		if len(payload) > 4096 {
			return c.fail(v160.ErrProtocol)
		}
	}
	c.maxAccounts = effective
	ack, seq, err := c.cipher.Seal([]v160.Frame{{Kind: v160.ReadyAck, Payload: payload}})
	if err != nil || seq != 0 {
		return c.fail(errors.Join(v160.ErrProtocol, err))
	}
	if err = c.owner.registry.Activate(c.lease); err != nil {
		return c.fail(err)
	}
	if _, err := c.owner.publish(ctx, c.out, [][]byte{ack}, false); err != nil {
		return c.fail(err)
	}
	c.peerUIDs = append(c.peerUIDs, uint32(msg.uid))
	c.grant = append([]byte(nil), grant...)
	c.phase = compactActive
	return nil
}

func (c *compactCandidate) finishReady(ctx context.Context, validateGrant func([]byte) error) error {
	if !c.owner.client || c.phase != compactReadySent || validateGrant == nil {
		return v160.ErrState
	}
	msg, err := c.owner.readCompactMessage(ctx, c.peer, 2, c.peerValidity, 8192)
	if err != nil {
		return err
	}
	if len(c.peerUIDs) != 1 || uint32(msg.uid) <= c.peerUIDs[0] {
		return c.fail(v160.ErrConflict)
	}
	frames, seq, err := c.cipher.Open(msg.body)
	if err != nil || seq != 0 || len(frames) != 1 || frames[0].Kind != v160.ReadyAck || len(frames[0].Payload) == 0 {
		return c.fail(errors.Join(v160.ErrProtocol, err))
	}
	if string(frames[0].Payload) == "!BUSY" {
		return c.fail(ErrBusy)
	}
	raw := frames[0].Payload
	if c.requestedMax > 0 {
		value, ids, ok := strings.Cut(string(raw), ":")
		if !ok || !strings.HasPrefix(value, "@") {
			return c.fail(v160.ErrProtocol)
		}
		effective, e := strconv.Atoi(value[1:])
		if e != nil || effective <= 0 || effective > c.requestedMax || value != "@"+strconv.Itoa(effective) {
			return c.fail(v160.ErrProtocol)
		}
		raw = []byte(ids)
		grant, e := parseCompactGrant(raw)
		if e != nil || len(grant) > effective {
			return c.fail(v160.ErrProtocol)
		}
		c.maxAccounts = effective
	}
	if err := validateGrant(raw); err != nil {
		return c.fail(err)
	}
	if err := c.owner.registry.Activate(c.lease); err != nil {
		return c.fail(err)
	}
	c.peerUIDs = append(c.peerUIDs, uint32(msg.uid))
	c.grant = append([]byte(nil), raw...)
	c.phase = compactActive
	return nil
}

// Fence first. A failed provider operation retains its durable ownership and
// reservation until an explicit verified cleanup, not a timeout-based refund.
func (c *compactCandidate) fail(cause error) error {
	c.phase = compactFailed
	if err := c.owner.registry.Fence(c.lease); err != nil {
		return errors.Join(cause, err)
	}
	if c.release != nil {
		c.release()
		c.release = nil
	}
	return cause
}
