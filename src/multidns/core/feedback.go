package core

import (
	"context"
	"fmt"
	"net"
)

const opFeedbackExchange byte = 10
const MaxFeedbackRecord = 96
const feedbackSessionBytes = 17 // session ID plus a bounded confirmation-lease hint

// FeedbackRecordLimit derives the maximum single record from the configured
// DNS name and the unchanged Rev4 authenticated envelope. No fragmentation.
func FeedbackRecordLimit(p Profile) int {
	lo, hi := 0, MaxFeedbackRecord
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if _, err := capacityQuery(p, opFeedbackExchange, feedbackSessionBytes+mid); err == nil {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// ExchangeFeedback performs one best-effort, authenticated exchange. No
// secondary reliable stream, retry loop or independent logical delivery state.
func (c *Client) ExchangeFeedback(ctx context.Context, session [16]byte, lease byte, record []byte) ([]byte, error) {
	if c.Profile.ProtocolVersion != 4 || !c.Profile.Embedded || c.Profile.EmbeddedWireQPS <= 0 ||
		session == ([16]byte{}) || lease > 24 || lease > 0 && lease < 12 || len(record) > c.feedbackRecordLimit {
		return nil, fmt.Errorf("invalid feedback exchange")
	}
	data := append(append(append([]byte(nil), session[:]...), lease), record...)
	answer, err := c.race(ctx, frame{Op: opFeedbackExchange, Data: data}, c.chooseGroup(0, false, opFeedbackExchange))
	if err != nil {
		return nil, err
	}
	if len(answer.Data) == 0 || answer.Data[0] != statusOK || len(answer.Data)-1 > MaxFeedbackRecord {
		return nil, fmt.Errorf("feedback exchange rejected")
	}
	return append([]byte(nil), answer.Data[1:]...), nil
}

// Only the authenticated UID-scoped record service is exposed. Ordinary
// TCP/UDP stream opens are rejected rather than sent to a generic proxy.
func NewRestrictedFeedbackServer(domain, usersJSON string, exchange func(uint32, []byte) ([]byte, error)) (*Server, error) {
	if exchange == nil {
		return nil, fmt.Errorf("feedback handler required")
	}
	s, err := NewRestrictedServer(domain, usersJSON, func(uint32, string, string) (net.Conn, error) { return nil, net.ErrClosed })
	if err == nil {
		s.feedbackExchange = exchange
	}
	return s, err
}
