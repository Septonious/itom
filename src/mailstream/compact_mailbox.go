package mailstream

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"itom.local/mailstream/v160"
)

// compactMailbox is the single mutation owner of one physical account at one
// endpoint. Multiple user/session leases share it and the same durable registry.
// A folder name is never sufficient evidence of ownership. The legacy Link
// is not wired to this owner yet; migration must not run both on a mailbox.
type compactMailbox struct {
	mu                sync.Mutex
	pipelineMu        sync.Mutex
	pipelineSerial    sync.Mutex
	pipeline          *compactAppendGroup
	pipeMu            sync.RWMutex // publishes replacement sockets to scheduling hints
	anchorSeq         uint32
	anchorUID         imap.UID
	trace             compactMailboxTrace
	pipe              *mailPipe
	registry          *v160.Registry
	account           string
	id                string
	client            bool
	selectedName      string
	selectedValidity  uint32
	watchPeer         bool
	nextPresenceCheck time.Time
}

func openCompactMailbox(ctx context.Context, cfg MailAccount, registry *v160.Registry, client bool) (*compactMailbox, error) {
	return openCompactMailboxAttempt(ctx, ctx, cfg, registry, client)
}

func openCompactMailboxAttempt(attempt, life context.Context, cfg MailAccount, registry *v160.Registry, client bool) (*compactMailbox, error) {
	if registry == nil {
		return nil, v160.ErrState
	}
	started := time.Now()
	p, err := openMailPipeAttempt(attempt, life, cfg)
	if err != nil {
		return nil, err
	}
	m := &compactMailbox{pipe: p, registry: registry, account: string(retentionKey(cfg)), id: cfg.ID, client: client}
	m.trace.connect.observe(time.Since(started), 0, 1, false)
	return m, nil
}

func (m *compactMailbox) currentPipe() *mailPipe {
	m.pipeMu.RLock()
	defer m.pipeMu.RUnlock()
	return m.pipe
}

func (m *compactMailbox) close() { m.currentPipe().close() }

func (m *compactMailbox) ownsDirection(t v160.Traffic) bool {
	if m.client {
		return t == v160.DataUp || t == v160.ControlUp
	}
	return t == v160.DataDown || t == v160.ControlDown
}

func (m *compactMailbox) check(fl v160.FolderLease) error {
	if fl.Account != m.account || !m.ownsDirection(fl.Folder.Type) {
		return v160.ErrConflict
	}
	return nil
}

// Bound each provider transaction, including the decoder. No retries are
// performed automatically for mutations with an unknown outcome.
func (m *compactMailbox) limit(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-m.pipe.done:
		return nil, ErrClosed
	case <-m.pipe.client.Closed():
		return nil, ErrClosed
	default:
	}
	delay := 15 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		delay = min(delay, time.Until(deadline))
	}
	stop := m.pipe.limit(delay)
	pipe := m.pipe
	cancel := context.AfterFunc(ctx, func() {
		pipe.closeCause.CompareAndSwap(nil, new("operation_canceled"))
		pipe.close()
	})
	return func() { stop(); cancel() }, nil
}

func (m *compactMailbox) create(ctx context.Context, lease v160.Lease, kind v160.Traffic, slot uint8) (result v160.FolderLease, resultErr error) {
	started := time.Now()
	defer func() { m.trace.create.observe(time.Since(started), 0, 1, resultErr != nil) }()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ownsDirection(kind) {
		return v160.FolderLease{}, v160.ErrConflict
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return v160.FolderLease{}, err
	}
	defer stop()
	folder := v160.Folder{Key: lease.Key, Type: kind, Slot: slot}
	fl, err := m.registry.Prepare(lease, m.account, folder)
	if err != nil {
		return v160.FolderLease{}, err
	}
	name, _ := folder.Name()
	if err := m.pipe.client.Create(name, nil).Wait(); err != nil {
		// Even ALREADYEXISTS is NOT evidence of ownership. Keep the durable
		// intent; no adoption and no deletion of a possibly foreign folder.
		return fl, fmt.Errorf("compact CREATE: %w", err)
	}
	st, err := m.status(name)
	if err != nil {
		return fl, err
	}
	if err = m.registry.ConfirmCreated(fl, st.UIDValidity, int(*st.NumMessages)); err != nil {
		return fl, err
	}
	return fl, nil
}

func (m *compactMailbox) status(name string) (result *imap.StatusData, resultErr error) {
	started := time.Now()
	defer func() { m.trace.status.observe(time.Since(started), 0, 1, resultErr != nil) }()
	st, err := m.pipe.client.Status(name, &imap.StatusOptions{UIDValidity: true, UIDNext: true, NumMessages: true}).Wait()
	if err != nil {
		return nil, err
	}
	if st == nil || st.UIDValidity == 0 || st.UIDNext == 0 || st.NumMessages == nil {
		return nil, v160.ErrProtocol
	}
	return st, nil
}

// publish reserves actual encoded MIME bytes and physical APPEND count in a
// single transaction. On failure only the provably unstarted tail is released.
// APPEND success without the exact UID proof remains uncertain, not refunded.
func (m *compactMailbox) publish(ctx context.Context, fl v160.FolderLease, bodies [][]byte, recovery bool, timings ...*compactAppendTiming) ([]v160.Reservation, error) {
	started := time.Now()
	m.mu.Lock()
	m.trace.lock.observe(time.Since(started), 0, 0, false)
	defer m.mu.Unlock()
	var timing *compactAppendTiming
	if len(timings) == 1 && timings[0] != nil && len(bodies) == 1 {
		timing = timings[0]
		timing.pipe = m.pipe.traceID
		timing.phase = "reserve"
	}
	if err := m.check(fl); err != nil {
		return nil, err
	}
	if len(bodies) == 0 || len(bodies) > maxContainerPackets {
		return nil, v160.ErrCapacity
	}
	encodeStart := time.Now()
	encoded := make([][]byte, len(bodies))
	sizes := make([]int, len(bodies))
	for i, body := range bodies {
		if len(body) == 0 || len(body) > v160.MaxContainer {
			return nil, v160.ErrCapacity
		}
		encoded[i] = encodeMail(body)
		sizes[i] = len(encoded[i])
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	total := 0
	for _, n := range sizes {
		total += n
	}
	m.trace.encode.observe(time.Since(encodeStart), total, len(bodies), false)
	reserveStart := time.Now()
	reserved, err := m.registry.Reserve(fl, sizes, recovery)
	m.trace.reserve.observe(time.Since(reserveStart), total, len(bodies), err != nil)
	if err != nil {
		return nil, err
	}
	cancelTail := func(start int) error {
		var result error
		for _, r := range reserved[start:] {
			result = errors.Join(result, m.registry.CancelUnsent(r))
		}
		return result
	}
	name, _ := fl.Folder.Name()
	for i, res := range reserved {
		if timing != nil {
			timing.phase = "before_append"
			timing.reservation = res.ID
		}
		stop, err := m.limit(ctx)
		if err != nil {
			if cancelErr := cancelTail(i); cancelErr != nil {
				return reserved, errors.Join(err, cancelErr)
			}
			return reserved[:i], err
		}
		literalStart := time.Now()
		cmd, err := m.pipe.startAppend(name, encoded[i])
		if timing != nil {
			timing.phase = "append_literal"
			timing.literalStart, timing.literalEnd = literalStart, time.Now()
		}
		m.trace.literal.observe(time.Since(literalStart), len(encoded[i]), 1, err != nil)
		var result *imap.AppendData
		if err == nil {
			tagStart := time.Now()
			result, err = cmd.Wait()
			if timing != nil {
				timing.phase = "append_tag"
				timing.tagEnd = time.Now()
				timing.tagOK = err == nil && result != nil
			}
			m.trace.appendTag.observe(time.Since(tagStart), len(encoded[i]), 1, err != nil || result == nil)
		}
		stop()
		if err == nil && result != nil {
			if timing != nil {
				timing.phase = "ledger_confirm"
			}
			confirmStart := time.Now()
			err = m.registry.ConfirmAppend(res, result.UIDValidity, uint32(result.UID))
			m.trace.confirm.observe(time.Since(confirmStart), len(encoded[i]), 1, err != nil)
		} else if err == nil {
			err = v160.ErrConflict
		}
		if err != nil {
			// A write/lost tag may have committed. Mark it before returning;
			// a crash before this update also converts Reserved to Uncertain.
			return reserved[:i+1], errors.Join(err, m.registry.UnknownAppend(res), cancelTail(i+1))
		}
	}
	return reserved, nil
}

func definitelyAbsent(err error) bool {
	var status *imap.Error
	return errors.As(err, &status) && status.Type == imap.StatusResponseTypeNo && status.Code == imap.ResponseCodeNonExistent
}

// Require an explicit NONEXISTENT status AND an empty exact LIST. Generic NO,
// partial listings, inaccessible folders and timed-out checks are not proofs.
func (m *compactMailbox) verifyAbsent(name string) error {
	return m.auditAbsence(name, false)
}

// After a tagged successful DELETE on a verified owned folder, Rambler can
// return a NO without a response code for both STATUS and an exact LIST of its old
// name. Enumerate the same session and direction and require tagged LIST
// success. An uncertain DELETE or a prepared lease needs the stricter proof.
func (m *compactMailbox) auditAbsence(name string, deleteConfirmed bool) error {
	_, err := m.status(name)
	pattern := name
	if !definitelyAbsent(err) {
		if !deleteConfirmed || !namedPeerMissing(err, name) {
			return errors.Join(v160.ErrConflict, err)
		}
		if _, err := v160.ParseFolder(name); err != nil {
			return err
		}
		// Canonical slot names end in a single base64url slot character.
		pattern = name[:len(name)-1] + "*"
	}
	cmd := m.pipe.client.List("", pattern, nil)
	conflict := false
	for count := 0; ; count++ {
		entry := cmd.Next()
		if entry == nil {
			break
		}
		if count >= v160.MaxAccountFolders {
			m.pipe.close()
			return v160.ErrCapacity
		}
		// An exact query must be empty. A scoped inventory may contain
		// canonical siblings only. Any unexpected entry invalidates the proof.
		if pattern == name || entry.Mailbox == name {
			conflict = true
		} else if _, err := v160.ParseFolder(entry.Mailbox); err != nil || !strings.HasPrefix(entry.Mailbox, strings.TrimSuffix(pattern, "*")) {
			conflict = true
		}
	}
	if err := cmd.Close(); err != nil {
		return err
	}
	if conflict {
		return v160.ErrConflict
	}
	return nil
}

// deleteOwned runs only under this account's mutation lock. Seal requires
// receipt/terminal completion for rotation, or an already-fenced session. A
// Prepared intent is never deleted, even when an identically named box exists.
// No refund until verified absence. A changed UIDVALIDITY quarantines the box.
func (m *compactMailbox) deleteOwned(ctx context.Context, fl v160.FolderLease) (resultErr error) {
	started := time.Now()
	defer func() { m.trace.delete.observe(time.Since(started), 0, 1, resultErr != nil) }()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(fl); err != nil {
		return err
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return err
	}
	defer stop()
	proof, err := m.registry.Proof(fl)
	if err != nil {
		return err
	}
	name, _ := fl.Folder.Name()
	if proof.Stage == v160.Prepared {
		if err = m.verifyAbsent(name); err != nil {
			return err
		}
		return m.registry.VerifyDeleted(fl, true)
	}
	if err := m.registry.Seal(fl, true); err != nil {
		return err
	}
	deleteConfirmed := false
	st, err := m.status(name)
	if err == nil {
		if proof.UIDValidity == 0 || st.UIDValidity != proof.UIDValidity || uint64(*st.NumMessages) > uint64(proof.Messages) || uint64(*st.NumMessages) < uint64(proof.Confirmed) {
			return v160.ErrConflict
		}
		if proof.Drained {
			if *st.NumMessages != proof.DrainCount {
				return v160.ErrConflict
			}
			uids, err := m.auditUIDs(name, proof.UIDValidity, proof.DrainCount)
			if err != nil {
				return err
			}
			digest, err := v160.DigestUIDs(uids)
			if err != nil || digest != proof.DrainDigest {
				return errors.Join(v160.ErrConflict, err)
			}
		}
		if err = m.pipe.client.Delete(name).Wait(); err != nil {
			// A lost DELETE tag is acceptable only if the following independent
			// audit proves absence. A dead pipe leaves all debt charged.
			if audit := m.verifyAbsent(name); audit != nil {
				return errors.Join(err, audit)
			}
			return m.registry.VerifyDeleted(fl, true)
		}
		deleteConfirmed = true
	} else if !definitelyAbsent(err) {
		return err
	}
	if err := m.auditAbsence(name, deleteConfirmed); err != nil {
		return err
	}
	return m.registry.VerifyDeleted(fl, true)
}

// Retire only the durable lease's folder set, including accounts no longer in
// the current grant. A missing account or failed audit leaves the lease fenced.
func retireCompactSession(ctx context.Context, registry *v160.Registry, lease v160.Lease, accounts map[string]*compactMailbox) error {
	if err := registry.Fence(lease); err != nil {
		return err
	}
	folders, err := registry.OwnedFolders(lease)
	if err != nil {
		return err
	}
	var result error
	for _, proof := range folders {
		owner := accounts[proof.Lease.Account]
		if owner == nil || owner.registry != registry {
			result = errors.Join(result, v160.ErrState)
			continue
		}
		result = errors.Join(result, owner.deleteOwned(ctx, proof.Lease))
	}
	if result != nil {
		return result
	}
	return registry.Release(lease)
}

// listCompactBootstrap discovers only canonical CU slot zero names belonging
// to the requested user, without trusting them or allocating a lease. Bound
// the entire LIST response, not just the number of successfully parsed names.
func (m *compactMailbox) listCompactBootstrap(ctx context.Context, user v160.UserID) (resultFolders []v160.Folder, resultErr error) {
	started := time.Now()
	defer func() { m.trace.list.observe(time.Since(started), 0, len(resultFolders), resultErr != nil) }()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.client || !user.Valid() {
		return nil, v160.ErrProtocol
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return nil, err
	}
	defer stop()
	cmd := m.pipe.client.List("", string(user)+"-CU-*", nil)
	var folders []v160.Folder
	seen := make(map[v160.Folder]bool)
	for i := 0; ; i++ {
		f := cmd.Next()
		if f == nil {
			break
		}
		if i >= v160.MaxAccountFolders {
			// Do not drain an unbounded malicious listing into memory.
			m.pipe.close()
			return nil, v160.ErrCapacity
		}
		parsed, err := v160.ParseFolder(f.Mailbox)
		if err == nil && parsed.Key.User == user && parsed.Type == v160.ControlUp && parsed.Slot == 0 && !seen[parsed] {
			seen[parsed] = true
			folders = append(folders, parsed)
		}
	}
	if err := cmd.Close(); err != nil {
		return nil, err
	}
	return folders, nil
}

// The peer creates its bootstrap reply asynchronously. Some providers return
// a generic NO or stall on SELECT of an absent mailbox. A successful empty
// exact LIST is only a read-side wait signal, never proof for deletion or
// ownership. Keep the strict absence audit unchanged.
func (m *compactMailbox) waitBootstrapReply(ctx context.Context, f v160.Folder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.client || !f.Valid() || f.Type != v160.ControlDown || f.Slot != 0 {
		return v160.ErrProtocol
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return err
	}
	defer stop()
	name, _ := f.Name()
	missing, err := m.peerListAbsent(name)
	if namedPeerMissing(err, name) || definitelyAbsent(err) {
		return errCompactNotYetPublished
	}
	if err != nil {
		return err
	}
	if missing {
		return errCompactNotYetPublished
	}
	return nil
}

// peerListAbsent is a read-side observation, never deletion or refund proof.
// Call only with the mailbox lock and command deadline already held.
func (m *compactMailbox) peerListAbsent(name string) (bool, error) {
	cmd := m.pipe.client.List("", name, nil)
	found := false
	for n := 0; ; n++ {
		entry := cmd.Next()
		if entry == nil {
			break
		}
		if n >= v160.MaxAccountFolders {
			m.pipe.close()
			return false, v160.ErrCapacity
		}
		// An unexpected result is not reliable absence evidence.
		found = true
	}
	if err := cmd.Close(); err != nil {
		return false, err
	}
	return !found, nil
}

// A named missing peer slot is a read-side wait hint only, never deletion proof.
func namedPeerMissing(err error, name string) bool {
	var status *imap.Error
	if !errors.As(err, &status) || status.Type != imap.StatusResponseTypeNo || status.Code != "" {
		return false
	}
	prefix := "Mailbox doesn't exist: " + name
	return status.Text == prefix || strings.HasPrefix(status.Text, prefix+" (")
}

func genericMailboxNO(err error) bool {
	var status *imap.Error
	return errors.As(err, &status) && status.Type == imap.StatusResponseTypeNo && status.Code == ""
}

// readCompactAt reads one bounded peer publication with no CREATE or other
// mutation. The returned bytes are not authenticated; the caller must verify
// the handshake/record in the session context. For subsequent reads the
// initial UIDVALIDITY is mandatory. This is the bootstrap path, not a bulk
// receive loop; the latter will own a persistent selected reader.
func (m *compactMailbox) readCompactAt(ctx context.Context, f v160.Folder, sequence, expectedValidity uint32, maxBody int) ([]byte, uint32, error) {
	if f.Slot != 0 || f.Type.Capacity() != 512 || maxBody > 8192 {
		return nil, 0, v160.ErrProtocol
	}
	msg, err := m.readCompactMessage(ctx, f, sequence, expectedValidity, maxBody)
	return msg.body, msg.validity, err
}

type compactMessage struct {
	fetchStarted, fetchFinished            time.Time
	inventoryVisible, uidObserved, decoded time.Time
	body                                   []byte
	validity                               uint32
	uid                                    imap.UID
}

func (m *compactMailbox) readCompactMessage(ctx context.Context, f v160.Folder, sequence, expectedValidity uint32, maxBody int) (compactMessage, error) {
	return m.readCompactSelected(ctx, f, sequence, expectedValidity, maxBody, false)
}

// Steady-state reads retain the selected mailbox. NOOP is needed only at
// the observed tail, not before every FETCH. Never reuse a selected cursor
// after an unsolicited EXPUNGE or a different mailbox/UIDVALIDITY.
func (m *compactMailbox) readCompactSelected(ctx context.Context, f v160.Folder, sequence, expectedValidity uint32, maxBody int, reuse bool) (compactMessage, error) {
	messages, err := m.readCompactRange(ctx, f, sequence, expectedValidity, maxBody, reuse, 1)
	if err != nil {
		return compactMessage{}, err
	}
	return messages[0], nil
}

// compactReadReady is only a scheduling hint, not inventory/ownership proof.
// A closed or invalidated reader is scheduled immediately for normal error handling.
func (m *compactMailbox) compactReadReady(f v160.Folder, sequence uint32) bool {
	p := m.currentPipe()
	if p.invalid.Load() {
		return true
	}
	select {
	case <-p.done:
		return true
	default:
	}
	name, err := f.Name()
	if err != nil {
		return true
	}
	box := p.client.Mailbox()
	return box != nil && box.Name == name && box.NumMessages >= sequence
}

type compactIdleRead struct {
	audit bool
	hold  time.Duration
	stop  <-chan struct{}
}

func (m *compactMailbox) readCompactRange(ctx context.Context, f v160.Folder, sequence, expectedValidity uint32, maxBody int, reuse bool, page int, idleControl ...compactIdleRead) (messages []compactMessage, readErr error) {
	started := time.Now()
	defer func() {
		if len(messages) == 0 {
			m.trace.fetchEmpty.observe(time.Since(started), 0, 0, compactTraceReadFailure(readErr))
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !f.Valid() || m.ownsDirection(f.Type) || sequence == 0 || sequence > uint32(f.Type.Capacity()) || maxBody <= 0 || maxBody > v160.MaxContainer || page < 1 || page > 16 {
		return nil, v160.ErrProtocol
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return nil, err
	}
	defer stop()
	name, _ := f.Name()
	if m.pipe.invalid.Load() {
		return nil, fmt.Errorf("reader invalidated before SELECT: %w", v160.ErrConflict)
	}
	var validity, count uint32
	box := m.pipe.client.Mailbox()
	if reuse && box != nil && box.Name == name && m.selectedName == name && m.selectedValidity != 0 {
		validity, count = m.selectedValidity, box.NumMessages
		if count < sequence && len(idleControl) == 1 && idleControl[0].hold > 0 && expectedValidity != 0 && expectedValidity == validity && m.pipe.client.Caps().Has(imap.CapIdle) {
			// The selected CONTROL reader owns its socket. Observe EXISTS
			// while idle, then pipeline a bounded sequence FETCH after DONE.
			// Never commit a message until the IDLE and FETCH tags both pass.
			var audit *imapclient.Command
			var auditStart time.Time
			if idleControl[0].audit {
				// Queue NOOP before IDLE. The continuation is received only
				// after the preceding command, so already queued updates are
				// audited without an extra serial network round trip.
				auditStart = time.Now()
				audit = m.pipe.client.Noop()
			}
			enterStart := time.Now()
			idle, e := m.pipe.client.Idle()
			// Entry includes the preceding pipelined audit's service time.
			m.trace.idleEnter.observe(time.Since(enterStart), 0, 1, e != nil)
			if e != nil {
				return nil, e
			}
			if audit != nil {
				e = audit.Wait()
				auditElapsed := time.Since(auditStart)
				m.trace.noop.observe(auditElapsed, 0, 1, e != nil)
				// This overlaps IDLE entry; it is not isolated NOOP service time.
				m.trace.idleAudit.observe(auditElapsed, 0, 1, e != nil)
				if e != nil {
					_ = idle.Close()
					_ = idle.Wait()
					return nil, e
				}
			}
			waitStart := time.Now()
			var waitStat *compactTraceStat
			timer := time.NewTimer(idleControl[0].hold)
		waiting:
			for {
				box = m.pipe.client.Mailbox()
				if box == nil || box.Name != name || m.pipe.invalid.Load() || box.NumMessages > uint32(f.Type.Capacity()) {
					waitStat = &m.trace.idleInterrupt
					break
				}
				if box.NumMessages >= sequence {
					waitStat = &m.trace.idleNotify
					break
				}
				select {
				case <-m.pipe.wake:
				case <-timer.C:
					waitStat = &m.trace.idleWatchdog
					break waiting
				case <-idleControl[0].stop:
					waitStat = &m.trace.idleInterrupt
					break waiting
				case <-ctx.Done():
					waitStat = &m.trace.idleInterrupt
					break waiting
				case <-m.pipe.client.Closed():
					waitStat = &m.trace.idleInterrupt
					break waiting
				}
			}
			timer.Stop()
			visible := time.Now()
			waitStat.observe(visible.Sub(waitStart), 0, 1, false)
			e = idle.Close()
			m.trace.idleDoneSend.observe(time.Since(visible), 0, 1, e != nil)
			if e != nil {
				return nil, e
			}
			box = m.pipe.client.Mailbox()
			if box == nil || box.Name != name || m.pipe.invalid.Load() || box.NumMessages > uint32(f.Type.Capacity()) {
				_ = idle.Wait()
				return nil, v160.ErrConflict
			}
			count = box.NumMessages
			if count >= sequence {
				last := min(count, sequence+uint32(page)-1)
				found, e := m.fetchCompactSelected(sequence, last, validity, maxBody)
				// FETCH is pipelined after DONE; this is only the remaining wait
				// for the IDLE tag after FETCH, not total DONE-to-tag latency.
				waitDone := time.Now()
				doneErr := idle.Wait()
				m.trace.idleDoneWaitAfterFetch.observe(time.Since(waitDone), 0, 1, doneErr != nil)
				if doneErr != nil || e != nil {
					return nil, errors.Join(doneErr, e)
				}
				if m.pipe.invalid.Load() {
					return nil, v160.ErrConflict
				}
				for i := range found {
					found[i].inventoryVisible = visible
				}
				m.anchorSeq, m.anchorUID = last, found[len(found)-1].uid
				return found, nil
			}
			waitDone := time.Now()
			e = idle.Wait()
			m.trace.idleDoneWaitEmpty.observe(time.Since(waitDone), 0, 1, e != nil)
			if e != nil {
				return nil, e
			}
			box = m.pipe.client.Mailbox()
			if box == nil || box.Name != name || m.pipe.invalid.Load() {
				return nil, v160.ErrConflict
			}
			count = box.NumMessages
			// The ordinary NOOP below audits a lost/coalesced notification
			// or retired mailbox after the bounded repair timeout.
		}
		if count < sequence {
			pollStart := time.Now()
			e := m.pipe.client.Noop().Wait()
			pollEnd := time.Now()
			m.trace.noop.observe(pollEnd.Sub(pollStart), 0, 1, e != nil)
			if e != nil {
				return nil, e
			}
			box = m.pipe.client.Mailbox()
			if box == nil || box.Name != name || m.pipe.invalid.Load() {
				return nil, fmt.Errorf("reader invalidated after NOOP: %w", v160.ErrConflict)
			}
			m.pipe.latency.Store(int64(pollEnd.Sub(pollStart)))
			m.pipe.latencyAt.Store(pollEnd.UnixNano())
			count = box.NumMessages
		}
	} else {
		selectStart := time.Now()
		selected, err := m.pipe.client.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
		m.trace.selectBox.observe(time.Since(selectStart), 0, 1, err != nil)
		if err != nil {
			m.selectedName, m.selectedValidity = "", 0
			if m.watchPeer && expectedValidity != 0 && definitelyAbsent(err) && m.verifyAbsent(name) == nil {
				return nil, errCompactPeerRetired
			}
			if expectedValidity == 0 && namedPeerMissing(err, name) {
				return nil, errCompactNotYetPublished
			}
			if expectedValidity == 0 && genericMailboxNO(err) {
				missing, e := m.peerListAbsent(name)
				if namedPeerMissing(e, name) || definitelyAbsent(e) {
					return nil, errCompactNotYetPublished
				}
				if e != nil {
					return nil, e
				}
				if missing {
					return nil, errCompactNotYetPublished
				}
			}
			return nil, err
		}
		if selected == nil {
			return nil, v160.ErrProtocol
		}
		validity, count = selected.UIDValidity, selected.NumMessages
		if m.selectedName != name || m.selectedValidity != validity {
			m.anchorSeq, m.anchorUID = 0, 0
		}
		m.selectedName, m.selectedValidity = name, validity
	}
	if validity == 0 || (expectedValidity != 0 && validity != expectedValidity) || count > uint32(f.Type.Capacity()) || m.pipe.invalid.Load() {
		return nil, fmt.Errorf("SELECT inventory validity=%d expected=%d count=%d invalidated=%t: %w", validity, expectedValidity, count, m.pipe.invalid.Load(), v160.ErrConflict)
	}
	if count < sequence {
		if m.watchPeer && expectedValidity != 0 && time.Now().After(m.nextPresenceCheck) {
			m.nextPresenceCheck = time.Now().Add(time.Second)
			if _, e := m.status(name); definitelyAbsent(e) && m.verifyAbsent(name) == nil {
				return nil, errCompactPeerRetired
			}
		}
		return nil, errCompactNotYetPublished
	}
	// This is the first observation in this read of a sufficient validated
	// inventory, not the actual provider publication time.
	visible := time.Now()
	last := min(count, sequence+uint32(page)-1)
	messages, err = m.fetchCompactSelected(sequence, last, validity, maxBody)
	if err == nil {
		for i := range messages {
			messages[i].inventoryVisible = visible
		}
		m.anchorSeq, m.anchorUID = last, messages[len(messages)-1].uid
	}
	return messages, err
}

// Caller holds the mailbox lock and an active command deadline.
func (m *compactMailbox) fetchCompactSelected(sequence, last, validity uint32, maxBody int) (messages []compactMessage, readErr error) {
	// A malicious provider that ignores PARTIAL is still bounded by the literal
	// size check before allocation. Allow modest MIME refolding overhead.
	maxMIME := 2*int64(maxBody) + 2048
	section := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: maxMIME + 1}}
	var set imap.SeqSet
	set.AddRange(sequence, last)
	fetchStart := time.Now()
	fetchedBytes, fetchedItems := 0, 0
	defer func() { m.trace.fetch.observe(time.Since(fetchStart), fetchedBytes, fetchedItems, readErr != nil) }()
	cmd := m.pipe.client.Fetch(set, &imap.FetchOptions{UID: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{section}})
	result := make([]compactMessage, 0, last-sequence+1)
	var previousUID imap.UID
	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		if len(result) == cap(result) || msg.SeqNum != sequence+uint32(len(result)) {
			m.pipe.close()
			return nil, v160.ErrProtocol
		}
		var raw []byte
		var size int64
		var uid imap.UID
		var uidObserved time.Time
		for item := msg.Next(); item != nil; item = msg.Next() {
			switch item := item.(type) {
			case imapclient.FetchItemDataUID:
				uid = item.UID
				uidObserved = time.Now()
			case imapclient.FetchItemDataRFC822Size:
				size = item.Size
			case imapclient.FetchItemDataBodySection:
				if item.Literal == nil || raw != nil || item.Literal.Size() > maxMIME {
					m.pipe.close()
					return nil, v160.ErrCapacity
				}
				raw, readErr = readMailLiteralBounded(item.Literal, maxMIME)
				if readErr != nil {
					m.pipe.close()
					return nil, readErr
				}
			}
		}
		if uid <= previousUID || size <= 0 || size != int64(len(raw)) {
			m.pipe.close()
			return nil, v160.ErrProtocol
		}
		decodeStart := time.Now()
		body, err := decodeMailBodyBounded(raw, maxBody, int(maxMIME))
		m.trace.decode.observe(time.Since(decodeStart), len(raw), 1, err != nil)
		fetchedBytes += len(raw)
		fetchedItems++
		if err != nil || len(body) == 0 || len(body) > maxBody {
			m.pipe.close()
			return nil, errors.Join(v160.ErrProtocol, err)
		}
		result = append(result, compactMessage{body: body, validity: validity, uid: uid, uidObserved: uidObserved, decoded: time.Now()})
		previousUID = uid
	}
	if err := cmd.Close(); err != nil {
		return nil, err
	}
	if m.pipe.invalid.Load() || len(result) != cap(result) {
		return nil, v160.ErrProtocol
	}
	finished := time.Now()
	for i := range result {
		result[i].fetchStarted, result[i].fetchFinished = fetchStart, finished
	}
	return result, nil
}

// STATUS does not change the selected mailbox. Its result is only a
// discovery hint; acceptSuccessorReceipt still authenticates the marker,
// exact predecessor UID inventory and both UIDVALIDITY values.
func (m *compactMailbox) compactSlotExists(ctx context.Context, f v160.Folder) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !f.Valid() || m.ownsDirection(f.Type) {
		return false, v160.ErrProtocol
	}
	stop, err := m.limit(ctx)
	if err != nil {
		return false, err
	}
	defer stop()
	name, _ := f.Name()
	st, err := m.status(name)
	if definitelyAbsent(err) || namedPeerMissing(err, name) {
		return false, nil
	}
	if genericMailboxNO(err) {
		missing, e := m.peerListAbsent(name)
		if namedPeerMissing(e, name) || definitelyAbsent(e) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if missing {
			return false, nil
		}
	}
	if err != nil {
		return false, err
	}
	return *st.NumMessages > 0, nil
}

var errCompactPeerRetired = errors.New("compact peer control folder verified absent")
var errCompactNotYetPublished = errors.New("compact peer publication not yet visible")

// auditUIDs runs under the account owner lock. Bound UID ranges before
// expanding them: a provider cannot force a multi-gigabyte allocation.
func (m *compactMailbox) auditUIDs(name string, validity, count uint32) (uids []uint32, err error) {
	if count > 512 || validity == 0 {
		return nil, v160.ErrProtocol
	}
	selected, err := m.pipe.client.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, m.pipe.client.Unselect().Wait()) }()
	if selected == nil || selected.UIDValidity != validity || selected.NumMessages != count {
		return nil, v160.ErrConflict
	}
	if count == 0 {
		return nil, nil
	}
	result, err := m.pipe.client.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, v160.ErrProtocol
	}
	set, ok := result.All.(imap.UIDSet)
	if !ok || set.Dynamic() {
		return nil, v160.ErrProtocol
	}
	uids = make([]uint32, 0, count)
	var prior uint32
	for _, r := range set {
		start, end := uint32(r.Start), uint32(r.Stop)
		if start <= prior || end < start || uint64(end)-uint64(start)+1 > uint64(count)-uint64(len(uids)) {
			return nil, v160.ErrProtocol
		}
		for n := uint64(start); n <= uint64(end); n++ {
			uids = append(uids, uint32(n))
		}
		prior = end
	}
	if len(uids) != int(count) {
		return nil, v160.ErrConflict
	}
	return uids, nil
}
