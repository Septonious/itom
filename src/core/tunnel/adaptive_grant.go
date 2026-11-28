package tunnel

import (
	"itom.local/core/accountpolicy"
	"itom.local/mailstream"
	"slices"
	"time"
)

// A grant is a ceiling, not a promise of bandwidth. The client independently
// controls active paths. Reserve all baseline paths; lend one extra path only
// after measured sustained demand and health. All changes use LiveAccountGrant.
const elasticGrantCooldown = 10 * time.Second

type grantDemandWatch struct {
	at, lastChange          time.Time
	healthy, quiet, bad     int
	peerHealthy             int
	peer                    mailstream.SenderDemand
	demand                  bool
	sent, received, retries uint64
}

func (a *sessionAdmission) observeDemand(id string, mail mailstream.MailSnapshot, s mailstream.Snapshot, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := len(a.accounts)
	grant := a.grants[id]
	if n <= accountpolicy.SharedProfileMaximum || a.owners[id] == 0 || !mail.GrantNegotiated || mail.GrantChanging || mail.AllocatedAccounts != len(grant) || s.Closed {
		return false
	}
	index := slices.Index(a.order, id)
	if index < 0 {
		return false
	}
	baseline := accountpolicy.BaselineCount(n, len(a.order), index)
	if a.adaptive == nil {
		a.adaptive = map[string]*grantDemandWatch{}
	}
	w := a.adaptive[id]
	if w == nil {
		w = &grantDemandWatch{}
		a.adaptive[id] = w
	}
	active, fresh, queued := 0, 0, 0
	badPath := false
	byID := map[string]mailstream.MailAccountSnapshot{}
	for _, l := range mail.Lines {
		byID[l.Account] = l
		if l.Allocated != slices.Contains(grant, l.Account) {
			return false
		}
		if l.Allocated && l.PeerActive && l.Ready && l.Data && l.Writer && l.ControlWriter && l.Failure == "" && !l.PeerUnavailable {
			active++
			queued += l.QueuedMIMEBytes
			if l.IMAPLatencyFresh && l.IMAPLatencyMillis > 0 {
				fresh++
				if l.IMAPLatencyMillis >= 250 {
					badPath = true
				}
			}
			if l.BulkBlocked || l.ControlBackpressure {
				badPath = true
			}
		}
	}
	elapsed := now.Sub(w.at)
	contiguous := !w.at.IsZero() && elapsed > 0 && elapsed <= 5*time.Second && s.BulkDelivered >= w.sent && s.ReceivedPayload >= w.received && s.Retransmissions >= w.retries
	// Only same-direction delivery and unsent DATA with actual writer pressure
	// are evidence that widening this grant would serve productive demand.
	// A quiet writer with a large stale outstanding window is not saturated.
	minimumProgress := uint64(32<<10) * uint64(max(0, min(elapsed, 5*time.Second)).Nanoseconds()) / uint64(time.Second)
	minimumProgress = max(minimumProgress, 1)
	outgoingProgress := contiguous && s.BulkDelivered-w.sent >= minimumProgress
	incomingProgress := contiguous && s.ReceivedPayload-w.received >= minimumProgress
	// Do not treat a single late or repaired record as evidence that all
	// paths are congested. Bound retransmitted wire bytes conservatively
	// using the largest possible record; historical counters include control
	// retries too. Permit at most 5% of new outgoing delivered bytes. A
	// stalled sender still fails this test on the very first retry.
	retryPressure := contiguous && s.Retransmissions-w.retries > (s.BulkDelivered-w.sent)/(20*mailstream.MaxRecordWireBytes)
	localPending := s.BulkOutstanding >= 128<<10
	peerPending := s.PeerDemandFresh && s.PeerBulkPending >= 128<<10
	// Legacy peer pending is activity protection, not proof of saturation.
	expanding := localPending && s.UnsentBulkBytes >= 64<<10 && queued >= 64<<10 && outgoingProgress
	// Distinct fresh authenticated client reports can demonstrate upload
	// pressure. A reported backlog alone is not evidence: require actual
	// incoming progress at the ingress, and bounded retry amplification.
	peerNew := s.PeerUploadFresh && s.PeerUpload.Sequence > w.peer.Sequence
	peerValid := peerNew && w.peer.Sequence != 0 && s.PeerUpload.Delivered >= w.peer.Delivered && s.PeerUpload.Retries >= w.peer.Retries
	peerExpanding := peerValid && incomingProgress && s.PeerUpload.Unsent >= 64<<10 && s.PeerUpload.Queued >= 64<<10 &&
		s.PeerUpload.Delivered-w.peer.Delivered >= minimumProgress &&
		s.PeerUpload.Retries-w.peer.Retries <= (s.PeerUpload.Delivered-w.peer.Delivered)/10
	if peerNew {
		w.peer = s.PeerUpload
	}
	pending := localPending || peerPending || (s.PeerUploadFresh && s.PeerUpload.Unsent >= 64<<10)
	progressing := outgoingProgress || incomingProgress
	w.demand = pending || progressing
	w.at, w.sent, w.received, w.retries = now, s.BulkDelivered, s.ReceivedPayload, s.Retransmissions
	// The peer's receipt RTT reflects the end-to-end mail path; a fast server
	// IMAP command by itself is not proof of healthy cellular bandwidth.
	controlHealthy := s.InteractiveReceiptRTTMS > 0 && s.InteractiveReceiptRTTMS <= max(450, 2*s.InteractiveReceiptMinRTTMS) && s.InteractiveReceiptRTTMS < 700
	commonPressure := s.MobileDraining || s.PeerDemandFresh && s.PeerDraining || s.InteractiveQueueLimited || badPath
	pressure := commonPressure || retryPressure
	healthyPaths := contiguous && fresh >= min(3, active) && active == len(grant) && controlHealthy && !commonPressure
	healthy := healthyPaths && expanding && !retryPressure
	if !healthyPaths || !s.PeerUploadFresh || (peerNew && !peerExpanding) {
		w.peerHealthy = 0
	} else if peerExpanding {
		w.peerHealthy++
	}
	if healthy {
		w.healthy++
	} else {
		w.healthy = 0
	}
	if contiguous && !w.demand {
		w.quiet++
	} else {
		w.quiet = 0
	}
	if contiguous && (pressure || (pending && !progressing)) {
		w.bad++
	} else {
		w.bad = 0
	}
	if !w.lastChange.IsZero() && now.Sub(w.lastChange) < elasticGrantCooldown {
		return false
	}
	// Extra paths can overlap a quiet user's baseline, never displace it. If
	// the owner becomes busy, relinquish the loan at the next safe transition.
	reclaim := -1
	for i := baseline; i < len(grant); i++ {
		for peer, other := range a.grants {
			if peer == id || !slices.Contains(other, grant[i]) {
				continue
			}
			state := a.adaptive[peer]
			if state == nil || now.Sub(state.at) > 5*time.Second || state.demand {
				reclaim = i
				break
			}
		}
		if reclaim >= 0 {
			break
		}
	}
	if len(grant) > baseline && (reclaim >= 0 || w.bad >= 3 || w.quiet >= 5) {
		if reclaim < 0 {
			reclaim = len(grant) - 1
		}
		next := slices.Clone(grant)
		a.grants[id] = slices.Delete(next, reclaim, reclaim+1)
		w.lastChange = now
		w.healthy = 0
		w.peerHealthy = 0
		return true
	}
	if max(w.healthy, w.peerHealthy) < 3 || len(grant) >= n {
		return false
	}
	// First prefer an unassigned account; only borrow an account from another
	// authenticated user if that user has fresh, sustained idle evidence.
	for _, shared := range []bool{false, true} {
		for _, account := range a.accounts {
			if slices.Contains(grant, account) {
				continue
			}
			l, ok := byID[account]
			if !ok || !l.Ready || l.Failure != "" || l.BulkBlocked || l.PeerUnavailable || l.StoragePressure || l.PeerStoragePressure || l.BulkHeadroomBytes < storageGrantMinimumHeadroom {
				continue
			}
			occupied, allowed := false, true
			for peer, other := range a.grants {
				if peer == id || !slices.Contains(other, account) {
					continue
				}
				occupied = true
				state := a.adaptive[peer]
				if state == nil || now.Sub(state.at) > 5*time.Second || state.quiet < 5 || state.demand {
					allowed = false
				}
			}
			if occupied != shared || !allowed {
				continue
			}
			a.grants[id] = append(slices.Clone(grant), account)
			w.lastChange = now
			w.healthy = 0
			w.peerHealthy = 0
			return true
		}
	}
	return false
}
