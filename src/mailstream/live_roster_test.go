package mailstream

import (
	"errors"
	"testing"

	"itom.local/mailstream/v160"
)

func TestLiveRosterAckFollowsGrantPublication(t *testing.T) {
	roster := &liveRoster{epoch: 1, pending: "a09"}
	server := &Session{server: true}
	carrier := &compactSessionIO{grant: map[string]bool{}}
	ack := v160.Frame{Kind: v160.GrantAck, Offset: 1}
	if err := roster.receive(server, carrier, ack); !errors.Is(err, v160.ErrProtocol) || roster.pending != "a09" {
		t.Fatalf("reservation released before login: %v", err)
	}
	carrier.grant["a09"] = true
	roster.offer = true
	if err := roster.receive(server, carrier, ack); !errors.Is(err, v160.ErrProtocol) || roster.pending != "a09" {
		t.Fatalf("reservation released before offer: %v", err)
	}
	roster.offer = false
	carrier.lanes = []compactIOLane{{standby: true, writer: &compactMailbox{id: "a09"}}}
	if err := roster.receive(server, carrier, ack); err != nil || carrier.lanes[0].standby || roster.pending != "" || roster.trace.AcksReceived != 1 {
		t.Fatalf("published grant did not become writable: %v", err)
	}
}
