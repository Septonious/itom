package main

import (
	"github.com/emersion/go-imap/v2"
	"time"
)

// rc2HomeService is a hypothesis based on the 2026-11-28 paired RC2 trace.
// Observed APPEND/receipt telemetry is not an isolated provider service time.
// These values model part of it; they are not a cap on application goodput.
// The two endpoints have independent command sequences and independent wire RTT.
const rc2HomeService = "rc2-home-service-v1"

type appendTiming struct{ visibility, confirmation time.Duration }

func fieldAppendTiming(server, control bool, account string, ordinal uint64, lateVisibility bool) appendTiming {
	// Deterministic heterogeneous account offsets; no process-random seed.
	var hash uint64
	for _, c := range account {
		hash = hash*131 + uint64(c)
	}
	phase := (ordinal + hash%19) % 20
	var service int
	switch {
	case server && control:
		service = 43
	case server:
		service = 33
	case control:
		service = 47
	default:
		service = 43
	}
	service += int((ordinal+hash)%7) * 3
	// Independent tails, not a global pause or a target RTT imposed on the result.
	if phase == 0 {
		service += 95
	} else if phase == 1 {
		service += 48
	}
	total := time.Duration(service) * time.Millisecond
	// Exercise both possible visibility/confirmation orderings. Neither is
	// claimed to be the provider's undocumented implementation.
	if lateVisibility {
		return appendTiming{total, 0}
	}
	return appendTiming{total / 2, total - total/2}
}

// Delay once after the complete literal has arrived, before the memory backend
// commits it. Do not sleep per Read or before the literal transfer itself.
type delayedLiteral struct {
	imap.LiteralReader
	remaining int64
	delay     time.Duration
}

func (l *delayedLiteral) Read(p []byte) (int, error) {
	n, err := l.LiteralReader.Read(p)
	l.remaining -= int64(n)
	if l.remaining == 0 && l.delay > 0 {
		time.Sleep(l.delay)
		l.delay = 0
	}
	return n, err
}

// Independent selected-CONTROL command-tail stress, not a reconstruction of
// the real provider. Rare stalls are staggered by account and operation.
func fieldControlPollTail(account string, ordinal uint64) time.Duration {
	var hash uint64
	for _, c := range account {
		hash = hash*131 + uint64(c)
	}
	phase := (ordinal + hash%97) % 100
	if phase == 0 {
		return 200 * time.Millisecond
	}
	if phase%20 == 0 {
		return 60 * time.Millisecond
	}
	return 0
}
