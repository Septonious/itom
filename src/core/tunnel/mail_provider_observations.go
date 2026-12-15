package tunnel

import "itom.local/mailstream"

// MailProviderCaseObservation brackets one case with passive client-side
// samples. Deltas can contain background mail work or completion of work
// started in a previous case. They cannot attribute a command to an echo.
type MailProviderCaseObservation struct {
	DataAppendsDelta             uint64 `json:"provider_data_appends_delta"`
	ControlAppendsDelta          uint64 `json:"provider_control_appends_delta"`
	DataMIMEBytesDelta           uint64 `json:"provider_data_mime_bytes_delta"`
	ControlMIMEBytesDelta        uint64 `json:"provider_control_mime_bytes_delta"`
	WriterReconnectsDelta        uint64 `json:"provider_writer_reconnects_delta"`
	ControlReconnectsDelta       uint64 `json:"provider_control_reconnects_delta"`
	GuardActivationsDelta        uint64 `json:"provider_guard_activations_delta"`
	GuardRecoveriesDelta         uint64 `json:"provider_guard_recoveries_delta"`
	DeliveryEpochResetsDelta     uint64 `json:"provider_delivery_epoch_resets_delta"`
	CounterResets                int    `json:"provider_counter_resets"`
	ReadyAccountsStart           int    `json:"provider_ready_accounts_start"`
	ReadyAccountsEnd             int    `json:"provider_ready_accounts_end"`
	BackpressuredAccountsStart   int    `json:"provider_backpressured_accounts_start"`
	BackpressuredAccountsEnd     int    `json:"provider_backpressured_accounts_end"`
	StoragePressureAccountsStart int    `json:"provider_storage_pressure_accounts_start"`
	StoragePressureAccountsEnd   int    `json:"provider_storage_pressure_accounts_end"`
}

func observeMailProviderCase(before, after mailstream.MailSnapshot, sessionBefore, sessionAfter mailstream.Snapshot) (observation MailProviderCaseObservation) {
	observation.ReadyAccountsStart, observation.ReadyAccountsEnd = before.Ready, after.Ready
	observation.BackpressuredAccountsStart, observation.StoragePressureAccountsStart = mailProviderPressure(before.Lines)
	observation.BackpressuredAccountsEnd, observation.StoragePressureAccountsEnd = mailProviderPressure(after.Lines)
	delta := func(start, end uint64) uint64 {
		if end < start {
			observation.CounterResets++
			return 0
		}
		return end - start
	}
	previous := make(map[string]mailstream.MailAccountSnapshot, len(before.Lines))
	for _, line := range before.Lines {
		previous[line.Account] = line
	}
	for _, line := range after.Lines {
		prior, ok := previous[line.Account]
		if !ok {
			continue
		}
		observation.DataAppendsDelta += delta(prior.DataAppended, line.DataAppended)
		observation.ControlAppendsDelta += delta(prior.ControlAppended, line.ControlAppended)
		observation.DataMIMEBytesDelta += delta(prior.DataMIMEBytes, line.DataMIMEBytes)
		observation.ControlMIMEBytesDelta += delta(prior.ControlMIMEBytes, line.ControlMIMEBytes)
		observation.WriterReconnectsDelta += delta(prior.WriterReconnects, line.WriterReconnects)
		observation.ControlReconnectsDelta += delta(prior.ControlReconnects, line.ControlReconnects)
	}
	observation.GuardActivationsDelta = delta(sessionBefore.RelativeQueueGuardActivations, sessionAfter.RelativeQueueGuardActivations)
	observation.GuardRecoveriesDelta = delta(sessionBefore.RelativeQueueGuardRecoveries, sessionAfter.RelativeQueueGuardRecoveries)
	observation.DeliveryEpochResetsDelta = delta(sessionBefore.BulkDeliveryEpochResets, sessionAfter.BulkDeliveryEpochResets)
	return observation
}

func mailProviderPressure(lines []mailstream.MailAccountSnapshot) (backpressured, storagePressure int) {
	for _, line := range lines {
		if line.ControlBackpressure {
			backpressured++
		}
		if line.StoragePressure || line.PeerStoragePressure {
			storagePressure++
		}
	}
	return backpressured, storagePressure
}
