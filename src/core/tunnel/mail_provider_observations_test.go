package tunnel

import (
	"encoding/json"
	"strings"
	"testing"

	"itom.local/mailstream"
)

func TestMailProviderCaseObservesDeltasAndCounterResets(t *testing.T) {
	before := mailstream.MailSnapshot{Ready: 2, Lines: []mailstream.MailAccountSnapshot{
		{Account: "private-one", DataAppended: 8, ControlAppended: 10, DataMIMEBytes: 800, ControlMIMEBytes: 900, ControlBackpressure: true},
		{Account: "private-two", DataAppended: 5, WriterReconnects: 2, ControlReconnects: 1, PeerStoragePressure: true},
	}}
	after := mailstream.MailSnapshot{Ready: 1, Lines: []mailstream.MailAccountSnapshot{
		{Account: "private-two", DataAppended: 1, WriterReconnects: 3, ControlReconnects: 3},
		{Account: "private-one", DataAppended: 11, ControlAppended: 16, DataMIMEBytes: 1600, ControlMIMEBytes: 1200, ControlBackpressure: true, StoragePressure: true},
		{Account: "private-new", DataAppended: 100, ControlBackpressure: true},
	}}
	sessionBefore := mailstream.Snapshot{RelativeQueueGuardActivations: 4, RelativeQueueGuardRecoveries: 3, BulkDeliveryEpochResets: 1}
	sessionAfter := mailstream.Snapshot{RelativeQueueGuardActivations: 6, RelativeQueueGuardRecoveries: 0, BulkDeliveryEpochResets: 2}
	obs := observeMailProviderCase(before, after, sessionBefore, sessionAfter)
	want := MailProviderCaseObservation{
		DataAppendsDelta: 3, ControlAppendsDelta: 6, DataMIMEBytesDelta: 800, ControlMIMEBytesDelta: 300,
		WriterReconnectsDelta: 1, ControlReconnectsDelta: 2, GuardActivationsDelta: 2, DeliveryEpochResetsDelta: 1,
		CounterResets: 2, ReadyAccountsStart: 2, ReadyAccountsEnd: 1, BackpressuredAccountsStart: 1, BackpressuredAccountsEnd: 2,
		StoragePressureAccountsStart: 1, StoragePressureAccountsEnd: 1,
	}
	if obs != want {
		t.Fatalf("observed %+v, want %+v", obs, want)
	}
	encoded, err := json.Marshal(MailProviderTestCase{MailProviderCaseObservation: obs})
	if err != nil || strings.Contains(string(encoded), "private-") || !strings.Contains(string(encoded), `"provider_data_appends_delta":3`) {
		t.Fatalf("case observations are not safe numeric output: %s (%v)", encoded, err)
	}
}
