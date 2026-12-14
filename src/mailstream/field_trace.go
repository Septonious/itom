package mailstream

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sync/atomic"
	"time"
)

// Field telemetry is opt-in. Producers never wait for the consumer, do I/O,
// retain message bodies, or collect connection identifiers supplied by users.
// The single consumer writes bounded batches to the existing session trace.
type fieldCapture struct {
	start                    time.Time
	pair                     string
	slots                    map[string]int
	commands                 chan [9]int64
	probes                   chan FieldProbe
	commandDrops, probeDrops atomic.Uint64
	sampling                 atomic.Bool
	sequence                 uint64 // single consumer
}

type FieldProbe struct {
	AtUS                        int64
	Kind                        string
	Token                       uint64 `json:",omitempty"`
	Slot                        int    `json:",omitempty"`
	Reason                      string `json:",omitempty"`
	ElapsedUS                   int64  `json:",omitempty"`
	Interactive, Feedback, Tags int
	Eligible, Busy, Unready     uint32
}

type FieldDelivery struct {
	// Effective publication budget can be below the estimator allowance.
	PublicationBytes                                                     int
	GuardActivations, GuardRecoveries, CeilingRaises, CeilingCuts        uint64
	Pending, Flight, BulkFlight, Allowance                               int
	Delivered, Retransmits, PaceDeferrals                                uint64
	RateBPS, PaceBPS, BaseUS, BulkUS, ControlUS, ControlMinUS, HorizonUS int64
	SaturatedUS, RateCeilingBPS                                          int64
	Limited, Guard, ControlSlow                                          bool
}

// PeakUnion includes preparations between samples, even if they rolled back.
// Standing server discovery readers are outside this per-user grant.
type FieldGrant struct {
	Ceiling, Committed, Union, PeakUnion int
}

type FieldWindow struct {
	Grant                    *FieldGrant `json:",omitempty"`
	Pair                     string
	Sequence                 uint64
	ElapsedUS, WallUS        int64
	CommandDrops, ProbeDrops uint64
	Delivery                 *FieldDelivery `json:",omitempty"`
	Commands                 [][9]int64     `json:",omitempty"`
	Probes                   []FieldProbe   `json:",omitempty"`
}

// Pair is a non-reusable join key for the two archives. No session ID or
// account string is exported. Sort on both sides before assigning ordinals.
func (s *Session) EnableFieldTrace() {
	l, ok := s.link.(*IMAPLink)
	if !ok || s.cipher == nil || s.cipher.id == (SessionID{}) {
		return
	}
	sum := sha256.Sum256(append([]byte("ITOM-field-v1/"), s.cipher.id[:]...))
	f := &fieldCapture{start: time.Now(), pair: hex.EncodeToString(sum[:12]), slots: make(map[string]int, len(l.accounts)),
		commands: make(chan [9]int64, 1024), probes: make(chan FieldProbe, 128)}
	names := make([]string, len(l.accounts))
	for i, a := range l.accounts {
		names[i] = a.config.ID
	}
	slices.Sort(names)
	for i, name := range names {
		f.slots[name] = i + 1
	}
	if s.field.CompareAndSwap(nil, f) {
		l.field.Store(f)
	}
}

func (s *Session) DisableFieldTrace() {
	if f := s.field.Swap(nil); f != nil {
		s.link.(*IMAPLink).field.CompareAndSwap(f, nil)
	}
}

// SampleFieldTrace never blocks a publisher to obtain a sample. An omitted
// delivery snapshot means lock contention, never a zero-byte window.
func (s *Session) SampleFieldTrace() *FieldWindow {
	f := s.field.Load()
	if f == nil || !f.sampling.CompareAndSwap(false, true) {
		return nil
	}
	defer f.sampling.Store(false)
	now := time.Now()
	f.sequence++
	w := &FieldWindow{Pair: f.pair, Sequence: f.sequence, ElapsedUS: now.Sub(f.start).Microseconds(), WallUS: now.UnixMicro(),
		CommandDrops: f.commandDrops.Load(), ProbeDrops: f.probeDrops.Load()}
	if l, ok := s.link.(*IMAPLink); ok && l.mu.TryLock() {
		if l.grantSession == s.cipher.id && len(l.stableGrant) != 0 {
			w.Grant = &FieldGrant{int(l.accountCeiling.Load()), len(l.stableGrant), len(l.grant), l.peakGrantUnion}
		}
		l.mu.Unlock()
	}
	if s.mu.TryLock() {
		d := &s.delivery
		w.Delivery = &FieldDelivery{
			PublicationBytes: d.publicationAllowanceAt(now),
			GuardActivations: d.relativeGuardActivations, GuardRecoveries: d.queueGuardRecoveries,
			CeilingRaises: d.homeProbe.raises, CeilingCuts: d.homeProbe.cuts,
			Pending: s.pendingBytes, Flight: d.flight, BulkFlight: d.bulkFlight, Allowance: d.allowanceAt(now),
			Delivered: d.totalDelivered, Retransmits: s.retransmissions, PaceDeferrals: d.pacer.deferrals,
			RateBPS: int64(d.rate), PaceBPS: int64(d.pacingRate(now)), BaseUS: d.base.Microseconds(), BulkUS: d.bulkRTT.Microseconds(),
			ControlUS: d.controlRTT.Microseconds(), ControlMinUS: d.controlBase.Microseconds(), HorizonUS: d.horizon.Microseconds(),
			SaturatedUS: d.saturatedBase.Microseconds(), RateCeilingBPS: int64(d.homeProbe.ceiling),
			Limited: d.limited, Guard: now.Before(d.queueGuardUntil), ControlSlow: now.Before(d.controlSlowUntil)}
		s.mu.Unlock()
	}
	w.Commands = make([][9]int64, min(512, len(f.commands)))
	for i := range w.Commands {
		w.Commands[i] = <-f.commands
	}
	w.Probes = make([]FieldProbe, len(f.probes))
	for i := range w.Probes {
		w.Probes[i] = <-f.probes
	}
	return w
}

func (f *fieldCapture) probe(at time.Time, account string, e FieldProbe) {
	if f == nil || at.Before(f.start) {
		return
	}
	e.AtUS = at.Sub(f.start).Microseconds()
	e.Slot = f.slots[account]
	select {
	case f.probes <- e:
	default:
		f.probeDrops.Add(1)
	}
}

const (
	commandControlFetch = 1 + iota
	commandDataFetch
	commandControlAppend
	commandDataAppend
	commandDataAudit
	commandIdleWake
	commandIdleTimer
)

// Each tuple contains start offset, duration, account ordinal, operation,
// messages, MIME bytes, first row or APPEND submission time, socket ID,
// and lead packet queue age at APPEND start (-1 when unavailable).
// All times use the same local monotonic clock in microseconds.
type fieldCommand struct {
	capture                                      *fieldCapture
	start                                        time.Time
	slot, op, socket, first, count, size, queued int64
}

func (a *mailAccountState) fieldCommand(p *mailPipe, op int64, start time.Time) fieldCommand {
	if a == nil || a.link == nil {
		return fieldCommand{}
	}
	f := a.link.field.Load()
	if f == nil {
		return fieldCommand{}
	}
	if start.IsZero() {
		start = time.Now()
	}
	if start.Before(f.start) {
		return fieldCommand{}
	}
	return fieldCommand{capture: f, start: start, slot: int64(f.slots[a.config.ID]), op: op, socket: int64(p.path.ID)}
}

func (c *fieldCommand) row() {
	if c.capture == nil {
		return
	}
	if c.count == 0 {
		c.first = time.Since(c.start).Microseconds()
	}
	c.count++
}

func (c *fieldCommand) finish(err error) {
	if c.capture == nil {
		return
	}
	count := c.count
	if err != nil {
		count = -1
	}
	v := [9]int64{c.start.Sub(c.capture.start).Microseconds(), time.Since(c.start).Microseconds(), c.slot, c.op, count, c.size, c.first, c.socket, c.queued}
	select {
	case c.capture.commands <- v:
	default:
		c.capture.commandDrops.Add(1)
	}
}

func (a *mailAccountState) fieldAppend(p *mailPipe, control bool, start, queued time.Time, n int) fieldCommand {
	op := commandDataAppend
	if control {
		op = commandControlAppend
	}
	c := a.fieldCommand(p, int64(op), start)
	c.size = int64(n)
	c.queued = -1
	if c.capture != nil && !queued.Before(c.capture.start) && !queued.After(start) {
		c.queued = start.Sub(queued).Microseconds()
	}
	return c
}

func (r pathEchoRequest) observe(kind, account, reason string) {
	if r.capture == nil {
		return
	}
	at := time.Now()
	if kind == "received" {
		at = r.received
	}
	r.capture.probe(at, account, FieldProbe{Kind: kind, Token: r.token, Reason: reason, ElapsedUS: at.Sub(r.received).Microseconds()})
}
