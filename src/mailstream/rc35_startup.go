package mailstream

import "time"

// A small cold-start allowance for independently observed slow tagged service.
// It is not a remembered capacity estimate: start with at most half an envelope
// per measured ready account, capped at 2 MiB. No pacing rate is seeded. The
// usual receipt-funded growth, physical queues, grant and stall guards remain.
func (c *rc35DeliveryController) initialWindow(now time.Time) int {
 if !rc35StartupEnabled || c.draining || c.providerCap(now)==0 {
  return initialDeliveryWindow
 }
 return max(initialDeliveryWindow,min(maxPendingBytes,2<<20,c.provider.accounts*maxBulkMailPlain/2))
}
