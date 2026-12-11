package tunnel

import (
	"slices"
	"sort"
	"time"

	"itom.local/core/accountpolicy"
	mailstream "itom.local/mailstream"
)

type qualitySample struct {
	at                        time.Time
	command, app, publication int64
}
type capacityObserver struct {
	last            time.Time
	bytes           uint64
	sampleAt, appAt int64
	samples         []qualitySample
}

// Use fresh selected-socket timings and fresh control receipt/application
// observations, with a rolling low-load baseline instead of a lifetime min.
// This is an experimental quality estimator, not a measurement of one-way RTT.
func (o *capacityObserver) observe(now time.Time, mail mailstream.MailSnapshot, s mailstream.Snapshot, app, appAt int64) accountpolicy.Observation {
	ms := now.UnixMilli()
	out := accountpolicy.Observation{}
	if !o.last.IsZero() && now.After(o.last) && s.BulkDeliveredBytes >= o.bytes {
		out.Rate = int64(float64(s.BulkDeliveredBytes-o.bytes) / now.Sub(o.last).Seconds())
	}
	o.last, o.bytes = now, s.BulkDeliveredBytes
	out.Progress = out.Rate > 0
	out.Queue = int64(max(0, s.PendingBytes-s.DeliveryFlight))
	// Stream credit is consumption accounting, not queued carrier data. A
	// completed bulk transfer can leave up to a credit batch per live stream
	// unadvertised. Do not expand for a draining flight or hold borrowed roles
	// indefinitely on that residual credit. A quiet return is still a normal
	// authenticated grant transaction; no credit, custody or debt is refunded.
	out.Demand = out.Queue >= 512<<10 || (s.BulkWindowLimited && out.Queue >= 128<<10 && s.BulkOutstanding >= 512<<10)
	out.Quiet = !out.Demand && out.Rate < 1250 && s.PendingBytes < 8192 && s.DeliveryFlight < 8192 && s.ReceiveBuffered < 8192
	var commands, publications []int64
	var newest int64
	pressure := false
	for _, l := range mail.Lines {
		if !l.Allocated {
			continue
		}
		if l.Ready && l.Data && l.Writer && l.ControlWriter && l.Failure == "" && !l.PeerUnavailable {
			out.Ready++
			if l.ControlPublicationAtMS > 0 && ms >= l.ControlPublicationAtMS && ms-l.ControlPublicationAtMS <= 3000 && l.ControlPublicationMeanUS > 0 {
				publications = append(publications, (l.ControlPublicationMeanUS+l.ControlPublicationJitterUS+999)/1000)
			}
			if l.IMAPLatencyFresh && l.IMAPLatencyAtMS > 0 && ms >= l.IMAPLatencyAtMS && ms-l.IMAPLatencyAtMS <= 3000 && l.IMAPLatencyMillis > 0 {
				commands = append(commands, l.IMAPLatencyMillis)
				newest = max(newest, l.IMAPLatencyAtMS)
			}
		}
		pressure = pressure || l.ControlBackpressure || l.WriterRecovering || l.PeerStoragePressure || l.PeerUnavailable || l.BulkBlocked || l.Failure != ""
	}
	sort.Slice(publications, func(i, j int) bool { return publications[i] < publications[j] })
	var publication int64
	if len(publications) >= 2 {
		publication = publications[(len(publications)*95+99)/100-1]
	}
	sort.Slice(commands, func(i, j int) bool { return commands[i] < commands[j] })
	if appAt <= 0 || ms < appAt || ms-appAt > 3000 || app <= 0 {
		app = 0
	}
	// The server uses authenticated interactive receipt timing, not a fake
	// application RTT. Keep independent baselines at each endpoint.
	if app == 0 && s.InteractiveSampleAtMS > 0 && ms >= s.InteractiveSampleAtMS && ms-s.InteractiveSampleAtMS <= 3000 {
		app, appAt = s.InteractiveReceiptRTTMS, s.InteractiveSampleAtMS
	}
	out.Fresh = len(commands) >= 2 && app > 0 && out.Ready >= 2 && !mail.GrantChanging
	out.AppRTT, out.PublicationP95 = app, publication
	if len(commands) >= 2 {
		out.CommandP95 = commands[(len(commands)*95+99)/100-1]
	}
	if out.Fresh {
		out.QualityAtMS = min(newest, appAt)
	}
	// Timestamp independence matters; a repeated snapshot doesn't train baseline.
	keep := o.samples[:0]
	for _, q := range o.samples {
		if now.Sub(q.at) <= 60*time.Second {
			keep = append(keep, q)
		}
	}
	o.samples = keep
	if out.Fresh && out.Quiet && !pressure && newest > o.sampleAt && appAt > o.appAt {
		o.samples = append(o.samples, qualitySample{now, commands[(len(commands)*95+99)/100-1], app, publication})
		o.sampleAt, o.appAt = newest, appAt
		if len(o.samples) > 64 {
			o.samples = o.samples[len(o.samples)-64:]
		}
	}
	out.Severe = pressure || s.InteractiveQueueLimited || out.Ready < 2
	out.Congested = out.Severe
	out.BaselineSamples = len(o.samples)
	if !out.Fresh || len(o.samples) < 5 {
		out.Healthy = false
		return out
	}
	var cmdBase, appBase, pubBase []int64
	for _, q := range o.samples {
		cmdBase = append(cmdBase, q.command)
		appBase = append(appBase, q.app)
		if q.publication > 0 {
			pubBase = append(pubBase, q.publication)
		}
	}
	sort.Slice(cmdBase, func(i, j int) bool { return cmdBase[i] < cmdBase[j] })
	sort.Slice(appBase, func(i, j int) bool { return appBase[i] < appBase[j] })
	cb, ab := cmdBase[len(cmdBase)/5], appBase[len(appBase)/5]
	cmd := commands[(len(commands)*95+99)/100-1]
	out.ExcessMS = max(0, cmd-cb, app-ab)
	out.Congested = out.Congested || cmd > max(cb*2, cb+30) || app > ab+60
	out.Healthy = !out.Congested && cmd <= max(cb*3/2, cb+15) && app <= ab+30
	if publication > 0 && len(pubBase) >= 5 {
		sort.Slice(pubBase, func(i, j int) bool { return pubBase[i] < pubBase[j] })
		pb := pubBase[len(pubBase)/5]
		out.ExcessMS = max(out.ExcessMS, publication-pb)
		out.Congested = out.Congested || publication > max(pb*2, pb+30)
		out.Healthy = out.Healthy && !out.Congested && publication <= max(pb*3/2, pb+15)
	}
	return out
}

type capacityState struct {
	session                       *mailstream.Session
	observer                      capacityObserver
	controller                    accountpolicy.Controller
	epoch                         uint32
	transitionAt                  time.Time
	lastReason                    string
	lastPeerSeq                   uint64
	peerSeq                       uint64
	peerAgeMS                     int64
	peerValid                     bool
	baseline, ceiling, spareCount int
	local, peer                   accountpolicy.Observation
	mode, pendingMode             mailstream.CarrierMode
	pendingSince                  time.Time
}

// updateMode debounces the per-client carrier mode: leaving Hybrid (protecting a
// congested or DNS-dead client) takes effect within a tick, while returning to
// Hybrid waits for the improvement to hold, so a 1-100 Mbps swing switches fast
// without flapping.
func (st *capacityState) updateMode(now time.Time, target mailstream.CarrierMode) mailstream.CarrierMode {
	if target == st.mode {
		st.pendingSince = time.Time{}
		return st.mode
	}
	if target != st.pendingMode || st.pendingSince.IsZero() {
		st.pendingMode, st.pendingSince = target, now
		return st.mode
	}
	hold := 3 * time.Second
	if st.mode == mailstream.CarrierHybrid {
		hold = time.Second
	}
	if now.Sub(st.pendingSince) >= hold {
		st.mode, st.pendingSince = target, time.Time{}
	}
	return st.mode
}

// Uses a separate ticker from grant ACKs and storage maintenance. No resize
// call blocks the sampling loop. A failed trial is reverted to the last
// stable membership through the same authenticated transaction.
func (a *sessionAdmission) capacityTick(id string, s *mailstream.Session, mail mailstream.MailSnapshot, now time.Time, state *capacityState) (accountpolicy.Decision, bool) {
	if state.session != s {
		*state = capacityState{session: s}
	}
	select {
	case <-s.Done():
		return accountpolicy.Decision{Reason: "RETIRED"}, false
	default:
	}
	snap := s.Snapshot()
	local := state.observer.observe(now, mail, snap, 0, 0)
	report, valid := s.PeerCapacity(now)
	peer := accountpolicy.Observation{Demand: report.Demand, Progress: report.Progress, Healthy: report.Healthy, Congested: report.Congested, Fresh: valid && report.Fresh, Quiet: report.Quiet, Ready: report.Ready, Rate: report.Rate, Queue: report.Queue, Severe: report.Severe, BaselineSamples: report.BaselineSamples, QualityAtMS: report.QualityAtMS, AppRTT: report.AppRTT, CommandP95: report.CommandP95, PublicationP95: report.PublicationP95, ExcessMS: report.ExcessMS}
	if valid && state.epoch != report.Epoch {
		state.epoch = report.Epoch
		state.controller = accountpolicy.Controller{}
		state.observer = capacityObserver{}
		local = state.observer.observe(now, mail, snap, 0, 0)
		state.lastPeerSeq = 0
	}
	state.local, state.peer = local, peer
	state.peerSeq, state.peerValid = report.Sequence, valid
	state.peerAgeMS = -1
	if report.ReceivedAtMS > 0 {
		state.peerAgeMS = now.UnixMilli() - report.ReceivedAtMS
	}
	state.controller.RememberLocal(now, local)
	a.mu.Lock()
	defer a.mu.Unlock()
	grant := a.grants[id]
	if a.owners[id] == 0 || len(grant) < 2 || !mail.GrantNegotiated {
		return accountpolicy.Decision{Target: len(grant), Reason: "NOT_ADMITTED"}, false
	}
	pos := slices.Index(a.order, id)
	n := len(a.accounts)
	if scope, ok := a.scopes[id]; ok {
		n = len(scope)
	}
	base := accountpolicy.Baseline(n, max(pos, 0), a.ceilings[id])
	limit := n
	if a.ceilings[id] > 0 {
		limit = min(limit, a.ceilings[id])
	}
	// Never make another decision while membership is being negotiated. If a
	// proposed set has not committed in a bounded window, revert to the last
	// stable membership (the grant worker handles generation-safe cleanup).
	changing := mail.GrantChanging || mail.AllocatedAccounts != len(grant)
	var stable []string
	for _, l := range mail.Lines {
		if l.Allocated {
			stable = append(stable, l.Account)
		}
	}
	if !changing {
		for _, name := range grant {
			if !slices.Contains(stable, name) {
				changing = true
				break
			}
		}
	}
	if changing {
		if state.transitionAt.IsZero() {
			state.transitionAt = now
		}
		if now.Sub(state.transitionAt) > 25*time.Second && len(stable) >= 2 && len(stable) <= limit && !slices.Equal(stable, grant) {
			a.grants[id] = stable
			state.controller.Abort(now)
			state.transitionAt = now
			return accountpolicy.Decision{Target: len(stable), Reason: "PREPARE_TIMEOUT_ROLLBACK"}, true
		}
		return accountpolicy.Decision{Target: len(grant), Reason: "TRANSITION"}, false
	}
	state.transitionAt = time.Time{}
	// Baseline allocations may share authorized lanes, but borrowed extras are
	// exclusive and only drawn from usable standing readers. The server slot
	// admission already reserves the worst-case per-account physical roles.
	used := map[string]bool{}
	for user, g := range a.grants {
		if user != id {
			for _, name := range g {
				used[name] = true
			}
		}
	}
	inventory := map[string]mailstream.MailAccountSnapshot{}
	for _, l := range mail.Lines {
		inventory[l.Account] = l
	}
	spare := []string{}
	for _, name := range a.accounts {
		l, ok := inventory[name]
		if !ok || !a.eligible(id, name) || used[name] || slices.Contains(grant, name) || !l.Ready || l.Failure != "" || l.BulkBlocked || l.PeerStoragePressure || l.PeerUnavailable || l.BulkHeadroomBytes < storageGrantMinimumHeadroom {
			continue
		}
		spare = append(spare, name)
	}
	limit = min(limit, len(grant)+len(spare))
	state.baseline, state.ceiling, state.spareCount = base, limit, len(spare)
	var d accountpolicy.Decision
	if !valid || report.Sequence <= state.lastPeerSeq {
		d = state.controller.NoNewPeer(now, len(grant), limit, !valid, local)
	} else {
		state.lastPeerSeq = report.Sequence
		d = state.controller.Decide(now, len(grant), base, limit, local, peer, false)
	}
	if d.Target == len(grant) || d.Target < 2 {
		return d, false
	}
	next := slices.Clone(grant)
	if d.Target > len(next) {
		next = append(next, spare[:d.Target-len(next)]...)
	} else {
		next = next[:d.Target]
	}
	a.grants[id] = next
	state.transitionAt = now
	return d, true
}

func (a *sessionAdmission) controllerBaselines() {
	a.grants = accountpolicy.AdaptiveBaselinesForScope(a.accounts, a.order, a.grants, a.ceilings, a.scopes)
}

// Healthy available accounts follow configured order. Storage and health
// eligibility override it; unready but not failed accounts are fallback.
func initialGrantPreference(accounts []string, lines []mailstream.MailAccountSnapshot) []string {
	lookup := map[string]mailstream.MailAccountSnapshot{}
	for _, l := range lines {
		lookup[l.Account] = l
	}
	out := []string{}
	for _, ready := range []bool{true, false} {
		for _, id := range accounts {
			l, ok := lookup[id]
			if !ok || l.Ready != ready || l.Failure != "" || l.BulkBlocked || l.PeerStoragePressure || l.BulkHeadroomBytes < storageGrantMinimumHeadroom {
				continue
			}
			out = append(out, id)
		}
	}
	return out
}
