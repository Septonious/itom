package core

import (
	"bytes"
	"testing"
)

func TestFeedbackCompactRPCAndDatagramBudget(t *testing.T) {
	p := Profile{Domain: "t.atmosl.ink", ProtocolVersion: 4}
	limit := FeedbackRecordLimit(p)
	if limit < 32 || limit > MaxFeedbackRecord {
		t.Fatal("invalid record capacity", limit)
	}
	data := bytes.Repeat([]byte{7}, feedbackSessionBytes+limit)
	encoded := encodeRev4RPC(frame{Op: opFeedbackExchange, Data: data})
	if len(encoded) != len(data)+1 {
		t.Fatal("unexpected feedback RPC overhead")
	}
	decoded, err := decodeRev4RPC(encoded, 7, 9)
	if err != nil || decoded.Op != opFeedbackExchange || !bytes.Equal(decoded.Data, data) {
		t.Fatal("feedback decode", err)
	}
	q, err := capacityQuery(p, opFeedbackExchange, len(data))
	if err != nil {
		t.Fatal(err)
	}
	q.IsEdns0().SetUDPSize(512)
	r := capacityResponse(q, p, 1+MaxFeedbackRecord)
	qb, err := q.Pack()
	if err != nil {
		t.Fatal(err)
	}
	rb, err := r.Pack()
	if err != nil {
		t.Fatal(err)
	}
	if len(qb) > 512 || len(rb) > 512 {
		t.Fatal("feedback datagram too large", len(qb), len(rb))
	}
	qCharge := len(qb) + EmbeddedWireOverhead
	qps := EmbeddedQueryRate(qCharge, EmbeddedMaxResponseCharge)
	if qps <= 0 || qps*qCharge*8 > EmbeddedUploadBPS || qps*EmbeddedMaxResponseCharge*8 > EmbeddedDownloadBPS {
		t.Fatal("configured ceiling exceeds directional bandwidth limit", qps, qCharge)
	}
}
