package mailstream

// Called with the account mutex held. This is an opportunistic admission
// predicate, not a reservation: the independent publisher still enforces
// the existing physical tag semaphore and mailbox budget. A queued or busy
// publisher falls back to the original bounded coalescing actor.
func feedbackSlotAvailable(a *mailAccountState) bool {
	return a.controlWriter != nil && cap(a.controlWriter.interactiveTags) >= 2 && len(a.controlWriter.interactiveTags) == 0 && len(a.interactive) == 0 && a.controlMessageReservationsLocked()+1 < uint64(controlMessageLimit)
}
