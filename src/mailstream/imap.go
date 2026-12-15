package mailstream

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/ascii85"
	"encoding/binary"
	"errors"
	"io"
	"itom.local/mailstream/pathdiag"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

type MailAccount struct {
	// Managed peers leave shared control-folder creation to the standing server.
	ServerCreatesControls bool                    `json:"-"`
	Reclamation           *ReclamationCoordinator `json:"-"`
	ID                    string                  `json:"id"`
	Host                  string                  `json:"host"`
	Port                  int                     `json:"port"`
	Username              string                  `json:"username"`
	Password              string                  `json:"password"`
	Roots                 *x509.CertPool          `json:"-"` // trusted test CA; verification always enabled
	DialIP                string                  `json:"dial_ip,omitempty"`
	Dialer                NetworkDialer           `json:"-"`
}
type NetworkDialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

// Unverified provider storage is always charged against this finite budget.
// Only audited collection may refund it; unavailable cleanup applies backpressure.
const prototypePhysicalBudget = 64 << 20

// A durable, finite escape hatch for authenticated storage recovery only.
// Ordinary application/control traffic cannot borrow it.
const maintenanceReserve = 64 << 10
const maximumRetentionBudget = prototypePhysicalBudget + maintenanceReserve
const maxMailPlain = 256 << 10

type mailWork struct {
	expanded bool
	burstUntil   time.Time
	feedbackUntil time.Time
	joinFeedback bool
	queuedAt time.Time
	target   *mailPipe
	body     []byte
	control  bool
	feedback bool
	recovery bool
	charge   int
}
type writerOperation struct {
	scale       int // -1: park, +1: resume, 0: existing operation
	scaleCtx    context.Context
	cleanup     *cleanupJob
	maintenance bool
	enable      bool
	roleCtx     context.Context
	loginHeld   bool
	done        chan error
}
type mailCommand struct {
	run  func(*mailPipe) error
	done chan error
}
type mailAccountState struct {
	round atomic.Pointer[verifiedRound]
	startupStop                                                context.CancelFunc
	roleAttemptID                                              SessionID // attachMu owner
	roleAttemptCount                                           int       // attachMu owner
	roleAttemptStarted                                         time.Time // mu owner
	roleAttemptElapsed                                         time.Duration
	roleAttempts                                               int
	roleRetryAt                                                time.Time
	startupWake                                                chan struct{}
	interactive                                                chan mailWork
	feedbackQueue                                              chan mailWork
	growing                                                    chan struct{}
	link                                                       *IMAPLink
	config                                                     MailAccount
	ctx                                                        context.Context
	cancel                                                     context.CancelFunc
	mu                                                         sync.Mutex
	ready, failed                                              bool
	stopped                                                    chan struct{}
	unallocated                                                atomic.Bool
	scaleBlocked                                               atomic.Bool
	stage                                                      string
	failure                                                    string
	startupAttempts                                            uint32
	startupRetryAt                                             time.Time
	control, writer, data                                      *mailPipe
	controlWriter                                              *mailPipe
	writerRecovering                                           bool
	writerReconnects                                           uint64
	writerRecoveryReason                                       string
	writerRecoveryStop                                         context.CancelFunc
	dataDone                                                   chan struct{}
	attachStop, dataStop                                       context.CancelFunc
	id                                                         SessionID
	attachMu                                                   sync.Mutex
	fast                                                       chan mailWork
	bulk                                                       chan mailWork
	spent                                                      int
	queuedBytes                                                int
	controlQueued                                              int
	bulkBlocked                                                bool
	collectionPaged                                            bool   // provider refused or timed out a collection
	collectionPageLimit                                        uint64 // adaptive per-account retry message ceiling
	reserved, recovered                                        int
	storageKey                                                 []byte
	appended, received                                         atomic.Uint64
	dataAppendCount, controlAppendCount                        atomic.Uint64
	dataMIMEBytes, controlMIMEBytes                            atomic.Uint64
	appendLatency                                              atomic.Int64
	interactiveQueueUS, interactiveTagUS, interactiveAppendUS  atomic.Int64
	feedbackWaitUS, feedbackPeakUS                             atomic.Int64
	feedbackShared                                             atomic.Uint64
 actorControlStarts,actorControlOverlaps atomic.Uint64
	controlServiceMean, controlServiceJitter, controlServiceAt atomic.Int64
	controlReconnects                                          atomic.Uint64
	delayedControlSkips, delayedControlFallbacks                atomic.Uint64
	delayedDataSkips, delayedDataFallbacks                      atomic.Uint64
	retired                                                    atomic.Uint64
	segments                                                   map[segmentKey]*segmentRecord
	remoteSegments                                             map[segmentKey]*segmentRecord
	routes                                                     map[uint32]uint32
	routesChanged                                              chan struct{}
	routeSession                                               SessionID
	routeConsumed                                              uint32
	parking, reclaiming                                        atomic.Bool
	collectionBorrowedAt                                       atomic.Int64
	collectRemote                                              bool // Account.mu: alternate eligible ownership directions
	writerOps                                                  chan writerOperation
	delivery                                                   [replaySlots]deliverySample
	streams                                                    map[uint32]bool
	rtt, rttAt                                                 time.Duration
	upBytes, downBytes                                         atomic.Uint64
	recoveryFailure                                            string
	maintenance                                                retentionMaintenance
}

type IMAPLink struct {
	readerAdvice readerAdvice
	field atomic.Pointer[fieldCapture]
	dnsStartup          func(context.Context, *DNSConfig)
	bootstrapRelease    chan struct{}
	bootstrapOnce       sync.Once
	auxiliary           auxBinding
	adaptiveAccounts    atomic.Bool  // encrypted controller capability for this generation
	carrierMode         atomic.Uint32 // server-decided CarrierMode for this client; 0 = CarrierHybrid
	accountCeiling      atomic.Int32 // authenticated committed grant ceiling for the current generation
	lastBulk            atomic.Int64
	lastInboundBulk     atomic.Int64 // authenticated receive-side bulk; feedback needs service in either direction
	lastInteractive     atomic.Int64
	reclaimer           *ReclamationCoordinator
	ctx                 context.Context
	cancel              context.CancelFunc
	identity            string
	folderSessions      map[string]SessionID
	client              bool
	mu                  sync.Mutex
	accounts            []*mailAccountState
	attached            SessionID
	grantSession        SessionID
	grant               map[string]bool
	stableGrant         map[string]bool
	healthTarget        map[string]bool
	grantChanging       bool
	peakGrantUnion      int // under mu, reset on each initial grant
	remoteActive        map[string]bool
	remoteActiveVersion uint64
	remoteUnavailable   map[string]bool
	remoteHealthVersion uint64
	roundRobin          uint64
	interactiveTurn     uint64
	burst               controlTurn
	bulkAccount         uint64
	bulkBytes           int
	bulkPackets         int
	bulkExpanded        bool
	bulkStartupBytes    int
	feedbackAccount     uint64
	feedbackPackets     int
	feedbackAt          time.Time
	feedbackUntil       time.Time
	changed             chan struct{}
	incoming            chan []byte
	wg                  sync.WaitGroup
	closeOnce           sync.Once
	login               chan struct{}
	bootstrapLogin      chan struct{}
	retirements         chan Retirement
	events              []MailEvent
	eventNext           int
	helloSession        SessionID
	helloAccount        string
	receivedRoutes      map[receivedRoute]string
	routeKeys           [replaySlots]receivedRoute
	routeNext           int
	peerSession         SessionID
	peers               map[string]bool
	routeAcks           map[string]bool
	routeChallenges     map[string]uint64
	store               *retentionStore
	closeErr            error
	handshakes          map[SessionID]time.Time
	handshakeGeneration uint64
}

func validIdentity(s string) bool {
	if len(s) == 0 || len(s) > 40 {
		return false
	}
	for _, c := range []byte(s) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func NewIMAPLink(ctx context.Context, identity string, accounts []MailAccount, client bool) (*IMAPLink, error) {
	return newIMAPLink(ctx, identity, accounts, client, nil)
}

func newIMAPLink(ctx context.Context, identity string, accounts []MailAccount, client bool, store *retentionStore, staged ...bool) (*IMAPLink, error) {
	if !validIdentity(identity) || len(accounts) == 0 || len(accounts) > 20 {
		return nil, ErrProtocol
	}
	seen := map[string]bool{}
	physical := map[string]bool{}
	for _, a := range accounts {
		if !validIdentity(a.ID) || seen[a.ID] || a.Host == "" || a.Port < 1 || a.Port > 65535 || a.Username == "" || a.Password == "" {
			return nil, ErrProtocol
		}
		seen[a.ID] = true
		key := string(retentionKey(a))
		if physical[key] {
			return nil, ErrProtocol
		}
		physical[key] = true
	}
	lifetime, cancel := context.WithCancel(ctx)
	l := &IMAPLink{ctx: lifetime, cancel: cancel, identity: identity, client: client, changed: make(chan struct{}), incoming: make(chan []byte, 512), login: make(chan struct{}, 4), bootstrapLogin: make(chan struct{}, 2)}
	l.store = store
	if client && len(staged) > 0 && staged[0] {
		l.bootstrapRelease = make(chan struct{})
	}
	l.reclaimer = accounts[0].Reclamation
	if l.reclaimer == nil {
		l.reclaimer = NewReclamationCoordinator()
	}
	l.receivedRoutes = map[receivedRoute]string{}
	l.peers = map[string]bool{}
	l.retirements = make(chan Retirement, 64)
	for _, config := range accounts {
		life, stop := context.WithCancel(lifetime)
		a := &mailAccountState{link: l, config: config, ctx: life, cancel: stop, stopped: make(chan struct{}), startupWake: make(chan struct{}, 1), interactive: make(chan mailWork, 16), feedbackQueue: make(chan mailWork, 16), fast: make(chan mailWork, 32), bulk: make(chan mailWork, maxBulkMailPackets)}
		a.segments = map[segmentKey]*segmentRecord{}
		a.remoteSegments = map[segmentKey]*segmentRecord{}
		a.routes = map[uint32]uint32{}
		a.routesChanged = make(chan struct{})
		a.streams = map[uint32]bool{}
		a.writerOps = make(chan writerOperation, 1)
		a.storageKey = retentionKey(config)
		if store != nil {
			value, err := store.load(a.storageKey)
			if err != nil {
				cancel()
				return nil, err
			}
			a.spent, a.reserved, a.recovered = value, value, value
		}
		l.accounts = append(l.accounts, a)
	}
	for n, a := range l.accounts {
		l.wg.Add(1)
		go func() {
			defer l.wg.Done()
			defer close(a.stopped)
			if n > 0 && l.bootstrapRelease != nil {
				select {
				case <-l.ctx.Done():
					return
				case <-l.bootstrapRelease:
				}
			}
			a.run()
		}()
		l.wg.Add(1)
		go func() { defer l.wg.Done(); a.publishInteractive() }()
	}
	if l.bootstrapRelease != nil {
		l.wg.Go(func() {
			timer := time.NewTimer(3 * time.Second)
			defer timer.Stop()
			select {
			case <-l.ctx.Done():
			case <-l.bootstrapRelease:
			case <-timer.C:
				l.releaseBootstrap()
			}
		})
	}
	l.wg.Add(1)
	go func() { defer l.wg.Done(); l.collectSegments() }()
	l.wg.Add(1)
	go func() { defer l.wg.Done(); l.maintainRetention() }()
	return l, nil
}

func (l *IMAPLink) Receive() <-chan []byte { return l.incoming }
func (l *IMAPLink) notify() {
	l.mu.Lock()
	close(l.changed)
	l.changed = make(chan struct{})
	l.mu.Unlock()
}
func (l *IMAPLink) Close() error {
	l.closeOnce.Do(func() {
		l.cancel()
		l.closeAuxiliary()
		l.wg.Wait()
		for _, a := range l.accounts {
			a.attachMu.Lock()
			a.closeData()
			a.attachMu.Unlock()
		}
		if l.store != nil {
			for _, a := range l.accounts {
				a.mu.Lock()
				l.closeErr = errors.Join(l.closeErr, l.store.put(a.storageKey, a.spent))
				a.mu.Unlock()
			}
			l.closeErr = errors.Join(l.closeErr, l.store.close())
		}
		if !l.client && l.reclaimer != nil {
			l.reclaimer.linkClosed(l)
		}
		close(l.incoming)
	})
	return l.closeErr
}

func (l *IMAPLink) Send(ctx context.Context, body []byte, priority bool) error {
	_, err := l.send(ctx, body, priority, nil)
	return err
}

// SendInteractive hedges an isolated small packet over two distinct ready
// accounts. Both copies have identical authenticated ciphertext and nonce;
// receiver replay handling applies it once. Bulk and credit/receipt traffic
// never use this path. An unavailable second account never delays the first.
func (l *IMAPLink) SendInteractive(ctx context.Context, body []byte) error {
	if len(body) > 4096+13+headerSize+16 {
		return l.Send(ctx, body, true)
	}
	first, err := l.send(ctx, body, true, nil)
	if err != nil {
		return err
	}
	now := time.Now()
	last := l.lastInteractive.Swap(now.UnixNano())
	// Preserve hedging for an isolated request. A simultaneous TLS/OPEN
	// burst already uses the whole pool; duplicating every tiny packet
	// doubles provider command pressure during MULTI startup.
	if len(l.accounts) > 1 && (last == 0 || now.UnixNano()-last >= int64(first.hedgeAfter(now))) {
		_, _ = l.send(ctx, body, true, first)
	}
	return nil
}

// Rare authenticated negotiation packets use two distinct control writers.
// Prefer the proposed active set so obsolete paths cannot stall repair.
func (l *IMAPLink) SendNegotiation(ctx context.Context, body []byte) error {
	first, err := l.sendClassMode(ctx, body, true, nil, false, false, true)
	if err != nil {
		return err
	}
	_, _ = l.sendClassMode(ctx, body, true, first, false, false, true)
	return nil
}

func (l *IMAPLink) send(ctx context.Context, body []byte, priority bool, exclude *mailAccountState) (*mailAccountState, error) {
	kind, _, seq, err := parseHeader(body)
	// The authenticated initial grant may contain up to 100 resolver IPs.
	// Keep the larger bounded exception restricted to handshake sequence zero.
	recovery := err == nil && (len(body) <= 1024 && (kind == hello || kind == accept) || kind == sealed && seq == 0 && len(body) <= 10<<10)
	return l.sendClass(ctx, body, priority, exclude, recovery)
}
func (l *IMAPLink) SendHousekeeping(ctx context.Context, body []byte) error {
	_, err := l.sendClass(ctx, body, true, nil, true)
	return err
}

// Feedback remains on the priority/control carrier. Route a short burst to the
// same writer so receipt and WINDOW packets share bounded MIME publications.
// Interactive application/control requests retain their immediate path.
func (l *IMAPLink) SendFeedback(ctx context.Context, body []byte) error {
	_, err := l.sendClassMode(ctx, body, true, nil, false, true, false)
	return err
}

// Adapt the bounded bulk-feedback coalescing interval to directly measured
// empty UID FETCH service time. A fast provider can flush WINDOW/receipts
// sooner; a slow provider needs more coalescing to avoid spending its limited
// command budget on tiny APPENDs. The 16-packet cap, the 2ms idle window,
// and immediate interactive DATA are unchanged.
func (l *IMAPLink) recentFeedbackBulk() int64 {
	return max(l.lastBulk.Load(), l.lastInboundBulk.Load())
}

func (l *IMAPLink) feedbackCoalesceDelay() time.Duration {
	last := l.recentFeedbackBulk()
	if last == 0 || time.Since(time.Unix(0, last)) >= 300*time.Millisecond {
		return 2 * time.Millisecond
	}
	// May run with link.mu held. Never block on an account mutex here:
	// the receiver and APPEND actor have independent lock order.
	return l.feedbackServiceDelay(time.Now().UnixNano())
}

func (l *IMAPLink) sendClass(ctx context.Context, body []byte, priority bool, exclude *mailAccountState, recovery bool) (*mailAccountState, error) {
	return l.sendClassMode(ctx, body, priority, exclude, recovery, false, false)
}
func (l *IMAPLink) sendClassMode(ctx context.Context, body []byte, priority bool, exclude *mailAccountState, recovery, feedback, negotiation bool) (*mailAccountState, error) {
	return l.enqueueMail(ctx, body, exclude, negotiation, mailWork{control: priority, recovery: recovery, feedback: feedback})
}

func (l *IMAPLink) enqueueMail(ctx context.Context, body []byte, exclude *mailAccountState, negotiation bool, work mailWork) (*mailAccountState, error) {
	priority, recovery, feedback := work.control, work.recovery, work.feedback
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if l.ctx.Err() != nil {
		return nil, ErrClosed
	}
	kind, packetID, sequence, parseErr := parseHeader(body)
	if parseErr != nil {
		return nil, parseErr
	}
	l.mu.Lock()
	matched := kind == sealed && l.attached != (SessionID{}) && l.attached == packetID
	var peerAllowed, preferred [20]bool
	preferTarget := negotiation && matched && l.client && l.healthTarget != nil
	for i, a := range l.accounts {
		preferred[i] = preferTarget && l.healthTarget[a.config.ID]
		peerAllowed[i] = ((!l.client && priority) || !matched || l.peerSession != packetID || len(l.peers) == 0 || l.peers[a.config.ID]) && (!matched || l.grantSession != packetID || l.grant[a.config.ID]) && (!matched || l.remoteActive == nil || l.remoteActive[a.config.ID]) && (!matched || !l.remoteUnavailable[a.config.ID])
	}
	if matched && sequence != 0 && l.adaptiveAccounts.Load() {
		for i, a := range l.accounts {
			peerAllowed[i] = peerAllowed[i] && l.peerSession == packetID && l.peers[a.config.ID]
		}
	}
	start := int(l.roundRobin % uint64(len(l.accounts)))
	ordinary := matched && priority && !feedback && !recovery && !negotiation
	var turn uint64
	// A committed adaptive session already owns the bounded feedback
	// queue. Keep using its reserved-slot discipline when bulk goes quiet
	// instead of competing with storage commands on the DATA actor.
	steadyFeedback := feedback && matched && l.adaptiveAccounts.Load() && !l.grantChanging &&
		l.grantSession == packetID && l.peerSession == packetID
	freshFeedback := false
	var feedbackUntil time.Time
	join := -1
	var burst controlTurn
	var freshBulk bool
	var bulkNow time.Time
	if ordinary {
		if exclude == nil && !l.grantChanging && l.grantSession == packetID &&
			l.peerSession == packetID && len(body) <= 4096+13+headerSize+16 {
			now := time.Now()
			if l.burst.session == packetID && now.Before(l.burst.until) {
				burst, join = l.burst, l.burst.index
			} else if l.feedbackPackets > 0 && now.Before(l.feedbackUntil) {
				join = int(l.feedbackAccount)
				feedbackUntil = l.feedbackUntil
			}
		}
		turn = l.interactiveTurn
		l.interactiveTurn++
	} else if feedback {
		now := time.Now()
		if !steadyFeedback {
			l.feedbackUntil = time.Time{}
		}
		if l.feedbackAt.IsZero() || l.feedbackPackets >= 16 ||
			!now.Before(l.feedbackUntil) && (!l.feedbackUntil.IsZero() || now.Sub(l.feedbackAt) >= l.feedbackCoalesceDelay()) {
			l.feedbackUntil = time.Time{}
			if steadyFeedback {
				if delay := l.slowFeedbackInterval(peerAllowed, now); delay > 0 {
					l.feedbackUntil = now.Add(delay)
				}
			}
			l.feedbackAccount = l.roundRobin % uint64(len(l.accounts))
			l.roundRobin++
			l.feedbackAt, l.feedbackPackets = now, 0
			freshFeedback = steadyFeedback || matched && time.Since(time.Unix(0, l.recentFeedbackBulk())) < 300*time.Millisecond
		}
		feedbackUntil = l.feedbackUntil
		start = int(l.feedbackAccount)
	} else if priority {
		l.roundRobin++
	} else {
		bulkNow = time.Now()
		if work.expanded && (!matched || sequence == 0 || !l.adaptiveAccounts.Load()) {
			l.mu.Unlock()
			return nil, ErrProtocol
		}
		start = l.startBulkTurn(bulkNow)
		if l.bulkPackets > 0 && l.bulkExpanded != work.expanded && l.bulkStartupBytes <= 0 {
			l.advanceBulkTurn()
			start = int(l.bulkAccount % uint64(len(l.accounts)))
		}
		// Once a turn has begun, finish the container on its writer. Never
		// move already accepted bytes or interfere with the startup spread.
		freshBulk = matched && sequence != 0 && l.bulkPackets == 0 && l.bulkStartupBytes <= 0 &&
			l.adaptiveAccounts.Load() && !l.grantChanging
	}
	// Only the first reader is open on a cold client. Before Attach, return
	// ACCEPT and the first READY_ACK to the requesting mailbox if possible.
	// Keep rotation and all eligibility checks for unavailable writers.
	if !l.client && priority && !matched && sequence == 0 {
		var ingress string
		switch kind {
		case accept:
			if packetID == l.helloSession {
				ingress = l.helloAccount
			}
		case sealed:
			ingress = l.receivedRoutes[receivedRoute{packetID, sequence}]
		}
		if ingress != "" {
			for i, a := range l.accounts {
				if peerAllowed[i] && a.config.ID == ingress {
					start = i
					break
				}
			}
		}
	}
	var delayed [20]bool
	if ordinary || freshFeedback {
		delayed = l.recentReaderAdviceLocked(packetID, time.Now())
	}
	l.mu.Unlock()
	if ordinary {
		start = l.interactiveStart(turn, peerAllowed, exclude)
	}
	// Only rank fresh reservations. The remaining records in a receipt
	// batch keep their original writer, slot budget and deadline.
	var order []int
	if preferTarget {
		order = make([]int, 0, len(l.accounts))
		for _, target := range []bool{true, false} {
			for n := range l.accounts {
				i := (start + n) % len(l.accounts)
				if preferred[i] == target {
					order = append(order, i)
				}
			}
		}
	} else if ordinary && len(body) <= 4096+13+headerSize+16 {
		var ranked [20]int
		order = l.rc35InteractiveOrder(start, turn, peerAllowed, exclude, &ranked)
	} else if rc35FeedbackOrderEnabled && matched && feedback {
		order = l.rc35FeedbackOrder(start, peerAllowed, time.Now())
	} else if steadyFeedback && freshFeedback {
		var ranked [20]int
		order = l.publicationOrder(receiptBurst, start, 0, peerAllowed, nil, &ranked, time.Now())
	}
	work.body, work.charge = bytes.Clone(body), len(body)*3/2+512
	failed := 0
	// Preserve round-robin ties. Give fresh control traffic one bounded
	// scan for an idle independent publisher before falling back to ordinary
	// admission. Command RTT alone cannot predict a writer's queued delay.
	preferIdle := matched && priority && !feedback && !recovery
	count := len(l.accounts)
	scans := count
	// An unused tag does not imply immediate publication: some providers
	// serialize APPEND commands on the same connection. For small urgent
	// work, first look for a completely empty independent writer.
	// A fresh feedback burst also gets one empty-writer pass. Once it
	// starts, keep coalescing on that account. The final pass keeps the
	// original bounded admission when every independent writer is busy.
	emptyFirst := freshFeedback || (rc35EmptyFirstEnabled || l.adaptiveAccounts.Load()) && ordinary && len(body) <= 4096+13+headerSize+16
	nextFeedback := freshFeedback && !feedbackUntil.IsZero()
	if preferIdle || nextFeedback {
		scans += count
	}
	if emptyFirst {
		scans += count
	}
	// Only bias fresh reservations, including exploration and optional
	// joins. Retain the unrestricted final pass for availability. Existing
	// feedback batches, DATA, pinned probes and recovery keep their routes.
	if l.client && l.adaptiveAccounts.Load() && (ordinary || freshFeedback) {
		rounds := l.delayedControlPaths(packetID, peerAllowed, time.Now())
		delayed = combineReaderDelays(delayed, rounds, peerAllowed)
	}
	firstScan, joinScan := 0, -1
	if join >= 0 && join < count {
		firstScan = -1
		// Swap only the first two attempts. Joining an urgent burst always
		// goes first and every attempt retains the full admission checks.
		if burst.until.IsZero() && emptyFirst && l.preferBeforeFeedback(join, order, time.Now()) {
			joinScan = 0
		}
	}
	for n := firstScan; n < scans; n++ {
		joining := n == joinScan
		index := (start + n) % count
		if joining {
			index = join
		} else if order != nil {
			index = order[max(n, 0)%count]
		}
		idlePass := priority && n < scans-count
		if idlePass && delayed[index] {
			l.accounts[index].delayedControlSkips.Add(1)
			continue
		}
		emptyPass := emptyFirst && n<count
		// The first copy has already been accepted. An optional hedge
		// on a busy writer cannot preempt an in-flight APPEND. Preserve
		// the full fallback for first sends, repairs and negotiation.
		if ordinary && exclude != nil && emptyFirst && !emptyPass && l.adaptiveAccounts.Load() {
			break
		}
		a := l.accounts[index]
		if !peerAllowed[index] {
			continue
		}
		if a == exclude || !a.mu.TryLock() {
			continue
		}
		if a.scaleBlocked.Load() && !negotiation {
			a.mu.Unlock()
			continue
		}
		if a.failed && !idlePass && (priority || n < count) {
			failed++
		}
		budget := prototypePhysicalBudget
		if recovery {
			budget = maximumRetentionBudget
		}
		if !priority {
			budget -= reservationQuantum
		} // preserve control and retirement capacity
		// Preserve the existing recent-bulk rule for bootstrap, changing
		// grants and non-adaptive peers. Never borrow the urgent queue.
		separateFeedback := feedback && a.feedbackQueue != nil && (steadyFeedback ||
			time.Since(time.Unix(0, l.recentFeedbackBulk())) < 300*time.Millisecond)
		// A storage proof uses the same authenticated CONTROL folder and
		// reservation accounting. Do not make it wait for DATA APPEND tags
		// when its independent publisher is already available.
		independent := matched && priority && (!feedback || separateFeedback) && (!recovery || rc35RecoveryPublisherEnabled) && a.controlWriter != nil && !a.parking.Load() && a.interactive != nil
		available := a.ready && !a.failed && !a.writerRecovering && (!a.reclaiming.Load() || independent && !recovery) && (priority || a.id != (SessionID{}) && a.writer != nil && !a.parking.Load() && !a.bulkBlocked) && a.spent+a.queuedBytes+work.charge <= budget
		messageBudget := uint64(controlMessageLimit)
		if recovery {
			messageBudget += controlRecoveryMessages
		}
		available = available && a.controlMessageReservationsLocked() < messageBudget
		if matched {
			available = available && a.id == packetID
		}
		if negotiation {
			available = available && independent
		}
		sharing := joining && !burst.until.IsZero()
		if !available || joining && (!independent || !a.canJoinControlLocked(burst, sharing)) ||
			!joining && idlePass && (!independent || !a.preferredControlWriterLocked(emptyPass)) ||
			nextFeedback && idlePass && !emptyPass && !a.feedbackNextLocked() {
			a.mu.Unlock()
			continue
		}
		// Only a fresh DATA turn can move. Prefer an available healthy
		// pipeline, then one delayed tag, then ordinary admission. Never
		// queue behind two tags while another writer still has a spare.
		dataFallback := false
		if freshBulk {
			used := a.writer.dataPublishing.Load()
			if used >= dataPipelineDepth && n < 2*count {
				scans = 3 * count
				a.mu.Unlock()
				continue
			}
			if used == 1 && a.writer.delayedData(bulkNow) {
				if n < count {
					a.delayedDataSkips.Add(1)
					scans = max(scans, 2*count)
					a.mu.Unlock()
					continue
				}
				dataFallback = true
			}
		}
		q := a.bulk
		if !priority && l.field.Load() != nil {
			work.queuedAt = time.Now()
		}
		if priority {
			work.target = nil
			work.joinFeedback = joining && !sharing
			work.burstUntil = time.Time{}
			q = a.fast
			if independent {
				work.target = a.controlWriter
				work.queuedAt = time.Now()
				// An urgent record can preempt an open feedback batch.
				// Let simultaneous siblings share that same literal. Never
				// move the original receipt deadline later.
				if ordinary && exclude == nil && (!joining && emptyPass || work.joinFeedback) {
					work.burstUntil = a.burstCutoff(work.queuedAt)
					if work.joinFeedback && feedbackUntil.Before(work.burstUntil) {
						work.burstUntil = feedbackUntil
					}
				}
				q = a.interactive
				if separateFeedback {
					work.feedbackUntil = feedbackUntil
					q = a.feedbackQueue
				}
			}
		}
		select {
		case q <- work:
			if dataFallback {
				a.delayedDataFallbacks.Add(1)
			}
			if delayed[index] {
				a.delayedControlFallbacks.Add(1)
			}
			a.queuedBytes += work.charge
			if priority {
				a.controlQueued++
			}
			a.mu.Unlock()
			a.sentPacket(body)
			if !work.burstUntil.IsZero() {
				l.mu.Lock()
				if work.burstUntil.After(l.burst.until) {
					l.burst = controlTurn{index: index, until: work.burstUntil, session: packetID}
				}
				l.mu.Unlock()
			}
			if work.joinFeedback {
				l.mu.Lock()
				if l.feedbackAccount == uint64(index) && l.feedbackUntil == feedbackUntil {
					l.feedbackAt, l.feedbackUntil = time.Time{}, time.Time{}
				}
				l.mu.Unlock()
			}
			if feedback {
				l.mu.Lock()
				l.feedbackAccount = uint64(index)
				l.feedbackPackets++
				// Advance from the physical account that accepted this burst.
				// Failed candidates must not donate their turns to the first
				// healthy account and concentrate its control-message backlog.
				if n > 0 || index != start {
					l.roundRobin = l.feedbackAccount + 1
				}
				l.mu.Unlock()
			}
			if !priority {
				// Fill one bounded publication quantum before striping to
				// the next account. Per-packet striping left every writer
				// with tiny APPENDs even during a sustained bulk transfer.
				// No timer or minimum batch delays an isolated write; a
				// full queue immediately spills to another ready account.
				l.mu.Lock()
				index := uint64(index)
				if l.bulkAccount != index {
					l.bulkAccount, l.bulkBytes, l.bulkPackets = index, 0, 0
				}
				l.bulkBytes += len(body) + 4
				l.bulkPackets++
				// Fill by actual packet size, including bundle framing. TLS
				// records are often much smaller than maxPayload; a fixed
				// worst-case quantum left most client containers half empty.
				l.bulkExpanded = work.expanded
				quantum, packetLimit := work.batchLimits()
				if l.bulkStartupBytes > 0 {
					// Spread the unchanged first flight across ready accounts.
					// Two large publication quanta left most writers idle
					// throughout the first provider round trip.
					quantum = 64 << 10
					l.bulkStartupBytes -= len(body)
				}
				if l.bulkPackets >= packetLimit || l.bulkBytes+len(body)+4+6 > quantum {
					l.advanceBulkTurn()
				}
				l.mu.Unlock()
			}
			return a, nil
		default:
			a.mu.Unlock()
		}
	}
	if failed == len(l.accounts) {
		return nil, ErrClosed
	}
	return nil, ErrCapacity
}

func (l *IMAPLink) Attach(ctx context.Context, id SessionID) error {
	if id == (SessionID{}) {
		return ErrProtocol
	}
	if err := l.reserveFolderSession(id); err != nil {
		return err
	}
	if !l.client {
		l.reclaimer.sessionStarted(l)
	}
	l.mu.Lock()
	if l.ctx.Err() != nil {
		l.mu.Unlock()
		return ErrClosed
	}
	if l.attached != id && (l.adaptiveAccounts.Load() || l.peerSession != id) {
		l.peerSession = id
		clear(l.peers)
		clear(l.routeAcks)
		clear(l.routeChallenges)
	}
	l.attached = id
	if l.adaptiveAccounts.Load() {
		// One generation-owned worker per granted account. A slow lane is
		// retried off the critical path and cannot hold a login slot forever.
		for _, a := range l.accounts {
			if l.grantSession != id || !l.grant[a.config.ID] {
				continue
			}
			l.wg.Add(1)
			go func() { defer l.wg.Done(); a.prepareInitial(id) }()
		}
		l.mu.Unlock()
		return l.waitLocalReady(ctx, id, 2)
	}
	l.mu.Unlock()
	minimum := 1
	if l.adaptiveAccounts.Load() {
		minimum = 2
	}
	started := make(map[*mailAccountState]bool)
	results := make(chan *mailAccountState, len(l.accounts))
	for {
		attached := 0
		for _, a := range l.accounts {
			if !l.peerAllows(a.config.ID, id) {
				continue
			}
			a.mu.Lock()
			ready := a.ready && !a.failed
			done := ready && a.id == id && a.data != nil && a.writer != nil && a.controlWriter != nil
			a.mu.Unlock()
			if done {
				attached++
				continue
			}
			if ready && !started[a] {
				started[a] = true
				go func() { _ = a.attach(id); results <- a }()
			}
		}
		if attached >= minimum {
			return nil
		}
		l.mu.Lock()
		change := l.changed
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.ctx.Done():
			return ErrClosed
		case a := <-results:
			delete(started, a)
		case <-change:
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// Detach joins every old DATA reader before releasing physical admission.
// Control discovery stays up; the server parks its extra APPEND connection.
func (l *IMAPLink) Detach(id SessionID) {
	l.mu.Lock()
	if l.attached != id {
		// An early grant could fail publication before attachment began.
		if l.attached == (SessionID{}) && l.grantSession == id {
			l.grantSession = SessionID{}
			l.grant, l.stableGrant, l.remoteActive = nil, nil, nil
		}
		l.mu.Unlock()
		return
	}
	l.attached = SessionID{}
	l.peerSession = SessionID{}
	clear(l.peers)
	clear(l.routeAcks)
	clear(l.routeChallenges)
	l.grantSession = SessionID{}
	l.stableGrant = nil
	l.healthTarget = nil
	l.grantChanging = false
	l.grant = nil
	l.remoteActive, l.remoteActiveVersion = nil, 0
	l.remoteUnavailable, l.remoteHealthVersion = nil, 0
	l.readerAdvice = readerAdvice{}
	l.mu.Unlock()
	for _, a := range l.accounts {
		a.mu.Lock()
		stop := a.attachStop
		a.mu.Unlock()
		if stop != nil {
			stop()
		}
	}
	for _, a := range l.accounts {
		a.scaleBlocked.Store(false)
		a.attachMu.Lock()
		a.mu.Lock()
		current := a.id == id
		// A standing control reader may still be retrying LOGIN or mailbox
		// creation. Its APPEND actor has not started, so sending a writer
		// operation to it would block teardown and every future handshake.
		// Only accounts that owned DATA or APPEND sockets need detaching.
		hasWriters := a.writer != nil || a.controlWriter != nil
		a.mu.Unlock()
		if current {
			a.closeData()
		}
		if current || hasWriters {
			_ = a.changeWriter(false)
		}
		a.attachMu.Unlock()
	}
	l.notify()
	if !l.client {
		l.reclaimer.sessionEnded(l)
	}
}

func (a *mailAccountState) fail() {
	a.mu.Lock()
	a.failed = true
	if a.unallocated.Load() {
		a.stage, a.failure = "unallocated", ""
	} else if a.failure == "" {
		a.failure = "MAIL_ACCOUNT_UNAVAILABLE"
	}
	a.ready = false
	a.mu.Unlock()
	a.cancel()
	a.link.notify()
}
func (a *mailAccountState) phase(stage string) {
	a.mu.Lock()
	a.stage = stage
	a.mu.Unlock()
	a.link.notify()
}
func (a *mailAccountState) failedStage(stage string, err error) {
	a.mu.Lock()
	if a.failure == "" {
		a.stage = stage
		if err != nil {
			switch {
			case errors.Is(err, ErrClosed):
				a.failure = "MAIL_CARRIER_CLOSED"
			case errors.Is(err, ErrProtocol):
				a.failure = "MAIL_PROTOCOL"
			case errors.Is(err, ErrAuth):
				a.failure = "MAIL_AUTH"
			case errors.Is(err, ErrCapacity):
				a.failure = "MAIL_CAPACITY"
			case errors.Is(err, ErrStorage):
				a.failure = "MAIL_STORAGE_IO"
			case errors.Is(err, context.DeadlineExceeded):
				a.failure = "TIMEOUT"
			case errors.Is(err, context.Canceled):
				a.failure = "CANCELED"
				// A reader canceled by its already-stopped owner is normal
				// carrier closure, not a live transport cancellation failure.
				if stage == "control_receive" && a.ctx != nil && a.ctx.Err() != nil {
					a.failure = "MAIL_CARRIER_CLOSED"
				}
			default:
				a.failure = "MAIL_ACCOUNT_UNAVAILABLE"
			}
		}
	}
	a.mu.Unlock()
}
func (a *mailAccountState) closeData() {
	a.mu.Lock()
	old, done := a.data, a.dataDone
	stop := a.dataStop
	a.dataStop = nil
	a.data = nil
	a.dataDone = nil
	a.id = SessionID{}
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
	if old != nil {
		old.close()
	}
	if done != nil {
		<-done
	}
}
func (a *mailAccountState) attach(id SessionID) error {
	if !a.link.peerAllows(a.config.ID, id) {
		return ErrCapacity
	}
	a.attachMu.Lock()
	defer a.attachMu.Unlock()
	a.link.mu.Lock()
	current := a.link.attached
	a.link.mu.Unlock()
	if current != id {
		return ErrClosed
	}
	a.mu.Lock()
	if a.failed || !a.ready {
		a.mu.Unlock()
		return ErrClosed
	}
	if a.id == id {
		a.mu.Unlock()
		return nil
	}
	a.mu.Unlock()
	a.closeData()
	life, stop := context.WithCancel(a.ctx)
	attached := false
	a.mu.Lock()
	a.attachStop = stop
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.attachStop = nil
		a.mu.Unlock()
		if !attached {
			stop()
		}
	}()
	adaptive := a.link.adaptiveAccounts.Load()
	attempt := life
	if adaptive {
		// Reserve one of the existing four permits for the complete three-role
		// setup. A first attempt has a short budget *after* admission, not
		// while waiting in the queue. Later attempts back off and extend it.
		select {
		case a.link.login <- struct{}{}:
		case <-life.Done():
			return ErrClosed
		}
		defer func() { <-a.link.login }()
		if !a.link.peerAllows(a.config.ID, id) {
			return ErrCapacity
		}
		if a.roleAttemptID != id {
			a.roleAttemptID = id
			a.roleAttemptCount = 0
		}
		a.roleAttemptCount++
		budget := min(15*time.Second, 2500*time.Millisecond*time.Duration(1<<min(a.roleAttemptCount-1, 3)))
		var cancel context.CancelFunc
		attempt, cancel = context.WithTimeout(life, budget)
		defer cancel()
		started := time.Now()
		a.mu.Lock()
		a.roleAttempts++
		a.roleAttemptStarted = started
		a.roleRetryAt = time.Time{}
		a.failure = ""
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			a.roleAttemptElapsed = time.Since(started)
			hasWriters := a.writer != nil || a.controlWriter != nil
			a.mu.Unlock()
			if !attached && hasWriters {
				_ = a.changeWriter(false)
			}
		}()
	}
	if err := a.changeWriterContext(true, attempt, adaptive); err != nil {
		return err
	}
	a.beginEpoch(id)
	var p *mailPipe
	var err error
	a.phase("data_login")
	if adaptive {
		p, err = openMailPipeAttempt(attempt, life, a.config)
	} else {
		p, err = openMailPipe(life, a.config)
	}
	if adaptive && attempt.Err() != nil {
		if p != nil {
			p.close()
			p = nil
		}
		err = attempt.Err()
	}
	if err != nil {
		if life.Err() != nil {
			return ErrClosed
		}
		a.failedStage("data_login", err)
		if !adaptive || errors.Is(err, ErrAuth) {
			a.fail()
		}
		return err
	}
	stopSelect := p.limit(15 * time.Second)
	defer stopSelect()
	stopAttemptIO := func() bool { return true }
	if adaptive {
		stopAttemptIO = context.AfterFunc(attempt, p.close)
	}
	defer stopAttemptIO()
	a.phase("session_namespace")
	err = a.link.bindSessionNamespace(attempt, p, id)
	if err != nil {
		a.failedStage("session_namespace", err)
		p.close()
		return err
	}
	if _, err = p.selectLog(a.link.segmentFolder(id, false, 0), false); err != nil {
		if life.Err() != nil {
			p.close()
			return ErrClosed
		}
		if adaptive && attempt.Err() != nil {
			err = attempt.Err()
		}
		a.failedStage("data_select", err)
		p.close()
		if !adaptive || errors.Is(err, ErrAuth) {
			a.fail()
		}
		return err
	}
	stopSelect()
	if !stopAttemptIO() {
		p.close()
		err = attempt.Err()
		if err == nil {
			err = ErrClosed
		}
		a.failedStage("data_select", err)
		return err
	}
	// Both DATA readers amortize provider FETCH service cost over available
	// backlog. The client previously retained the eight-container fallback,
	// imposing a download ceiling when mobile body callbacks were slow.
	// A short read still fetches immediately; this never waits to fill a batch.
	p.fetchBatch = 32
	a.configureSegments(p, id)
	a.dataCallback(p)
	a.link.mu.Lock()
	current = a.link.attached
	a.link.mu.Unlock()
	if current != id || (adaptive && !a.link.peerAllows(a.config.ID, id)) {
		p.close()
		return ErrClosed
	}
	done := make(chan struct{})
	a.mu.Lock()
	a.data, a.dataDone, a.id = p, done, id
	a.dataStop = stop
	a.stage, a.failure = "serving", ""
	attached = true
	clear(a.streams)
	a.mu.Unlock()
	go func() {
		defer close(done)
		if err := p.receive(a.ctx, a.link.incoming); err != nil && a.ctx.Err() == nil {
			a.mu.Lock()
			current := a.data == p
			a.mu.Unlock()
			if current {
				a.failedStage("data_receive", err)
				a.fail()
			}
		}
	}()
	a.link.notify()
	return nil
}

func (a *mailAccountState) changeWriter(enable bool) error {
	return a.changeWriterContext(enable, a.ctx, false)
}
func (a *mailAccountState) changeWriterContext(enable bool, attempt context.Context, loginHeld bool) error {
	a.mu.Lock()
	interrupt := a.maintenance.cancel
	a.mu.Unlock()
	if interrupt != nil {
		interrupt()
	}
	a.parking.Store(!enable)
	if !enable {
		a.mu.Lock()
		writer, controlWriter := a.writer, a.controlWriter
		stopRecovery := a.writerRecoveryStop
		a.mu.Unlock()
		if stopRecovery != nil {
			stopRecovery()
		}
		for _, p := range []*mailPipe{writer, controlWriter} {
			if p != nil {
				p.conn.NetConn().Close()
			}
		}
	}
	op := writerOperation{enable: enable, roleCtx: attempt, loginHeld: loginHeld, done: make(chan error, 1)}
	select {
	case a.writerOps <- op:
	case <-attempt.Done():
		return attempt.Err()
	case <-a.ctx.Done():
		return ErrClosed
	}
	select {
	case err := <-op.done:
		return err
	case <-a.ctx.Done():
		return ErrClosed
	}
}

func (a *mailAccountState) run() {
	defer a.fail()
	control, writer, err := a.startControls()
	if err != nil && !errors.Is(err, errAccountDormant) {
		return
	}
	defer func() {
		if control != nil {
			control.close()
		}
	}()
	var appendWait sync.WaitGroup
	defer func() {
		if writer != nil {
			writer.close()
		}
		a.mu.Lock()
		controlWriter := a.controlWriter
		a.controlWriter = nil
		a.mu.Unlock()
		if controlWriter != nil {
			controlWriter.closeInteractiveWriter()
		}
		appendWait.Wait()
	}()
	a.mu.Lock()
	a.control, a.writer, a.ready = control, writer, control != nil
	a.stage, a.failure = "serving", ""
	if control == nil {
		a.stage = "unallocated"
		a.parking.Store(true)
	}
	a.mu.Unlock()
	a.link.notify()
	a.link.mu.Lock()
	id := a.link.attached
	a.link.mu.Unlock()
	if control != nil && id != (SessionID{}) {
		if !a.link.adaptiveAccounts.Load() && a.link.peerAllows(a.config.ID, id) {
			go func() { _ = a.attach(id) }()
		}
	}
	var readDone chan struct{}
	if control != nil {
		readDone = a.startReader(control, false)
	}
	defer func() {
		a.cancel()
		if control != nil {
			control.close()
		}
		if readDone != nil {
			<-readDone
		}
	}()
	var parkedControl, parkedData *readerCheckpoint
	created := map[string]bool{a.link.controlFolder(true): true}
	dataAppends := map[SessionID]uint32{}
	completed := make(chan error, 4)
	inFlight := 0
	keepalive := time.NewTicker(30 * time.Second)
	defer keepalive.Stop()
	lastWrite := time.Now()
	lastControlWrite := lastWrite
	var lastBulkWrite time.Time
	var carry *mailWork
	var operation *writerOperation
	keepalives := false
	keepaliveDue := false
	for {
		// The reader owns its cursor until readDone closes. Recover a transient
		// control EOF at that exact cursor, never tail-select a live session.
		select {
		case <-readDone:
			if control == nil || !control.controlEOF.Load() || a.ctx.Err() != nil {
				return
			}
			fresh, recoverErr := a.recoverControlReader(control)
			if recoverErr != nil {
				return
			}
			control, readDone = fresh, a.startReader(fresh, false)
		default:
		}
		select {
		case <-keepalive.C:
			keepaliveDue = true
		default:
		}
		// NOOP is sent only at an APPEND fence. Do not put application literals
		// behind its uncertain result, or close a writer with unpublished DATA.
		if keepalives {
			var keepaliveErr error
			for inFlight > 0 {
				select {
				case e := <-completed:
					inFlight--
					if e != nil {
						keepaliveErr = e
					}
				case <-a.ctx.Done():
					return
				}
			}
			keepalives = false
			if keepaliveErr != nil && !a.parking.Load() {
				if !a.recoverIdleAppendWriters(&writer, completed, &inFlight, &appendWait, "WRITER_KEEPALIVE") {
					return
				}
				lastWrite, lastControlWrite = time.Now(), time.Now()
				continue
			}
		}
		var writerClosed, controlWriterClosed <-chan struct{}
		if inFlight == 0 && !a.parking.Load() {
			a.mu.Lock()
			companion, attached := a.controlWriter, a.id != (SessionID{})
			a.mu.Unlock()
			lost := attached && (writer == nil || companion == nil)
			if writer != nil {
				writerClosed = writer.client.Closed()
				select {
				case <-writerClosed:
					lost = true
				default:
				}
			}
			if companion != nil {
				controlWriterClosed = companion.client.Closed()
				select {
				case <-controlWriterClosed:
					lost = true
				default:
				}
			}
			if lost {
				if !a.recoverIdleAppendWriters(&writer, completed, &inFlight, &appendWait, "WRITER_EOF") {
					return
				}
				lastWrite, lastControlWrite = time.Now(), time.Now()
				continue
			}
		}
		if keepaliveDue && inFlight == 0 && !a.parking.Load() {
			keepaliveDue = false
			a.mu.Lock()
			controlWriter := a.controlWriter
			a.mu.Unlock()
			for _, target := range []struct {
				p    *mailPipe
				last *time.Time
			}{{writer, &lastWrite}, {controlWriter, &lastControlWrite}} {
				if target.p == nil || inFlight == 4 || !target.p.keepaliveNeeded(*target.last, time.Now()) {
					continue
				}
				stopNoop := target.p.limit(5 * time.Second)
				noopStarted := time.Now()
				cmd := target.p.client.Noop()
				*target.last = time.Now()
				inFlight++
				keepalives = true
				appendWait.Add(1)
				go func() {
					defer appendWait.Done()
					err := cmd.Wait()
					if !stopNoop() && err == nil {
						err = context.DeadlineExceeded
					}
					target.p.recordNoop(noopStarted, err)
					select {
					case completed <- err:
					case <-a.ctx.Done():
					}
				}()
			}
			if keepalives {
				continue
			}
		}

		if operation == nil {
			select {
			case op := <-a.writerOps:
				operation = &op
			default:
			}
		}
		// Optional collection must also yield to a control packet held
		// outside the queue at a MIME boundary, not just entries in fast.
		bootstrapPending := operation != nil && operation.enable && a.link.adaptiveAccounts.Load() && (len(a.fast) > 0 || (carry != nil && carry.control))
		if operation != nil && !bootstrapPending && !(carry != nil && carry.control && (operation.maintenance || operation.cleanup != nil)) {
			if operation.scale != 0 {
				op := operation
				operation = nil
				if op.scale < 0 {
					err = a.parkReaders(op.scaleCtx, &control, &readDone, &writer, completed, &inFlight, &parkedControl, &parkedData)
				} else {
					err = a.resumeReaders(op.scaleCtx, &control, &readDone, &writer, &parkedControl, &parkedData)
				}
				op.done <- err
				continue
			}
			if operation.maintenance {
				a.processMaintenance(&writer, completed, &inFlight, &appendWait)
				operation = nil
				continue
			}
			if operation.cleanup != nil {
				a.processCleanup(*operation.cleanup, &writer, completed, &inFlight, &appendWait)
				operation = nil
				continue
			}
			// Only the APPEND owner opens/closes its writer. Drain tagged
			// completions before returning the physical slot to admission.
			for inFlight > 0 {
				select {
				case err := <-completed:
					inFlight--
					if err != nil && !a.parking.Load() {
						operation.done <- err
						return
					}
				case <-a.ctx.Done():
					operation.done <- ErrClosed
					return
				}
			}
			a.mu.Lock()
			controlWriter := a.controlWriter
			a.mu.Unlock()
			if operation.enable {
				openRole := func(stage string) (*mailPipe, error) {
					attempt := operation.roleCtx
					if attempt == nil {
						attempt = a.ctx
					}
					if !operation.loginHeld {
						select {
						case a.link.login <- struct{}{}:
						case <-attempt.Done():
							return nil, attempt.Err()
						case <-a.ctx.Done():
							return nil, ErrClosed
						}
						defer func() { <-a.link.login }()
					}
					a.phase(stage)
					p, e := openMailPipeAttempt(attempt, a.ctx, a.config)
					if attempt.Err() != nil {
						if p != nil {
							p.close()
						}
						return nil, attempt.Err()
					}
					return p, e
				}
				stage := "writer_login"
				err = nil
				if writer == nil {
					writer, err = openRole(stage)
				}
				if err == nil && controlWriter == nil {
					stage = "control_writer_login"
					controlWriter, err = openRole(stage)
				}
				if err != nil && !a.parking.Load() {
					if writer != nil {
						writer.close()
						writer = nil
					}
					if controlWriter != nil {
						controlWriter.closeInteractiveWriter()
						controlWriter = nil
					}
					a.mu.Lock()
					a.writer, a.controlWriter = nil, nil
					a.mu.Unlock()
					a.failedStage(stage, err)
					operation.done <- err
					if !operation.loginHeld || errors.Is(err, ErrAuth) {
						return
					}
					operation = nil
					continue
				}
			} else {
				if !a.link.client {
					parkedData = nil
				}
				if writer != nil {
					writer.close()
					writer = nil
				}
				if controlWriter != nil {
					controlWriter.closeInteractiveWriter()
					controlWriter = nil
				}
			}
			a.mu.Lock()
			a.controlWriter = controlWriter
			a.writer = writer
			a.mu.Unlock()
			operation.done <- nil
			operation = nil
			continue
		}
		if inFlight >= dataPipelineDepth {
			select {
			case <-a.ctx.Done():
				return
			case err := <-completed:
				inFlight--
				if err != nil && !a.parking.Load() {
					return
				}
			}
		}
		var work mailWork
		if carry != nil && carry.control {
			// A control packet carried across a batch boundary is already
			// accepted. New feedback must not overtake it indefinitely.
			work, carry = *carry, nil
		} else {
			select {
			case err := <-completed:
				inFlight--
				if err != nil && !a.parking.Load() {
					return
				}
				continue
			case work = <-a.fast:
			default:
				if carry != nil {
					work = *carry
					carry = nil
				} else {
					select {
					case <-a.ctx.Done():
						return
					case op := <-a.writerOps:
						operation = &op
						continue
					case <-readDone:
						continue
					case <-writerClosed:
						continue
					case <-controlWriterClosed:
						continue
					case <-keepalive.C:
						keepaliveDue = true
						continue
					case err := <-completed:
						inFlight--
						if err != nil && !a.parking.Load() {
							return
						}
						continue
					case work = <-a.fast:
					case work = <-a.bulk:
					}
				}
			}
		}
		folder := a.link.controlFolder(true)
		var dataID SessionID
		var generation uint32
		if !work.control {
			_, packetID, _, err := parseHeader(work.body)
			if err != nil {
				return
			}
			dataID = packetID
			a.link.mu.Lock()
			current := a.link.attached
			a.link.mu.Unlock()
			if packetID != current {
				a.mu.Lock()
				a.queuedBytes -= work.charge
				a.mu.Unlock()
				continue
			}
			generation = dataAppends[packetID] / segmentAppends
			a.mu.Lock()
			record, prepareErr := a.prepareSegmentLocked(packetID, generation)
			if prepareErr == nil {
				folder = record.folder
			}
			a.mu.Unlock()
			if prepareErr != nil {
				carry = &work
				select {
				case <-a.ctx.Done():
					return
				case <-time.After(time.Millisecond):
				}
				continue
			}

		}
		// Interactive requests never wait. Bulk and feedback may briefly fill
		// their already-bounded MIME container to amortize provider command cost.
		packets := [][]byte{work.body}
		queuedCharge := work.charge
		batchBytes := 6 + 4 + len(work.body)
		q := a.bulk
		if work.control {
			q = a.fast
		}
		var coalesce *time.Timer
		var coalesced <-chan time.Time
		if work.feedback {
			coalesce = time.NewTimer(a.link.feedbackCoalesceDelay())
			coalesced = coalesce.C
		}
		if !work.control {
			// Spend at most eight milliseconds on an established bulk
			// container when tagged APPEND service is expensive. Small
			// interactive control bypasses this timer.
			delay := 2 * time.Millisecond
			if inFlight > 0 && time.Since(lastBulkWrite) < 250*time.Millisecond {
				delay = min(maxBulkCoalesce, max(time.Millisecond, time.Duration(a.appendLatency.Load())/16))
			}
			coalesce = time.NewTimer(delay)
			coalesced = coalesce.C
		}
		plainLimit, packetLimit := work.batchLimits()
	collect:
		for len(packets) < packetLimit && carry == nil {
			var next mailWork
			select {
			case next = <-q:
			default:
				if coalesced == nil || !work.control && (len(a.fast) > 0 || !waitForBulkFill(batchBytes, len(packets[len(packets)-1]), plainLimit)) {
					break collect
				}
				select {
				case next = <-q:
				case <-coalesced:
					break collect
				case <-a.ctx.Done():
					coalesce.Stop()
					return
				}
			}
			_, firstID, _, e1 := parseHeader(work.body)
			_, nextID, _, e2 := parseHeader(next.body)
			if e1 != nil || e2 != nil {
				if coalesce != nil {
					coalesce.Stop()
				}
				return
			}
			if next.expanded != work.expanded || next.feedback != work.feedback || next.recovery != work.recovery || batchBytes+4+len(next.body) > plainLimit || !work.control && firstID != nextID {
				carry = &next
				break collect
			}
			packets = append(packets, next.body)
			queuedCharge += next.charge
			batchBytes += 4 + len(next.body)
		}
		if coalesce != nil {
			coalesce.Stop()
		}
		// One mandatory 7-bit ASCII85 encoding for control, DATA, recovery
		// and handshake. Never allocate and encode a Base64 alternative.
		encoded := encodeMail(packMail(packets))
		a.mu.Lock()
		overBudget := a.spent+len(encoded) > maximumRetentionBudget
		a.mu.Unlock()
		if overBudget {
			a.failedStage("retention_admission_invariant", ErrStorage)
			return
		}
		target := writer
		if work.control {
			a.mu.Lock()
			target = a.controlWriter
			a.mu.Unlock()
		}
		if target == nil {
			if !work.control {
				a.mu.Lock()
				a.queuedBytes -= queuedCharge
				a.mu.Unlock()
				continue
			} // queued DATA from a replaced session
			a.mu.Lock()
			a.queuedBytes -= queuedCharge
			a.reserveControlPublicationLocked(len(packets))
			chargeErr := a.chargeLocked(len(encoded))
			a.mu.Unlock()
			if chargeErr != nil {
				a.failedStage("storage_charge", chargeErr)
				return
			}
			// Before admission the server owns one selected control socket.
			// Its receive owner serializes this small bootstrap APPEND with
			// IDLE. Active traffic always has an independent APPEND writer.
			appendStarted := time.Now()
			err := control.execute(a.ctx, func(p *mailPipe) error {
				cmd, err := p.startAppend(folder, encoded)
				if err != nil {
					return err
				}
				result, err := cmd.Wait()
				if err == nil {
					a.controlAppended(result, len(encoded))
				}
				return err
			})
			if err != nil {
				a.failedStage("bootstrap_append", err)
				return
			}
			a.appendCompleted(true, len(encoded), appendStarted)
			for _, packet := range packets {
				a.upBytes.Add(uint64(len(packet)))
			}
			continue
		}
		if !created[folder] {
			// Both authenticated endpoints may create the same new namespace.
			// Tagged CREATE refusal is tolerated; APPEND's actual completion is
			// still required and failures retire only this account.
			if err := target.client.Create(folder, nil).Wait(); err != nil {
				var status *imap.Error
				if !errors.As(err, &status) {
					if a.parking.Load() {
						a.mu.Lock()
						a.queuedBytes -= queuedCharge
						a.mu.Unlock()
						continue
					}
					return
				}
			}
			created[folder] = true
		}
		a.mu.Lock()
		a.queuedBytes -= queuedCharge
		if work.control {
			a.reserveControlPublicationLocked(len(packets))
		}
		if err := a.chargeLocked(len(encoded)); err != nil {
			a.mu.Unlock()
			a.failedStage("storage_charge", err)
			return
		} // unknown APPEND is charged, never assumed absent
		var segment *segmentRecord
		if !work.control {
			key := segmentKey{dataID, generation}
			record := a.segments[key]
			record.bytes += len(encoded)
			record.appendPending++
			record.appends++
			segment = record
			for _, packet := range packets {
				_, _, seq, _ := parseHeader(packet)
				record.awaiting[seq] = true
			}
			dataAppends[dataID]++
		}
		a.mu.Unlock()
		for _, packet := range packets {
			a.link.note("append", a.config.ID, packet, generation, work.control)
		}
		appendStarted := time.Now()
		// Count the literal write as well as the tag wait. Keep the counter
		// on this pipe so late completions cannot affect a replacement.
		publishing := &target.dataPublishing
		if work.control {
			publishing = &target.actorControlActive
			a.actorControlStarts.Add(1)
			if len(target.interactiveTags) > 0 {
				a.actorControlOverlaps.Add(1)
			}
		}
		if !work.control {
			target.dataStarted.Store(appendStarted.UnixNano())
		}
		publishing.Add(1)
		obs := a.fieldAppend(target, work.control, appendStarted, work.queuedAt, len(encoded))
		cmd, startErr := target.startAppend(folder, encoded)
		obs.row()
		if startErr != nil {
			obs.finish(startErr)
		}
		if work.control {
			lastControlWrite = time.Now()
		} else {
			lastWrite = time.Now()
			lastBulkWrite = lastWrite
		}
		if startErr != nil {
			publishing.Add(-1)
			if a.parking.Load() {
				continue
			}
			return
		}
		inFlight++
		appendWait.Add(1)
		go func() {
			defer appendWait.Done()
			result, err := cmd.Wait()
			obs.finish(err)
			if err == nil && segment != nil {
				target.observeDataAppend(appendStarted, time.Now())
			}
			publishing.Add(-1)
			if err == nil {
				if segment == nil {
					a.controlAppended(result, len(encoded))
				}
				if segment != nil {
					a.mu.Lock()
					segment.appendPending--
					if result == nil || result.UID == 0 || result.UIDValidity == 0 || segment.validity != 0 && segment.validity != result.UIDValidity {
						segment.proofUnknown = true
					} else {
						segment.validity = result.UIDValidity
						segment.uids.AddNum(result.UID)
					}
					a.mu.Unlock()
				}
				a.appendCompleted(segment == nil, len(encoded), appendStarted)
				for _, packet := range packets {
					a.upBytes.Add(uint64(len(packet)))
				}
			}
			select {
			case completed <- err:
			case <-a.ctx.Done():
			}
		}()
	}
}

type MailSnapshot struct {
	ReaderReports     uint64                `json:"reader_reports,omitempty"`
	Reclamation       ReclamationSnapshot   `json:"reclamation"`
	Accounts          int                   `json:"accounts"`
	AllocatedAccounts int                   `json:"allocated_accounts"`
	GrantChanging     bool                  `json:"grant_changing"`
	GrantNegotiated   bool                  `json:"grant_negotiated"`
	Ready             int                   `json:"ready_accounts"`
	Writers           int                   `json:"writer_accounts"`
	ControlWriters    int                   `json:"control_writer_accounts"`
	Data              int                   `json:"data_accounts"`
	Failed            int                   `json:"failed_accounts"`
	Appended          uint64                `json:"appended_messages"`
	Retired           uint64                `json:"retired_segments"`
	RetainedBytes     int                   `json:"retained_bytes"`
	ReservedBytes     int                   `json:"reserved_retention_bytes"`
	RecoveredBytes    int                   `json:"recovered_retention_bytes"`
	Durable           bool                  `json:"retention_durable"`
	Lines             []MailAccountSnapshot `json:"lines"`
}
type MailAccountSnapshot struct {
 RC35ActorControlStarts uint64 `json:"rc35_actor_control_starts,omitempty"`
 RC35ActorControlOverlaps uint64 `json:"rc35_actor_control_overlaps,omitempty"`
	Paths                      []RolePath `json:"paths,omitempty"`
	ControlMessageReservations uint64     `json:"control_message_reservations"`
	ControlMessageLimit        int        `json:"control_message_limit"`
	ControlRecoveryReserve     int        `json:"control_recovery_reserve"`
	ControlBackpressure        bool       `json:"control_backpressure"`
	ControlOutgoingBytes       int        `json:"control_outgoing_retained_bytes"`
	ControlIncomingBytes       int        `json:"control_incoming_retained_bytes"`
	ControlOutstanding         int        `json:"control_outstanding"`
	ControlCollected           uint64     `json:"control_messages_collected"`
	IdleAuditComplete          bool `json:"idle_audit_complete"`
	RemainingSessionFolders    int `json:"remaining_session_folders"`
	SessionFoldersDeleted      uint64 `json:"session_folders_deleted"`
	UnverifiedFolders          uint64 `json:"unverified_session_folders"`
	AbandonedEmptied           uint64     `json:"abandoned_folders_emptied"`
	StorageRecoveryDeferred    bool       `json:"storage_recovery_deferred"`
	StoragePressure            bool       `json:"storage_pressure"`
	PeerStoragePressure        bool       `json:"peer_storage_pressure"`
	StorageRecoveryReady       bool       `json:"storage_recovery_ready"`
	MaintenanceFailure         string     `json:"maintenance_failure,omitempty"`
	ControlProofDeferred uint64 `json:"control_proof_deferred"`
	ControlProofRejected uint64 `json:"control_proof_rejected"`
	ControlProofExpectedValidity uint32 `json:"control_proof_expected_validity,omitempty"`
	ControlProofReceivedValidity uint32 `json:"control_proof_received_validity,omitempty"`
	Housekeeping               bool       `json:"housekeeping"`
	RecoveryFailure            string     `json:"recovery_failure,omitempty"`
	ControlPhase               int32      `json:"control_phase"`
	ControlCursor              uint32     `json:"control_cursor"`
	ControlCount               uint32     `json:"control_count"`
	DataAppended               uint64     `json:"data_appended_messages"`
	ControlAppended            uint64     `json:"control_appended_messages"`
	DataMIMEBytes              uint64     `json:"data_mime_bytes"`
	ControlMIMEBytes           uint64     `json:"control_mime_bytes"`
	AppendCompletionMS         int64      `json:"append_completion_ms"`
	FeedbackQueued             int        `json:"feedback_queue_depth"`
	InteractiveQueued          int        `json:"interactive_queue_depth"`
	ControlTags                int        `json:"control_tags_in_flight"`
	FeedbackWaitUS             int64      `json:"feedback_wait_last_us"`
	FeedbackPeakUS             int64      `json:"feedback_wait_peak_us"`
	FeedbackShared             uint64     `json:"feedback_shared_records"`
	InteractiveQueueUS         int64      `json:"interactive_queue_last_us"`
	InteractiveTagUS           int64      `json:"interactive_tag_wait_last_us"`
	InteractiveAppendUS        int64      `json:"interactive_append_last_us"`
	ControlReconnects          uint64     `json:"control_reconnects"`
	PeerReaderSlow             bool       `json:"peer_reader_slow,omitempty"`
	DelayedDataSkips           uint64     `json:"delayed_data_scan_skips,omitempty"`
	DelayedDataFallbacks       uint64     `json:"delayed_data_fallbacks,omitempty"`
	DelayedControlSkips        uint64     `json:"delayed_control_scan_skips,omitempty"`
	DelayedControlFallbacks    uint64     `json:"delayed_control_fallbacks,omitempty"`
	ControlPublicationMeanUS   int64      `json:"control_publication_mean_us"`
	ControlPublicationJitterUS int64      `json:"control_publication_jitter_us"`
	ControlPollMS              int64      `json:"control_poll_ms"`
	EmptyControlFetches        uint64     `json:"empty_control_fetches"`
	QueuedMIMEBytes            int        `json:"queued_mime_bytes"`
	StartupAttempts            uint32     `json:"startup_attempts"`
	StartupRetryAtMS           int64      `json:"startup_retry_at_ms,omitempty"`
	PeerVerified               bool       `json:"peer_verified"`
	RoleAttempts               int        `json:"role_attempts,omitempty"`
	RoleAttemptStartedMS       int64      `json:"role_attempt_started_ms,omitempty"`
	RoleAttemptElapsedMS       int64      `json:"role_attempt_elapsed_ms,omitempty"`
	RoleRetryAtMS              int64      `json:"role_retry_at_ms,omitempty"`
	PeerUnavailable            bool       `json:"peer_unavailable"`
	Account                    string     `json:"account"`
	Allocated                  bool       `json:"allocated"`
	Stage                      string     `json:"stage"`
	Failure                    string     `json:"failure,omitempty"`
	Ready                      bool       `json:"ready"`
	Writer                     bool       `json:"writer"`
	ControlWriter              bool       `json:"control_writer"`
	WriterRecovering           bool       `json:"writer_recovering"`
	WriterReconnects           uint64     `json:"writer_reconnects"`
	WriterRecoveryReason       string     `json:"writer_recovery_reason,omitempty"`
	Data                       bool       `json:"data"`
	RetainedBytes              int        `json:"retained_bytes"`
	BulkHeadroomBytes          int        `json:"bulk_headroom_bytes"`
	BulkBlocked                bool       `json:"bulk_blocked"`
	CollectionPageLimit        uint64     `json:"collection_page_limit"`
	ReservedBytes              int        `json:"reserved_retention_bytes"`
	RecoveredBytes             int        `json:"recovered_retention_bytes"`
	DataPhase                  int32      `json:"data_phase"`
	DataCursor                 uint32     `json:"data_cursor"`
	DataCount                  uint32     `json:"data_count"`
	DataGeneration             uint32     `json:"data_generation"`
	RTTMillis                  int64      `json:"rtt_ms"`
	RTTFresh                   bool       `json:"rtt_fresh"`
	IMAPLatencyFresh           bool       `json:"imap_latency_fresh"`
	IMAPLatencyMillis          int64      `json:"imap_latency_ms"`
	IMAPLatencyAtMS            int64      `json:"imap_latency_at_ms,omitempty"`
	ControlPublicationAtMS     int64      `json:"control_publication_at_ms,omitempty"`
	UploadBytes, DownloadBytes uint64
}

func (l *IMAPLink) Snapshot() MailSnapshot { return l.snapshot(false) }

// TraceSnapshot samples the actual role sockets only when a trace is
// requested. Normal admission, statistics and scheduling avoid these syscalls.
func (l *IMAPLink) TraceSnapshot() MailSnapshot { return l.snapshot(true) }

func (l *IMAPLink) snapshot(live bool) MailSnapshot {
	s := MailSnapshot{Accounts: len(l.accounts), Durable: l.store != nil, Reclamation: l.reclaimer.snapshot()}
	// Capture ownership together: reading per-account flags while writers turn
	// over can splice more than two different owners into one snapshot.
	l.reclaimer.mu.Lock()
	borrowed := make(map[*mailAccountState]bool, len(l.reclaimer.borrowed))
	for a := range l.reclaimer.borrowed {
		borrowed[a] = true
	}
	l.reclaimer.mu.Unlock()
	l.mu.Lock()
	var verified, allocated, unavailable [20]bool
	s.GrantNegotiated = l.grantSession != (SessionID{})
	s.GrantChanging = l.grantChanging
	var peerSlow [20]bool
	if live && l.readerAdvice.id == l.attached {
		s.ReaderReports = l.readerAdvice.reports
		peerSlow = l.recentReaderAdviceLocked(l.attached, time.Now())
	}
	for i, a := range l.accounts {
		verified[i] = l.peers[a.config.ID] && (!l.adaptiveAccounts.Load() || (l.peerSession == l.attached && l.routeAcks[a.config.ID]))
		unavailable[i] = l.remoteUnavailable[a.config.ID]
		allocated[i] = !s.GrantNegotiated || l.stableGrant[a.config.ID]
		if allocated[i] {
			s.AllocatedAccounts++
		}
	}
	l.mu.Unlock()
	for i, a := range l.accounts {
		a.mu.Lock()
		if a.ready {
			s.Ready++
		}
		writer := !a.failed && a.writer != nil
		if writer {
			s.Writers++
		}
		controlWriter := !a.failed && a.controlWriter != nil
		if controlWriter {
			s.ControlWriters++
		}
		if !a.failed && a.ready && a.data != nil && a.id != (SessionID{}) {
			s.Data++
		}
		if a.failed && !a.unallocated.Load() {
			s.Failed++
		}
		s.RetainedBytes += a.spent
		s.ReservedBytes += a.reserved
		s.RecoveredBytes += a.recovered
		line := MailAccountSnapshot{Allocated: allocated[i], Housekeeping: borrowed[a], Account: a.config.ID, Stage: a.stage, Failure: a.failure, Ready: a.ready, Writer: writer, ControlWriter: controlWriter, Data: !a.failed && a.ready && a.data != nil && a.id != (SessionID{}), RetainedBytes: a.spent}
		for _, role := range []struct {
			name string
			pipe *mailPipe
		}{{"control_read", a.control}, {"control_write", a.controlWriter}, {"data_read", a.data}, {"data_write", a.writer}} {
			if role.pipe != nil && role.pipe.path.ID != 0 {
				path := role.pipe.pathSnapshot(role.name)
				if live && role.pipe.conn != nil {
					path.CurrentTCP = pathdiag.ReadTCP(role.pipe.conn.NetConn())
				}
				line.Paths = append(line.Paths, path)
			}
		}
		line.WriterRecovering, line.WriterReconnects, line.WriterRecoveryReason = a.writerRecovering, a.writerReconnects, a.writerRecoveryReason
		line.DataAppended, line.ControlAppended = a.dataAppendCount.Load(), a.controlAppendCount.Load()
		line.DataMIMEBytes, line.ControlMIMEBytes = a.dataMIMEBytes.Load(), a.controlMIMEBytes.Load()
		line.AppendCompletionMS = time.Duration(a.appendLatency.Load()).Milliseconds()
		line.InteractiveQueueUS = a.interactiveQueueUS.Load()
		line.FeedbackQueued = len(a.feedbackQueue)
		line.InteractiveQueued = len(a.interactive)
		if a.controlWriter != nil { line.ControlTags = len(a.controlWriter.interactiveTags) }
		line.FeedbackWaitUS = a.feedbackWaitUS.Load()
		line.FeedbackPeakUS = a.feedbackPeakUS.Load()
		line.FeedbackShared = a.feedbackShared.Load()
        line.RC35ActorControlStarts=a.actorControlStarts.Load()
        line.RC35ActorControlOverlaps=a.actorControlOverlaps.Load()
		line.InteractiveTagUS = a.interactiveTagUS.Load()
		line.InteractiveAppendUS = a.interactiveAppendUS.Load()
		line.QueuedMIMEBytes = a.queuedBytes
		line.StartupAttempts = a.startupAttempts
		if !a.startupRetryAt.IsZero() {
			line.StartupRetryAtMS = a.startupRetryAt.UnixMilli()
		}
		line.ReservedBytes, line.RecoveredBytes = a.reserved, a.recovered
		line.BulkHeadroomBytes = max(0, prototypePhysicalBudget-reservationQuantum-a.spent-a.queuedBytes)
		line.BulkBlocked = a.bulkBlocked
		line.CollectionPageLimit = a.collectionMessageLimitLocked()
		line.ControlMessageReservations = a.controlMessageReservationsLocked()
		line.ControlMessageLimit = controlMessageLimit
		line.ControlRecoveryReserve = controlRecoveryMessages
		line.ControlBackpressure = line.ControlMessageReservations >= controlMessageLimit
		line.ControlOutstanding = len(a.maintenance.writes)
		line.ControlOutgoingBytes = a.maintenance.controlBytes
		line.ControlIncomingBytes = a.maintenance.incomingBytes
		line.ControlCollected = a.maintenance.controlMessages
		line.IdleAuditComplete = !a.maintenance.lastIdle.IsZero()
		if line.IdleAuditComplete {
			line.RemainingSessionFolders = a.maintenance.remainingFolders
		}
		line.SessionFoldersDeleted = a.maintenance.deletedFolders
		line.UnverifiedFolders = a.maintenance.unverifiedFolders
		line.AbandonedEmptied = a.maintenance.emptiedFolders
		line.StorageRecoveryDeferred = !a.maintenance.recoveryReady && !a.maintenance.recovered && !a.historyRequiredLocked()
		line.StoragePressure = a.storagePressureLocked()
		line.PeerStoragePressure = a.maintenance.peerPressure
		line.StorageRecoveryReady = a.maintenance.recoveryReady || a.maintenance.recovered
		line.MaintenanceFailure = a.maintenance.failure
		line.ControlProofDeferred=a.maintenance.proofDeferred
		line.ControlProofRejected=a.maintenance.proofRejected
		line.ControlProofExpectedValidity=a.maintenance.proofExpectedValidity
		line.ControlProofReceivedValidity=a.maintenance.proofReceivedValidity
		line.PeerVerified = verified[i]
		line.RoleAttempts = a.roleAttempts
		if !a.roleAttemptStarted.IsZero() {
			line.RoleAttemptStartedMS = a.roleAttemptStarted.UnixMilli()
		}
		line.RoleAttemptElapsedMS = a.roleAttemptElapsed.Milliseconds()
		if !a.roleRetryAt.IsZero() {
			line.RoleRetryAtMS = a.roleRetryAt.UnixMilli()
		}
		line.PeerUnavailable = unavailable[i]
		line.ControlReconnects = a.controlReconnects.Load()
		line.PeerReaderSlow = peerSlow[i]
		line.DelayedDataSkips = a.delayedDataSkips.Load()
		line.DelayedDataFallbacks = a.delayedDataFallbacks.Load()
		line.DelayedControlSkips = a.delayedControlSkips.Load()
		line.DelayedControlFallbacks = a.delayedControlFallbacks.Load()
		line.ControlPublicationAtMS = a.controlServiceAt.Load() / int64(time.Millisecond)
		line.ControlPublicationMeanUS = a.controlServiceMean.Load() / 1000
		line.ControlPublicationJitterUS = a.controlServiceJitter.Load() / 1000
		line.RecoveryFailure = a.recoveryFailure
		if a.control != nil {
			line.ControlPhase = a.control.phase.Load()
			line.ControlPollMS = a.control.controlPollMS.Load()
			line.EmptyControlFetches = a.control.emptyControlFetches.Load()
			line.ControlCursor = a.control.cursor.Load()
			if box := a.control.client.Mailbox(); box != nil {
				line.ControlCount = box.NumMessages
			}
		}
		line.RTTMillis = measuredMillis(a.rtt)
		line.RTTFresh = a.rttAt != 0 && time.Duration(time.Now().UnixNano())-a.rttAt < 30*time.Second
		line.UploadBytes, line.DownloadBytes = a.upBytes.Load(), a.downBytes.Load()
		if a.control != nil {
			line.IMAPLatencyMillis = measuredMillis(time.Duration(a.control.latency.Load()))
			at := a.control.latencyAt.Load()
			line.IMAPLatencyAtMS = at / int64(time.Millisecond)
			line.IMAPLatencyFresh = at != 0 && time.Now().UnixNano()-at < int64(5*time.Second)
		}
		if p := a.data; p != nil {
			line.DataPhase = p.phase.Load()
			line.DataCursor = p.cursor.Load()
			line.DataGeneration = p.generationDebug.Load()
			if selected := p.client.Mailbox(); selected != nil {
				line.DataCount = selected.NumMessages
			}
		}
		s.Lines = append(s.Lines, line)
		a.mu.Unlock()
		s.Appended += a.appended.Load()
		s.Retired += a.retired.Load()
	}
	return s
}

const dataPipelineDepth = 2

type mailPipe struct {
	readerHistory readerHistory
	fieldOwner *mailAccountState
	path                pathdiag.Connection
	initialTCP          *pathdiag.TCP
	lastNoop            atomic.Pointer[pathdiag.Noop]
	interactiveAckAt    atomic.Int64 // successful tagged APPEND, this physical pipe only
	waitingRoute        bool
	resumeRoute         func(context.Context) error
	pauseRead           chan struct{}
	slot                uint32
	interactiveMu       sync.Mutex
	controlStarted      atomic.Int64
	controlReleased     chan struct{} // coalesced wake-up for the sole publisher
	interactiveTags     chan struct{}
	actorControlActive  atomic.Int32
	dataPublishing      atomic.Int32
	dataStarted         atomic.Int64
	dataSlowAt          atomic.Int64
	interactiveWait     sync.WaitGroup
	fetchBatch          uint32 // immutable after attachment; zero preserves the eight-container default
	client              *imapclient.Client
	conn                *tls.Conn
	cancel              func() bool
	wake                chan struct{}
	invalid             atomic.Bool
	after               uint32
	done                chan struct{}
	closeOnce           sync.Once
	commands            chan mailCommand
	rotate              func(context.Context) error
	onPacket            func([]byte)
	onControlConsumed   func(imap.UID, uint32, int)
	observer            mailReadObserver
	controlPollDelay    func() time.Duration
	controlPollMS       atomic.Int64
	emptyControlFetches atomic.Uint64
	controlEOF          atomic.Bool
	generation          uint32
	phase               atomic.Int32
	cursor              atomic.Uint32
	generationDebug     atomic.Uint32
	confirmed           uint32
	consumed            imap.UIDSet
	consumedMIMEBytes   atomic.Int64
	allowExpunge        atomic.Bool
	validity            uint32
	service             time.Duration
	knownFolders        map[string]bool // SELECT owner only; never shared with a writer
	uidControl          atomic.Bool
	latency             atomic.Int64
	latencyAt           atomic.Int64
}

func openMailPipe(ctx context.Context, a MailAccount) (*mailPipe, error) {
	return openMailPipeAttempt(ctx, ctx, a)
}
func openMailPipeAttempt(attempt, ctx context.Context, a MailAccount) (*mailPipe, error) {
	dial, stop := context.WithTimeout(attempt, 15*time.Second)
	defer stop()
	var d NetworkDialer = a.Dialer
	if d == nil {
		d = &net.Dialer{}
	}
	address := a.Host
	if a.DialIP != "" {
		address = a.DialIP
	}
	dialStarted := time.Now()
	raw, err := d.DialContext(dial, "tcp", net.JoinHostPort(address, strconv.Itoa(a.Port)))
	if err != nil {
		return nil, ErrClosed
	}
	path := pathdiag.New(raw, dialStarted, a.DialIP)
	tlsStarted := time.Now()
	conn := tls.Client(raw, &tls.Config{ServerName: a.Host, RootCAs: a.Roots, MinVersion: tls.VersionTLS12})
	stopDialIO := context.AfterFunc(dial, func() { raw.Close() })
	defer stopDialIO()
	if err = conn.HandshakeContext(dial); err != nil {
		raw.Close()
		var verify *tls.CertificateVerificationError
		if errors.As(err, &verify) {
			return nil, ErrAuth
		}
		return nil, ErrClosed
	}
	path.TLSUS = time.Since(tlsStarted).Microseconds()
	p := &mailPipe{path: path, pauseRead: make(chan struct{}), conn: conn, interactiveTags: make(chan struct{}, 2), controlReleased: make(chan struct{}, 1), wake: make(chan struct{}, 1), done: make(chan struct{})}
	p.commands = make(chan mailCommand, 1)

	changed := func() {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
	p.client = imapclient.New(conn, &imapclient.Options{UnilateralDataHandler: &imapclient.UnilateralDataHandler{Mailbox: func(*imapclient.UnilateralDataMailbox) { changed() }, Expunge: func(uint32) {
		if !p.allowExpunge.Load() && !p.uidControl.Load() {
			p.invalid.Store(true)
		}
		changed()
	}}})
	p.cancel = context.AfterFunc(ctx, func() { raw.Close(); p.client.Close() })
	loginStarted := time.Now()
	if err = p.client.Login(a.Username, a.Password).Wait(); err != nil {
		p.close()
		var status *imap.Error
		if errors.As(err, &status) && (status.Code == imap.ResponseCodeAuthenticationFailed || status.Code == imap.ResponseCodeAuthorizationFailed) {
			return nil, ErrAuth
		}
		return nil, ErrClosed
	}
	p.path.LoginUS = time.Since(loginStarted).Microseconds()
	p.path.LoginIncludesGreeting = true
	p.initialTCP = pathdiag.ReadTCP(raw)
	if a.DialIP == "" {
		p.observer, _ = d.(mailReadObserver)
	}
	if !stopDialIO() {
		p.close()
		return nil, ErrClosed
	}
	return p, nil
}

// The IMAP decoder changes read deadlines internally; a socket deadline alone
// cannot bound LOGIN/SELECT. A timer interrupts the underlying transport.
func (p *mailPipe) limit(d time.Duration) func() bool {
	timer := time.AfterFunc(d, func() { p.conn.NetConn().Close(); p.client.Close() })
	return timer.Stop
}

func (p *mailPipe) close() {
	p.closeOnce.Do(func() {
		close(p.done)
		p.cancel()
		// TLS CloseNotify can wait for a peer which is stuck in an IMAP
		// command. Close the underlying transport first so reader teardown
		// never serializes ten five-second TLS shutdown waits.
		p.conn.NetConn().Close()
		p.client.Close()
	})
}
func (p *mailPipe) execute(ctx context.Context, run func(*mailPipe) error) error {
	cmd := mailCommand{run: run, done: make(chan error, 1)}
	select {
	case p.commands <- cmd:
	case <-p.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-cmd.done:
		return err
	case <-p.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *mailPipe) runCommand(cmd mailCommand) error {
	err := cmd.run(p)
	cmd.done <- err
	return err
}
func (p *mailPipe) selectLog(folder string, tail bool) (*imap.SelectData, error) {
	begin := time.Now()
	p.phase.Store(2)
	var selected *imap.SelectData
	var err error
	if tail {
		// Existing control folders must be opened without a redundant
		// CREATE. Some providers serialize or stall that metadata mutation
		// even though SELECT/STATUS on the same folder are responsive.
		selected, err = p.client.Select(folder, nil).Wait()
		if err != nil && !missingMailbox(err) {
			if taggedNo(err) {
				return nil, ErrProtocol
			}
			return nil, ErrClosed
		}
		if err != nil {
			selected = nil
		}
	}
	if selected == nil {
		if !p.knownFolders[folder] {
			if err := p.client.Create(folder, nil).Wait(); err != nil && !taggedNo(err) {
				return nil, ErrClosed
			}
		}
		selected, err = p.client.Select(folder, nil).Wait()
	}
	if err != nil {
		if !taggedNo(err) {
			return nil, ErrClosed
		}
		return nil, ErrProtocol
	}
	if selected == nil || selected.UIDValidity == 0 {
		return nil, ErrProtocol
	}
	if p.knownFolders == nil {
		p.knownFolders = make(map[string]bool)
	}
	p.knownFolders[folder] = true
	p.after = 0
	p.confirmed = selected.NumMessages
	p.validity = selected.UIDValidity
	p.service = time.Since(begin)
	p.consumed = nil
	p.consumedMIMEBytes.Store(0)
	p.latency.Store(int64(p.service))
	if tail {
		p.after = selected.NumMessages
		if p.uidControl.Load() {
			if selected.UIDNext == 0 {
				return nil, ErrProtocol
			}
			p.after = uint32(selected.UIDNext) - 1
		}
	}
	p.cursor.Store(p.after)
	return selected, nil
}
func (p *mailPipe) startAppend(folder string, body []byte) (*imapclient.AppendCommand, error) {
	cmd := p.client.Append(folder, int64(len(body)), nil)
	if _, err := cmd.Write(body); err != nil {
		return nil, ErrClosed
	}
	if err := cmd.Close(); err != nil {
		return nil, ErrClosed
	}
	return cmd, nil
}

// A verified empty DATA tail can use the existing maximum repair wait.
// IDLE still wakes immediately on a notification. A new segment or actual
// mail restores the shorter interval for a missed final EXISTS.
func dataAuditInterval(service time.Duration, quiet bool) time.Duration {
	const maximum = 100 * time.Millisecond
	if quiet {
		return maximum
	}
	return min(maximum, max(25*time.Millisecond, 4*service))
}

func (p *mailPipe) receive(ctx context.Context, out chan<- []byte) error {
	if p.uidControl.Load() {
		return p.receiveControl(ctx, out)
	}
	if p.waitingRoute {
		if err := p.resumeRoute(ctx); err != nil {
			if errors.Is(err, errReaderPaused) {
				return nil
			}
			return err
		}
	}
	quiet := false
	for {
		select {
		case <-p.pauseRead:
			return nil
		default:
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p.invalid.Load() {
			return ErrProtocol
		}
		select {
		case cmd := <-p.commands:
			if err := p.runCommand(cmd); err != nil {
				return err
			}
		default:
		}
		mbox := p.client.Mailbox()
		if mbox == nil {
			return ErrProtocol
		}
		messages := max(mbox.NumMessages, p.confirmed)
		if messages < p.after {
			return ErrProtocol
		}
		if p.rotate != nil && p.after == segmentAppends {
			quiet = false
			if messages != segmentAppends {
				return ErrProtocol
			}
			if err := p.rotate(ctx); err != nil {
				if errors.Is(err, errReaderPaused) {
					return nil
				}
				return err
			}
			continue
		}
		if messages > p.after {
			quiet = false
			p.phase.Store(1)
			batch := p.fetchBatch
			if batch == 0 {
				batch = 8
			}
			// Fetch only the available backlog. Small reads never wait for a batch.
			stop := min(messages, p.after+batch)
			if p.rotate != nil {
				stop = min(stop, segmentAppends)
			}
			obs := p.fieldOwner.fieldCommand(p, commandDataFetch, time.Time{})
			cmd := p.client.Fetch(imap.SeqSet{{Start: p.after + 1, Stop: stop}}, &imap.FetchOptions{UID: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{{Peek: true}}})
			for row := cmd.Next(); row != nil; row = cmd.Next() {
				obs.row()
				if p.invalid.Load() || row.SeqNum != p.after+1 || row.SeqNum > stop {
					p.conn.NetConn().Close()
					cmd.Close()
					return ErrProtocol
				}
				var raw []byte
				plainLimit, packetLimit := maxMailPlain, 16
				if p.rotate != nil { plainLimit, packetLimit = maxBulkMailPlain, maxBulkMailPackets }
				size := int64(-1)
				for item := row.Next(); item != nil; item = row.Next() {
					switch value := item.(type) {
					case imapclient.FetchItemDataUID:
						if p.rotate != nil {
							if value.UID == 0 {
								return ErrProtocol
							}
							p.consumed.AddNum(value.UID)
						}
					case imapclient.FetchItemDataRFC822Size:
						size = value.Size
					case imapclient.FetchItemDataBodySection:
						if raw != nil || value.Literal == nil {
							p.conn.NetConn().Close()
							cmd.Close()
							return ErrProtocol
						}
						var err error
						raw, err = readMailLiteralLimit(value.Literal, plainLimit)
						if err != nil || len(raw) > 2*plainLimit {
							p.conn.NetConn().Close()
							cmd.Close()
							return ErrCapacity
						}
					}
				}
				obs.size += int64(len(raw))
				if raw == nil || int64(len(raw)) != size {
					p.conn.NetConn().Close()
					cmd.Close()
					return ErrProtocol
				}
				if p.rotate != nil {
					// The receiver has the exact MIME size and consumed-UID proof.
					// Carry this total into retirement so a small incoming generation
					// can use the same byte-bounded fast collection as outgoing DATA.
					p.consumedMIMEBytes.Add(int64(len(raw)))
				}
				packets, err := decodeMailLimit(raw, plainLimit, packetLimit)
				if err == nil {
					for _, body := range packets {
						if p.onPacket != nil {
							p.onPacket(body)
						}
						select {
						case out <- body:
						case <-p.done:
							p.conn.NetConn().Close()
							cmd.Close()
							return ErrClosed
						case <-ctx.Done():
							p.conn.NetConn().Close()
							cmd.Close()
							return ctx.Err()
						}
					}
				}
				p.after = row.SeqNum
				p.cursor.Store(p.after)
			}
			err := cmd.Close()
			obs.finish(err)
			if err != nil {
				return ErrClosed
			}
			if p.after != stop {
				return ErrProtocol
			}
			continue
		}
		// A control reader polls without entering IDLE. DONE followed by
		// FETCH otherwise adds a whole extra provider round trip, and an
		// update queued just before IDLE can be held until a repair tick.
		// DATA retains IDLE and batch FETCH for high-throughput delivery.
		if p.rotate != nil && p.client.Caps().Has(imap.CapIdle) {
			p.phase.Store(3)
			idleObs := p.fieldOwner.fieldCommand(p, commandIdleWake, time.Time{})
			idle, err := p.client.Idle()
			if err != nil {
				return ErrClosed
			}
			idleDone := make(chan error, 1)
			go func() { idleDone <- idle.Wait() }()
			repair := time.NewTimer(dataAuditInterval(p.service, quiet))
			refresh := false
			// An EXISTS arriving between the check above and IDLE must not
			// sleep until another message. The bounded wake edge is retained.
			select {
			case <-p.done:
				repair.Stop()
				idle.Close()
				<-idleDone
				return ErrClosed
			case <-ctx.Done():
				repair.Stop()
				p.conn.NetConn().Close()
				idle.Close()
				<-idleDone
				return ctx.Err()
			case <-idleDone:
				repair.Stop()
				return ErrClosed
			case cmd := <-p.commands:
				repair.Stop()
				if err = idle.Close(); err != nil {
					<-idleDone
					return ErrClosed
				}
				<-idleDone
				if err = p.runCommand(cmd); err != nil {
					return err
				}
				continue
			case <-p.wake:
			case <-repair.C:
				idleObs.op = commandIdleTimer
				refresh = true
			}
			repair.Stop()
			if err = idle.Close(); err != nil {
				<-idleDone
				return ErrClosed
			}
			<-idleDone
			idleObs.finish(nil)
			if refresh {
				// A timer and EXISTS may become ready together. Freshly
				// announced mail does not need a second tail-discovery round
				// trip. Missing notifications still require a fresh selection audit.
				if current := p.client.Mailbox(); current != nil && current.Name == mbox.Name && current.NumMessages > p.after {
					continue
				}
				// EXISTS/IDLE is a wake hint, not proof of the log's tail. In
				// particular the final APPEND of a sealed segment must not be
				// stranded forever by a lost or coalesced notification.
				p.phase.Store(6)
				begin := time.Now()
				audit := p.fieldOwner.fieldCommand(p, commandDataAudit, begin)
				status, err := p.inventoryMailbox(mbox.Name, &imap.StatusOptions{NumMessages: true, UIDValidity: true})
				if err == nil && status.NumMessages != nil && *status.NumMessages > p.after {
					audit.count = int64(*status.NumMessages - p.after)
				}
				audit.finish(err)
				if err != nil {
					return ErrClosed
				}
				if status.NumMessages == nil || status.UIDValidity != p.validity || *status.NumMessages < p.after {
					return ErrProtocol
				}
				p.confirmed = *status.NumMessages
				quiet = p.confirmed == p.after
				p.service = (3*p.service + time.Since(begin)) / 4
			}
		} else {
			begin := time.Now()
			if err := p.client.Noop().Wait(); err != nil {
				p.recordNoop(begin, err)
				return ErrClosed
			}
			p.recordNoop(begin, nil)
			p.latency.Store(int64(time.Since(begin)))
			delay := min(5*time.Millisecond, max(time.Millisecond, time.Since(begin)/16))
			select {
			case <-p.done:
				return ErrClosed
			case <-ctx.Done():
				return ctx.Err()
			case <-p.wake:
			case <-time.After(delay):
			case cmd := <-p.commands:
				if err := p.runCommand(cmd); err != nil {
					return err
				}
			}
		}
	}
}

func readMailLiteral(literal imap.LiteralReader) ([]byte, error) {
	return readMailLiteralLimit(literal, maxMailPlain)
}

func readMailLiteralLimit(literal imap.LiteralReader, plainLimit int) ([]byte, error) {
	n := literal.Size()
	if n < 0 || n > int64(2*plainLimit) {
		return nil, ErrCapacity
	}
	raw := make([]byte, int(n))
	_, err := io.ReadFull(literal, raw)
	return raw, err
}

func decodeMail(raw []byte) ([][]byte, error) {
	return decodeMailLimit(raw, maxMailPlain, 16)
}

func decodeMailLimit(raw []byte, plainLimit, packetLimit int) ([][]byte, error) {
	if len(raw) > 2*plainLimit {
		return nil, ErrCapacity
	}
	var body []byte
	var err error
	if payload, canonical := bytes.CutPrefix(raw, []byte(ascii85MIMEHeader)); canonical {
		// 'z' encodes a full zero word. Leave one word of headroom so
		// Decode consumes trailing CRLF even for a maximum-size container.
		size := min(plainLimit+4, 4*(len(payload)/5+2+bytes.Count(payload, []byte{'z'})))
		buf := make([]byte, size)
		n, consumed, decodeErr := ascii85.Decode(buf, payload, true)
		if decodeErr != nil || consumed != len(payload) || n > plainLimit {
			return nil, ErrProtocol
		}
		body = buf[:n]
	} else {
		// Providers can refold or prepend MIME headers.
		message, parseErr := mail.ReadMessage(bytes.NewReader(raw))
		if parseErr != nil || message.Header.Get("Content-Type") != "application/octet-stream" ||
			!strings.EqualFold(message.Header.Get("Content-Transfer-Encoding"), "7bit") ||
			message.Header.Get("Subject") != "ITOM4" {
			return nil, ErrProtocol
		}
		body, err = io.ReadAll(io.LimitReader(ascii85.NewDecoder(message.Body), int64(plainLimit+1)))
		if err != nil || len(body) > plainLimit {
			return nil, ErrProtocol
		}
	}
	if bytes.HasPrefix(body, []byte(wireMagic)) {
		if _, _, _, err = parseHeader(body); err != nil {
			return nil, err
		}
		return [][]byte{body}, nil
	}
	if len(body) < 6 || !bytes.Equal(body[:4], []byte("ITB4")) {
		return nil, ErrProtocol
	}
	n := int(binary.BigEndian.Uint16(body[4:6]))
	if n < 2 || n > packetLimit {
		return nil, ErrProtocol
	}
	body = body[6:]
	packets := make([][]byte, 0, n)
	for range n {
		if len(body) < 4 {
			return nil, ErrProtocol
		}
		size := int(binary.BigEndian.Uint32(body[:4]))
		body = body[4:]
		if size > len(body) {
			return nil, ErrProtocol
		}
		packet := body[:size]
		body = body[size:]
		if _, _, _, err = parseHeader(packet); err != nil {
			return nil, err
		}
		packets = append(packets, packet)
	}
	if len(body) != 0 {
		return nil, ErrProtocol
	}
	return packets, nil
}
func packMail(packets [][]byte) []byte {
	if len(packets) == 1 {
		return packets[0]
	}
	size := 6 + 4*len(packets)
	for _, packet := range packets {
		size += len(packet)
	}
	body := make([]byte, 0, size)
	body = append(body, 'I', 'T', 'B', '4', 0, byte(len(packets)))
	for _, packet := range packets {
		body = binary.BigEndian.AppendUint32(body, uint32(len(packet)))
		body = append(body, packet...)
	}
	return body
}

// Tagged publication service time is different from the control reader's NOOP
// RTT. Physical message counts/bytes expose coalescing and provider-command
// cost without exporting credentials, packet contents or a synthetic speed.
func (a *mailAccountState) appendCompleted(control bool, n int, started time.Time) {
	a.appended.Add(1)
	if control {
		a.controlAppendCount.Add(1)
		a.controlMIMEBytes.Add(uint64(n))
	} else {
		a.dataAppendCount.Add(1)
		a.dataMIMEBytes.Add(uint64(n))
	}
	sample := int64(time.Since(started))
	for old := a.appendLatency.Load(); ; old = a.appendLatency.Load() {
		next := sample
		if old > 0 {
			next = (7*old + sample) / 8
		}
		if a.appendLatency.CompareAndSwap(old, next) {
			break
		}
	}
}
