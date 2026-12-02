package mailstream

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"

	"itom.local/mailstream/v160"
)

// A successor authenticates its predecessor's exact physical inventory and
// its own generation. It is published in the successor, not the old mailbox:
// full CONTROL (including its recovery reserve) cannot strand rotation.
type compactSlotMarker struct {
	account                               [32]byte
	kind                                  v160.Traffic
	from, to                              uint8
	previousGeneration, generation        uint64
	previousValidity, nextValidity, count uint32
	digest                                [32]byte
}

// Wire identity comes from the authenticated grant, not the endpoint's local
// hostname/port. The durable storage ledger still uses the physical account
// key; a provider proxy or dial alias must not change the peer's slot proof.
func compactAccountDigest(id string) ([32]byte, error) {
	if !validIdentity(id) {
		return [32]byte{}, v160.ErrProtocol
	}
	return sha256.Sum256([]byte("ITOM/v160/slot-account\x00" + id)), nil
}

func (m compactSlotMarker) frame() v160.Frame {
	p := append([]byte(nil), m.account[:]...)
	p = append(p, byte(m.kind), m.from, m.to)
	for _, n := range []uint64{m.previousGeneration, uint64(m.previousValidity), uint64(m.nextValidity), uint64(m.count)} {
		p = binary.AppendUvarint(p, n)
	}
	p = append(p, m.digest[:]...)
	return v160.Frame{Kind: v160.SlotChange, Offset: m.generation, Payload: p}
}

func decodeCompactSlotMarker(f v160.Frame) (compactSlotMarker, error) {
	var m compactSlotMarker
	if f.Kind != v160.SlotChange || f.Offset == 0 || len(f.Payload) < 32+3+4+32 {
		return m, v160.ErrProtocol
	}
	p := f.Payload
	copy(m.account[:], p[:32])
	m.kind = v160.Traffic(p[32])
	m.from = p[33]
	m.to = p[34]
	p = p[35:]
	var n [4]uint64
	for i := range n {
		v, err := takeCanonicalVarint(&p)
		if err != nil {
			return m, v160.ErrProtocol
		}
		n[i] = v
	}
	if len(p) != 32 || m.kind.Capacity() == 0 || m.from >= 64 || m.to != (m.from+1)%64 || n[0] == 0 || f.Offset <= n[0] || n[1] == 0 || n[1] > math.MaxUint32 || n[2] == 0 || n[2] > math.MaxUint32 || n[3] > uint64(m.kind.Capacity()) {
		return m, v160.ErrProtocol
	}
	m.previousGeneration, m.generation = n[0], f.Offset
	m.previousValidity, m.nextValidity, m.count = uint32(n[1]), uint32(n[2]), uint32(n[3])
	copy(m.digest[:], p)
	return m, nil
}

// The lane writer serializes its own transitions. The account lock prevents
// any in-flight publication while the durable stop is installed and audited.
// Failure leaves an owned, fenced or empty successor for explicit recovery;
// never reopen the previous slot just to make a retry convenient.
type compactTransition struct {
	owner                             *compactMailbox
	old, next                         v160.FolderLease
	marker                            compactSlotMarker
	uids                              []uint32
	wire                              []byte
	sequence                          uint64
	announced, acknowledged, finished bool
}

func prepareCompactTransition(ctx context.Context, owner *compactMailbox, old v160.FolderLease) (*compactTransition, error) {
	if err := owner.check(old); err != nil {
		return nil, err
	}
	proof, err := owner.registry.Proof(old)
	if err != nil {
		return nil, err
	}
	if proof.Stage != v160.Writing && proof.Stage != v160.Draining {
		return nil, v160.ErrState
	}
	next, err := owner.create(ctx, old.Lease, old.Folder.Type, (old.Folder.Slot+1)%64)
	if err != nil {
		return nil, err
	}
	t := &compactTransition{owner: owner, old: old, next: next}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	stop, err := owner.limit(ctx)
	if err != nil {
		return t, err
	}
	defer stop()
	if err = owner.registry.StopPublication(old); err != nil {
		return t, err
	}
	proof, err = owner.registry.Proof(old)
	if err != nil {
		return t, err
	}
	nextProof, err := owner.registry.Proof(next)
	if err != nil {
		return t, err
	}
	name, _ := old.Folder.Name()
	st, err := owner.status(name)
	if err != nil {
		return t, err
	}
	if st.UIDValidity != proof.UIDValidity || uint64(*st.NumMessages) > uint64(proof.Messages) || uint64(*st.NumMessages) < uint64(proof.Confirmed) {
		return t, v160.ErrConflict
	}
	// The ledger guarantees distinct positive APPENDUIDs. N confirmations
	// ending at N prove 1..N. STATUS corroborates the exact count and next
	// UID under the same validity. Gaps and uncertain appends still require
	// a read-only search. Reclamation independently audits before deleting.
	count := *st.NumMessages
	confirmed := uint64(count) == uint64(proof.Messages) && proof.Messages == proof.Confirmed
	if confirmed && proof.HighestConfirmedUID == count && uint64(st.UIDNext) == uint64(count)+1 {
		t.uids = make([]uint32, count)
		for i := range t.uids {
			t.uids[i] = uint32(i) + 1
		}
	} else {
		t.uids, err = owner.auditUIDs(name, st.UIDValidity, *st.NumMessages)
		if err != nil {
			return t, err
		}
	}
	digest, err := v160.DigestUIDs(t.uids)
	if err != nil {
		return t, err
	}
	account, err := compactAccountDigest(owner.id)
	if err != nil {
		return t, err
	}
	t.marker = compactSlotMarker{account: account, kind: old.Folder.Type, from: old.Folder.Slot, to: next.Folder.Slot, previousGeneration: old.Generation, generation: next.Generation, previousValidity: proof.UIDValidity, nextValidity: nextProof.UIDValidity, count: uint32(len(t.uids)), digest: digest}
	return t, nil
}

// Retry uses the same authenticated marker ciphertext, never a reused nonce
// with different plaintext. Even an unknown first APPEND consumes capacity.
func (t *compactTransition) announce(ctx context.Context, channel *v160.ReliableChannel) error {
	if t.marker.generation == 0 || channel == nil {
		return v160.ErrState
	}
	if t.announced {
		return nil
	}
	if t.wire == nil {
		w, seq, err := channel.Send([]v160.Frame{t.marker.frame()})
		if err != nil {
			return err
		}
		t.wire, t.sequence = w, seq
	}
	body, err := v160.Pack([][]byte{t.wire})
	if err != nil {
		return err
	}
	if _, err = t.owner.publish(ctx, t.next, [][]byte{body}, true); err != nil {
		return err
	}
	t.announced = true
	return nil
}

// Accept a specific authenticated SlotAck after the single session receive
// owner dispatches it. The acknowledgment is for the successor generation,
// never an arbitrary slot or prefix. Cleanup is independently retryable.
func (t *compactTransition) acceptAck(ctx context.Context, channel *v160.ReliableChannel, wire []byte) error {
	if !t.announced || channel == nil {
		return v160.ErrState
	}
	if !t.acknowledged {
		matched := false
		_, err := channel.Receive(wire, func(frames []v160.Frame) error {
			if err := t.validateAck(frames); err != nil {
				return err
			}
			matched = true
			return nil
		})
		if err != nil {
			return err
		}
		if !matched {
			return v160.ErrState
		}
		t.acknowledged = true
	}
	return t.finish(ctx)
}

// The shared receive owner validates slot feedback before committing replay state.
func (t *compactTransition) validateAck(frames []v160.Frame) error {
	if !t.announced || len(frames) != 1 || frames[0].Kind != v160.SlotAck || frames[0].Offset != t.next.Generation {
		return v160.ErrProtocol
	}
	return nil
}

func (t *compactTransition) finish(ctx context.Context) error {
	if t.finished {
		return nil
	}
	if !t.acknowledged {
		return v160.ErrState
	}
	if err := t.owner.registry.AcknowledgeDrain(t.old, t.marker.previousValidity, t.uids); err != nil {
		// A previous cleanup attempt may already have sealed the slot. Keep
		// the exact persisted drain digest as the only authorization to retry.
		p, e := t.owner.registry.Proof(t.old)
		if e != nil || p.Stage != v160.Sealed || !p.Drained || p.DrainDigest != t.marker.digest || p.DrainCount != t.marker.count {
			return errors.Join(err, e)
		}
	}
	if err := t.owner.deleteOwned(ctx, t.old); err != nil {
		return err
	}
	t.finished = true
	return nil
}

// Read cursor belongs to one traffic lane and stores at most one slot's UIDs.
// A physical message is consumed only after all its authenticated records
// have been accepted. Replays are handled by the shared reliability owner.
type compactReadCursor struct {
	folder     v160.Folder
	generation uint64
	validity   uint32
	uids       []uint32
}

type compactReadResult struct {
	receipts     []uint64
	acknowledged []uint64
}

func (r *compactReadCursor) readNext(ctx context.Context, owner *compactMailbox, channel *v160.ReliableChannel, apply func([]v160.Frame) error) ([]uint64, error) {
	result, err := r.readNextResult(ctx, owner, channel, apply)
	return result.receipts, err
}

func (r *compactReadCursor) readNextResult(ctx context.Context, owner *compactMailbox, channel *v160.ReliableChannel, apply func([]v160.Frame) error) (compactReadResult, error) {
	msg, err := r.fetchNext(ctx, owner)
	if err != nil {
		return compactReadResult{}, err
	}
	return r.consume(msg, channel, apply)
}

// Fetch does not mutate cursor or replay state and may run independently on
// each dedicated reader. The sole session owner calls consume afterwards.
func (r *compactReadCursor) fetchNext(ctx context.Context, owner *compactMailbox) (compactMessage, error) {
	if len(r.uids) >= r.folder.Type.Capacity() {
		return compactMessage{}, errCompactNotYetPublished
	}
	return owner.readCompactSelected(ctx, r.folder, uint32(len(r.uids)+1), r.validity, v160.MaxContainer, true)
}

func (r *compactReadCursor) consume(msg compactMessage, channel *v160.ReliableChannel, apply func([]v160.Frame) error) (compactReadResult, error) {
	var out compactReadResult
	uid := uint32(msg.uid)
	if len(r.uids) > 0 && uid <= r.uids[len(r.uids)-1] {
		return out, v160.ErrConflict
	}
	records, err := v160.Unpack(msg.body)
	if err != nil {
		return out, err
	}
	for _, wire := range records {
		result, err := channel.Receive(wire, apply)
		if err != nil {
			return out, err
		}
		out.acknowledged = append(out.acknowledged, result.Acknowledged...)
		if result.NeedsReceipt {
			out.receipts = append(out.receipts, result.Sequence)
		}
	}
	r.validity = msg.validity
	r.uids = append(r.uids, uid)
	return out, nil
}

// Discover exactly the next slot and authenticate its first record. A caller
// cannot skip unread old messages, invent a predecessor, or trust LIST shape.
// The resulting SlotAck proves the entire old physical inventory was read.
func (r *compactReadCursor) acceptSuccessor(ctx context.Context, owner *compactMailbox, channel *v160.ReliableChannel) ([]byte, error) {
	ack, _, err := r.acceptSuccessorReceipt(ctx, owner, channel)
	return ack, err
}

func (r *compactReadCursor) acceptSuccessorReceipt(ctx context.Context, owner *compactMailbox, channel *v160.ReliableChannel) ([]byte, uint64, error) {
	if r.validity == 0 || channel == nil {
		return nil, 0, v160.ErrState
	}
	next := r.folder
	next.Slot = (next.Slot + 1) % 64
	msg, err := owner.readCompactMessage(ctx, next, 1, 0, v160.MaxContainer)
	if err != nil {
		return nil, 0, err
	}
	return r.acceptSuccessorMessage(owner, channel, msg)
}

// Accept only an authenticated marker fetched by the dedicated reader worker.
// The receive owner still proves the complete predecessor inventory.
func (r *compactReadCursor) acceptSuccessorMessage(owner *compactMailbox, channel *v160.ReliableChannel, msg compactMessage) ([]byte, uint64, error) {
	if r.validity == 0 || channel == nil {
		return nil, 0, v160.ErrState
	}
	next := r.folder
	next.Slot = (next.Slot + 1) % 64
	records, err := v160.Unpack(msg.body)
	if err != nil || len(records) != 1 {
		return nil, 0, errors.Join(v160.ErrProtocol, err)
	}
	account, err := compactAccountDigest(owner.id)
	if err != nil {
		return nil, 0, err
	}
	var marker compactSlotMarker
	var ack []byte
	matched := false
	result, err := channel.Receive(records[0], func(frames []v160.Frame) error {
		if len(frames) != 1 {
			return v160.ErrProtocol
		}
		m, err := decodeCompactSlotMarker(frames[0])
		if err != nil {
			return err
		}
		if m.account != account || m.kind != r.folder.Type || m.from != r.folder.Slot || m.to != next.Slot || (r.generation != 0 && m.previousGeneration != r.generation) || m.previousValidity != r.validity || m.nextValidity != msg.validity {
			return v160.ErrConflict
		}
		if len(r.uids) < int(m.count) {
			return errCompactNotYetPublished
		}
		digest, err := v160.DigestUIDs(r.uids)
		if err != nil || len(r.uids) != int(m.count) || digest != m.digest {
			return errors.Join(v160.ErrConflict, err)
		}
		// Allocate the reliable acknowledgement before committing replay state.
		// Backpressure must leave the marker retryable.
		ack, _, err = channel.Send([]v160.Frame{{Kind: v160.SlotAck, Offset: m.generation}})
		if err != nil {
			return err
		}
		marker = m
		matched = true
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if !matched {
		return nil, 0, v160.ErrState
	}
	r.folder, r.generation, r.validity, r.uids = next, marker.generation, msg.validity, []uint32{uint32(msg.uid)}
	return ack, result.Sequence, nil
}
