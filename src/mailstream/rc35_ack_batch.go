package mailstream

import "time"

// Leave interactive receipts, fresh DNS feedback, and the 128-entry wire
// bound untouched. Under confirmed slow tagged service, reduce the number
// of bulk-only feedback publications before they enter the writer queues.
// No delay is introduced for a non-bulk first receipt; mixed batches still
// have the existing two-millisecond interactive deadline preemption.
func rc35ReceiptBatchDelay(o rc35ProviderObservation,now time.Time,normal time.Duration)time.Duration{
 if !o.tail(now){return normal}
 return max(normal,min(40*time.Millisecond,o.tagged/5))
}
