package mailstream

import (
	"context"
	"errors"
	"sync"
	"time"
)

// AuxiliaryClass is local scheduling metadata, never part of the authenticated
// ITOM wire packet. The Session remains the sole sequence and credit owner.
type AuxiliaryClass uint8

const (
	AuxiliaryFeedback AuxiliaryClass = iota
	AuxiliaryInteractive
	AuxiliaryBulk
)

// CarrierMode is the server's per-client routing decision for this generation.
// Hybrid is the healthy default (mail primary, DNS fast-path + feedback).
// DNSOnly promotes DNS to primary for application DATA while the client's mail
// path is congested but its DNS lane is healthy; mail stays as fallback.
// IMAPOnly forbids DATA on DNS when the client's DNS lane is not trustworthy.
// The Session owns the switch; sendHybrid only reads it.
type CarrierMode uint8

const (
	CarrierHybrid CarrierMode = iota
	CarrierIMAPOnly
	CarrierDNSOnly
)

// AuxiliaryStatus contains only non-secret local carrier observations.
type ResolverDiagnostic struct {
 Endpoint string `json:"endpoint"`
 Healthy bool `json:"healthy"`
 RTTMS float64 `json:"rtt_ms"`
 MinRTTMS float64 `json:"min_rtt_ms"`
 VarianceMS float64 `json:"variance_ms"`
 LossPercent float64 `json:"loss_percent"`
 Transport string `json:"transport"`
 Queries uint64 `json:"queries"`
 Replies uint64 `json:"replies"`
 Timeouts uint64 `json:"timeouts"`
 Errors uint64 `json:"errors"`
 InFlight int `json:"in_flight"`
 Queued int `json:"queued"`
 Capacity int `json:"capacity"`
 CheckedAtMS int64 `json:"checked_at_ms"`
 QueryRate float64 `json:"query_rate"`
 ReplyRate float64 `json:"reply_rate"`
}
type AuxiliaryStatus struct {
 Resolvers []ResolverDiagnostic `json:"resolvers,omitempty"`
 WireUploadBPS int64 `json:"wire_upload_bps"`
 WireDownloadBPS int64 `json:"wire_download_bps"`
 ActualWireQPS float64 `json:"actual_wire_qps"`
 RateSampledAtMS int64 `json:"rate_sampled_at_ms"`
	FeedbackAdmissible bool `json:"feedback_admissible"`
	LastExchangeError string `json:"last_exchange_error,omitempty"`
	WireTxBytes uint64 `json:"wire_tx_bytes"`
	WireRxBytes uint64 `json:"wire_rx_bytes"`
	FeedbackCopies DNSFeedbackStats `json:"feedback_copies"`
	Mode string `json:"mode,omitempty"`
	ProbeRTTMillis int64 `json:"probe_rtt_ms,omitempty"`
	ProbeSampledAtMS int64 `json:"probe_sampled_at_ms,omitempty"`
	ProbeSamples uint64 `json:"probe_samples,omitempty"`
	ProbeFailures uint64 `json:"probe_failures,omitempty"`
	WireAttempts uint64 `json:"wire_attempts"`
	WireQPSLimit int `json:"wire_qps_limit"`
	AuthControlRTTMS int64 `json:"auth_control_rtt_ms"`
	AuthReadRTTMS int64 `json:"auth_read_rtt_ms"`
	LocalPacingCancels uint64 `json:"local_pacing_cancels"`
	AuthenticatedAgeMS int64 `json:"authenticated_age_ms"`
	LastSocketError string `json:"last_socket_error,omitempty"`
	PreviousGeneration *AuxiliaryGenerationSummary `json:"previous_generation,omitempty"`
	EngineGeneration int `json:"engine_generation"`
	FailureReason string `json:"failure_reason,omitempty"`
	WireQueries uint64 `json:"wire_queries"`
	WireReplies uint64 `json:"wire_replies"`
	Timeouts uint64 `json:"timeouts"`
	DNSErrors uint64 `json:"dns_errors"`
	InvalidReplies uint64 `json:"invalid_replies"`
	SocketErrors uint64 `json:"socket_errors"`
	Retries uint64 `json:"retries"`
	ProbeFloorMillis int64 `json:"probe_floor_ms"`
	ReadRTTMillis int64 `json:"read_rtt_ms"`
	FeedbackLanesOpen int `json:"feedback_lanes_open"`
	InteractiveLanesOpen int `json:"interactive_lanes_open"`
	BulkLanesOpen int `json:"bulk_lanes_open"`
	Configured             bool   `json:"configured"`
	State                  string `json:"state"` // off, connecting, ready, degraded, failed
	Healthy                int    `json:"healthy"`
	Total                  int    `json:"total"`
	RTTMillis              int64  `json:"rtt_ms"`
	CapacityBPS            int64  `json:"capacity_bps"`
	FeedbackQueued         int    `json:"feedback_queued"`
	DataQueued             int    `json:"data_queued"`
	RXCapacityBPS          int64  `json:"rx_capacity_bps,omitempty"`
	FeedbackNowBPS         int64  `json:"feedback_now_bps"`
	FeedbackMeanBPS        int64  `json:"feedback_mean_5s_bps"`
	TotalLimitBPS          int64  `json:"total_limit_bps"`
	FeedbackReserveBPS     int64  `json:"feedback_reserve_bps"`
	DataLimitBPS           int64  `json:"data_limit_bps"`
	FeedbackOfferedBytes   uint64 `json:"feedback_offered_bytes"`
	FeedbackScheduledBytes uint64 `json:"feedback_scheduled_bytes"`
	DataScheduledBytes     uint64 `json:"data_scheduled_bytes"`
	DataBudgetRefusals     uint64 `json:"data_budget_refusals"`
}

// Auxiliary owns physical packet publication only. TrySend must be bounded and
// nonblocking; success means admitted, not acknowledged by the ITOM receiver.
// A failed publication is retried by Session with the original ciphertext.
type Auxiliary interface {
	TrySend(context.Context, []byte, AuxiliaryClass) error
	Receive() <-chan []byte
	Status() AuxiliaryStatus
	Close() error
}

// auxBinding belongs to the standing IMAP link. A carrier replacement is
// independent of the mailbox's physical generation. Never close the merged
// inbound queue from an auxiliary worker.
type auxBinding struct {
	mu      sync.RWMutex
	carrier Auxiliary
}

func (b *auxBinding) get() Auxiliary {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.carrier
}

func (l *IMAPLink) AuxiliaryStatus() AuxiliaryStatus {
	if a := l.auxiliary.get(); a != nil {
		return a.Status()
	}
	return AuxiliaryStatus{State: "off"}
}

// SetAuxiliary installs a single standing carrier before session startup. Its
// receive stream joins the existing authenticated dispatch; a DNS outage does
// not close the IMAP channel. The caller retains no ownership after success.
func (l *IMAPLink) SetAuxiliary(a Auxiliary) error {
	if a == nil {
		return ErrProtocol
	}
	l.auxiliary.mu.Lock()
	defer l.auxiliary.mu.Unlock()
	if l.ctx.Err() != nil || l.auxiliary.carrier != nil {
		return ErrClosed
	}
	l.auxiliary.carrier = a
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		for {
			select {
			case <-l.ctx.Done():
				return
			case wire, ok := <-a.Receive():
				if !ok {
					return
				}
				// No call to note/ConfirmPeer: DNS is never a physical IMAP proof.
				select {
				case l.incoming <- wire:
				case <-l.ctx.Done():
					return
				}
			}
		}
	}()
	return nil
}

func (l *IMAPLink) closeAuxiliary() {
	l.auxiliary.mu.Lock()
	a := l.auxiliary.carrier
	l.auxiliary.carrier = nil
	l.auxiliary.mu.Unlock()
	if a != nil {
		_ = a.Close()
	}
}

func (l *IMAPLink) tryAuxiliary(ctx context.Context, wire []byte, class AuxiliaryClass) error {
	a := l.auxiliary.get()
	if a == nil {
		return ErrCapacity
	}
	return a.TrySend(ctx, wire, class)
}

func (l *IMAPLink) auxConfigured() bool { return l.auxiliary.get() != nil }

// DeriveCarrierMode is the server's per-client decision. dns is the server's view
// of that client's DNS lane, fed by the client's own capacity reports, so the
// two endpoints judge health from the same evidence. A DNS lane that is not
// ready (lost quorum, no capacity, or stale because the report rides the DNS
// lane itself) forces IMAP-only; a mail path pinned at the congested floor with
// a healthy DNS lane promotes DNS to primary; otherwise hybrid.
func DeriveCarrierMode(atFloor bool, dns AuxiliaryStatus) CarrierMode {
	if dns.State != "ready" || dns.Total < 1 || dns.Healthy < (dns.Total+1)/2 || dns.CapacityBPS <= 0 {
		return CarrierIMAPOnly
	}
	if atFloor {
		return CarrierDNSOnly
	}
	return CarrierHybrid
}

// SetCarrierMode records the server's routing decision for this client. It is
// advisory to sendHybrid and never changes the authenticated session; mail
// remains the fallback in every mode.
func (l *IMAPLink) SetCarrierMode(m CarrierMode) { l.carrierMode.Store(uint32(m)) }

// CarrierMode reports the mode sendHybrid is currently routing by.
func (l *IMAPLink) CarrierMode() CarrierMode { return CarrierMode(l.carrierMode.Load()) }

// These frames are bound to physical IMAP measurements or authenticated
// account/storage negotiation. Keep them on their existing dedicated path.
func auxiliaryEligible(kind byte) bool {
	switch kind {
	case frameData, frameOpen, frameOpenOK, frameWindow, frameReceipt, frameReset, frameFIN, framePing, framePong:
		return true
	default:
		return false
	}
}

// Combine two queue admissions without making one carrier's failure fatal to
// the other. If both are temporarily unavailable, retain Session ownership.
func carrierResult(ctx context.Context, mailErr, dnsErr error) error {
	if mailErr == nil || dnsErr == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrCapacity
}

// sendHybrid makes feedback redundant by default. A fresh interactive DATA or application echo
// packet uses DNS only if its bounded admission succeeds. A retry or rejected
// DNS admission falls back immediately to IMAP. Bulk remains IMAP-first; if
// mail has no route, a healthy DNS carrier may carry it without opening a
// second application connection.
func (l *IMAPLink) sendHybrid(ctx context.Context, wire []byte, kind byte, priority, first bool, mail func() error) error {
	mode := CarrierMode(l.carrierMode.Load())
	if mode == CarrierIMAPOnly || !l.auxConfigured() || !auxiliaryEligible(kind) {
		return mail()
	}
	// Application echo follows the same admitted interactive route as DATA.
	// Physical account PING/PONG are deliberately not eligible.
	if kind != frameData && kind != framePing && kind != framePong {
		dnsErr := l.tryAuxiliary(ctx, wire, AuxiliaryFeedback)
		return carrierResult(ctx, mail(), dnsErr)
	}
	// DNSOnly promotes every DATA packet to the DNS lane first; hybrid keeps mail
	// primary and only fast-paths an interactive first packet. Mail is the
	// fallback in both: a failed DNS admission never strands the packet.
	if mode == CarrierDNSOnly || (priority && first) {
		class := AuxiliaryInteractive
		if mode == CarrierDNSOnly && !priority {
			class = AuxiliaryBulk
		}
		if e := l.tryAuxiliary(ctx, wire, class); e == nil {
			return nil
		}
		if mode == CarrierDNSOnly {
			return mail()
		}
	}
	mailErr := mail()
	if mailErr == nil {
		return nil
	}
	// Never divert bulk solely because the mail writer is momentarily full.
	// Reserve DNS for fast data and feedback until there is no verified mail route.
	if !priority && !errors.Is(mailErr, ErrClosed) && l.verifiedMailAvailable() {
		return mailErr
	}
	class := AuxiliaryBulk
	if priority {
		class = AuxiliaryInteractive
	}
	return carrierResult(ctx, mailErr, l.tryAuxiliary(ctx, wire, class))
}

func (l *IMAPLink) verifiedMailAvailable() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, a := range l.accounts {
		if !a.mu.TryLock() {
			continue
		}
		ok := a.ready && !a.failed && a.id == l.attached && l.attached != (SessionID{}) && (!l.adaptiveAccounts.Load() || l.peers[a.config.ID])
		a.mu.Unlock()
		if ok {
			return true
		}
	}
	return false
}

// DNS-only bootstrap uses the same opaque packet service, without touching
// IMAP physical storage or account admission. Session owns all logical state.
type AuxiliaryLink struct{ Carrier Auxiliary }

func (l *AuxiliaryLink) Send(ctx context.Context, wire []byte, priority bool) error {
	class := AuxiliaryBulk
	if priority {
		class = AuxiliaryFeedback
	}
	return l.Carrier.TrySend(ctx, wire, class)
}
func (l *AuxiliaryLink) SendFeedback(ctx context.Context, wire []byte) error {
	return l.Carrier.TrySend(ctx, wire, AuxiliaryFeedback)
}
func (l *AuxiliaryLink) Receive() <-chan []byte { return l.Carrier.Receive() }
func (l *AuxiliaryLink) Attach(ctx context.Context, id SessionID) error {
	if id == (SessionID{}) {
		return ErrProtocol
	}
	return ctx.Err()
}
func (l *AuxiliaryLink) Close() error { return l.Carrier.Close() }

// Receipt retries use the original RTO; auxiliary data is deliberately not
// treated as a physical IMAP congestion measurement.
const auxiliaryRetryFloor = 150 * time.Millisecond

type AuxiliaryGenerationSummary struct {
	Generation int `json:"generation"`
	FailureReason string `json:"failure_reason,omitempty"`
	WireAttempts uint64 `json:"wire_attempts"`
	WireQueries uint64 `json:"wire_queries"`
	WireReplies uint64 `json:"wire_replies"`
	Timeouts uint64 `json:"timeouts"`
	SocketErrors uint64 `json:"socket_errors"`
	InvalidReplies uint64 `json:"invalid_replies"`
	LastSocketError string `json:"last_socket_error,omitempty"`
}
