package mailstream

// Only receipt emission changes. The peer's authenticated control frame
// has already been applied before the receive loop enqueues its receipt.
// Never defer application DATA, OPEN, FIN, RESET, path probes, grant
// transactions, recovery handshakes or segment retirement.
func rc35BackgroundReceipt(kind byte) bool {
 if !rc35BackgroundReceiptsEnabled {return false}
 switch kind {
 case frameWindow,frameCapacityReport,frameAccountHealth,frameControlRead,frameControlCollected:
  return true
 default:
  return false
 }
}
