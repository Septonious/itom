package mailstream

import (
	"context"
	"errors"
	"time"

	imap "github.com/emersion/go-imap/v2"
)

func taggedNo(err error) bool {
	var status *imap.Error
	return errors.As(err, &status) && status.Type == imap.StatusResponseTypeNo
}

func missingMailbox(err error) bool {
	var status *imap.Error
	if !errors.As(err, &status) || status.Type != imap.StatusResponseTypeNo {
		return false
	}
	// Older providers omit NONEXISTENT. Explicit temporary/permission
	// response codes must never trigger a metadata mutation.
	return status.Code == "" || status.Code == imap.ResponseCodeNonExistent || status.Code == imap.ResponseCodeTryCreate
}

// Retry only accounts that have never entered service. Published queues,
// replay state and established readers are never replaced by this loop.
// Each failed attempt closes its sockets before releasing the login gate.
var errAccountDormant = errors.New("MAILSTREAM_ACCOUNT_DORMANT")
var errControlAwaitingServer = errors.New("MAILSTREAM_CONTROL_AWAITING_SERVER")

func (a *mailAccountState) startControls() (*mailPipe, *mailPipe, error) {
	for attempt := uint32(0); ; attempt++ {
		a.mu.Lock()
		if a.unallocated.Load() {
			a.mu.Unlock()
			return nil, nil, errAccountDormant
		}
		startup, cancel := context.WithCancel(a.ctx)
		a.startupStop = cancel
		a.startupAttempts++
		a.startupRetryAt = time.Time{}
		a.failure = ""
		a.mu.Unlock()
		// Bound the first LOGIN, not mailbox recovery or subsequent commands.
		// A healthy account waiting behind a slow provider authentication
		// must get its turn; retry progressively longer with existing backoff.
		loginBudget := min(15*time.Second, 2500*time.Millisecond*time.Duration(1<<min(attempt, 3)))
		control, writer, err := a.openControlsBudget(startup, loginBudget)
		cancel()
		a.mu.Lock()
		a.startupStop = nil
		dormant := a.unallocated.Load()
		a.mu.Unlock()
		if dormant && err != nil {
			return nil, nil, errAccountDormant
		}
		if err == nil || a.ctx.Err() != nil || errors.Is(err, ErrAuth) || errors.Is(err, ErrStorage) {
			return control, writer, err
		}
		delay := time.Second * time.Duration(1<<min(attempt, 4))
		if errors.Is(err, errControlAwaitingServer) {
			delay = 2 * time.Second
		}
		// Account-specific staggering keeps retries from becoming a new
		// simultaneous provider connection burst after a shared outage.
		for _, b := range a.config.ID {
			delay += time.Duration(b%17) * time.Millisecond
		}
		a.mu.Lock()
		a.startupRetryAt = time.Now().Add(delay)
		a.mu.Unlock()
		a.link.notify()
		timer := time.NewTimer(delay)
		select {
		case <-a.ctx.Done():
			timer.Stop()
			return nil, nil, context.Cause(a.ctx)
		case <-a.startupWake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (a *mailAccountState) openControls(attempt context.Context) (*mailPipe, *mailPipe, error) {
	return a.openControlsBudget(attempt, 15*time.Second)
}
func (a *mailAccountState) openControlsBudget(attempt context.Context, loginBudget time.Duration) (control, writer *mailPipe, err error) {
	// Reserve two of four login slots for authenticated role preparation.
	if a.link.bootstrapLogin != nil {
		select {
		case a.link.bootstrapLogin <- struct{}{}:
		case <-attempt.Done():
			return nil, nil, attempt.Err()
		}
		defer func() { <-a.link.bootstrapLogin }()
	}
	select {
	case a.link.login <- struct{}{}:
	case <-attempt.Done():
		return nil, nil, attempt.Err()
	}
	defer func() {
		if err != nil && control != nil {
			control.close()
		}
		<-a.link.login
	}()
	stage := "control_login"
	defer func() {
		if err != nil {
			a.failedStage(stage, err)
		}
	}()
	a.phase(stage)
	loginCtx, stopLogin := context.WithTimeout(attempt, loginBudget)
	control, err = openMailPipeAttempt(loginCtx, a.ctx, a.config)
	loginErr := loginCtx.Err()
	stopLogin()
	if loginErr != nil {
		if control != nil {
			control.close()
			control = nil
		}
		err = loginErr
	}
	if err != nil {
		return
	}
	stopAttempt := context.AfterFunc(attempt, control.close)
	defer func() {
		if !stopAttempt() && err == nil {
			err = attempt.Err()
			control.close()
		}
	}()
	control.onPacket = func(packet []byte) {
		a.downBytes.Add(uint64(len(packet)))
		a.link.note("received", a.config.ID, packet, 0, true)
	}
	if !a.link.client {
		control.onControlConsumed = a.controlConsumed
	}
	control.uidControl.Store(true)
	control.controlPollDelay = a.controlReadDelay
	// A missing-folder SELECT/STATUS can stall instead of returning NONEXISTENT.
	// Inventory the two owned control names with LIST first; do not CREATE
	// existing folders, since some providers stall that redundant mutation too.
	stage = "namespace_owner"
	a.phase(stage)
	stop := control.limit(15 * time.Second)
	err = a.link.bindFolderNamespace(attempt, control, a.config.ServerCreatesControls)
	stop()
	if err != nil {
		return
	}
	stage = "control_list"
	a.phase(stage)
	stop = control.limit(15 * time.Second)
	folders, listErr := control.client.List("", a.link.folderPrefix()+"-*", nil).Collect()
	stop()
	if listErr != nil {
		err = listErr
		return
	}
	a.link.observeFolderAliases(folders)
	control.knownFolders = map[string]bool{}
	for n, folder := range []string{a.link.controlFolder(false), a.link.controlFolder(true)} {
		if listedControlFolder(folders, folder) {
			control.knownFolders[folder] = true
			continue
		}
		// Some providers return incomplete wildcard listings. Verify the exact
		// name before mutating metadata, even when the wildcard was empty.
		stage = "control_verify_presence"
		a.phase(stage)
		stop = control.limit(15 * time.Second)
		exact, exactErr := control.client.List("", folder, nil).Collect()
		stop()
		if exactErr != nil {
			err = exactErr
			return
		}
		if listedControlFolder(exact, folder) {
			control.knownFolders[folder] = true
			continue
		}
		if a.link.client && a.config.ServerCreatesControls {
			// The server alone creates both shared folders. A simultaneous
			// CREATE from the phone can deadlock provider metadata handling.
			stage = "control_wait_server"
			a.phase(stage)
			// Keep this authenticated connection while the server creates the
			// folder. A short bounded LIST wait avoids redundant LOGIN bursts.
			deadline := time.Now().Add(3 * time.Second)
			for !time.Now().After(deadline) {
				select {
				case <-attempt.Done():
					err = attempt.Err()
					return
				case <-time.After(150 * time.Millisecond):
				}
				stop = control.limit(time.Second)
				found, e := control.client.List("", folder, nil).Collect()
				stop()
				if e != nil {
					err = e
					return
				}
				if listedControlFolder(found, folder) {
					control.knownFolders[folder] = true
					break
				}
			}
			if control.knownFolders[folder] {
				continue
			}
			err = errControlAwaitingServer
			return
		}
		stage = []string{"control_create_incoming", "control_create_outgoing"}[n]
		a.phase(stage)
		stop = control.limit(15 * time.Second)
		err = control.client.Create(folder, nil).Wait()
		stop()
		if err == nil {
			control.knownFolders[folder] = true
			continue
		}
		if !taggedNo(err) {
			return
		}
		// The peer may have created it after our LIST. Verify presence with
		// LIST before SELECT; a permission refusal is not proof of existence.
		createErr := err
		stage = "control_verify_creation"
		a.phase(stage)
		stop = control.limit(15 * time.Second)
		found, verifyErr := control.client.List("", folder, nil).Collect()
		stop()
		if verifyErr != nil {
			err = verifyErr
			return
		}
		if !listedControlFolder(found, folder) {
			err = createErr
			return
		}
		err = nil
		control.knownFolders[folder] = true
	}
	stage = "control_select"
	a.phase(stage)
	stop = control.limit(15 * time.Second)
	_, err = control.selectLog(a.link.controlFolder(false), true)
	stop()
	if err != nil {
		return
	}
	stage = "control_inventory"
	a.phase(stage)
	options := &imap.StatusOptions{UIDNext: true, UIDValidity: true, NumMessages: true}
	stop = control.limit(15 * time.Second)
	initial, statusErr := control.client.Status(a.link.controlFolder(true), options).Wait()
	stop()
	if statusErr != nil {
		err = statusErr
		return
	}
	if initial == nil || initial.UIDNext == 0 || initial.UIDValidity == 0 || initial.NumMessages == nil {
		err = ErrProtocol
		return
	}
	a.mu.Lock()
	a.maintenance.initialOut = uidWatermark{initial.UIDValidity, uint32(initial.UIDNext) - 1}
	a.maintenance.writes = make(map[imap.UID]controlWrite)
	a.maintenance.initialMessages = *initial.NumMessages
	a.maintenance.pendingMessages = 0
	a.mu.Unlock()
	// Both peers bootstrap on their selected control connection. Independent
	// APPEND writers are opened only after authenticated session admission.
	return
}

func listedControlFolder(folders []*imap.ListData, name string) bool {
	for _, folder := range folders {
		if folder.Mailbox == name {
			return true
		}
	}
	return false
}

// Prepare only within the authenticated grant; cancellation and retry are
// generation-scoped. Standing CONTROL survives a transient role timeout.
func (a *mailAccountState) prepareInitial(id SessionID) {
	for attempts := 0; ; {
		a.link.mu.Lock()
		current := a.link.attached == id && a.link.grantSession == id && a.link.grant[a.config.ID]
		change := a.link.changed
		a.link.mu.Unlock()
		if !current || a.ctx.Err() != nil {
			return
		}
		a.mu.Lock()
		ready, failed := a.ready, a.failed
		a.mu.Unlock()
		if failed {
			return
		}
		if !ready {
			select {
			case <-a.ctx.Done():
				return
			case <-change:
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}
		err := a.attach(id)
		if err == nil || errors.Is(err, ErrAuth) || a.ctx.Err() != nil {
			return
		}
		delay := time.Second * time.Duration(1<<min(attempts, 3))
		attempts++
		a.mu.Lock()
		a.roleRetryAt = time.Now().Add(delay)
		a.mu.Unlock()
		a.link.notify()
		timer := time.NewTimer(delay)
		select {
		case <-a.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (l *IMAPLink) waitLocalReady(ctx context.Context, id SessionID, minimum int) error {
	for {
		l.mu.Lock()
		current := l.attached == id
		change := l.changed
		l.mu.Unlock()
		if !current {
			return ErrClosed
		}
		n := 0
		for _, a := range l.accounts {
			if !l.peerAllows(a.config.ID, id) {
				continue
			}
			a.mu.Lock()
			ready := a.ready && !a.failed && a.id == id && a.data != nil && a.writer != nil && a.controlWriter != nil && !a.scaleBlocked.Load() && !a.parking.Load()
			a.mu.Unlock()
			if ready {
				n++
			}
		}
		if n >= minimum {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.ctx.Done():
			return ErrClosed
		case <-change:
		case <-time.After(25 * time.Millisecond):
		}
	}
}
