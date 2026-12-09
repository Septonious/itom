package mailstream

// Only an entirely urgent, non-bulk, non-background receipt batch can
// bypass feedback admission. Mixed batches retain the bounded feedback
// queue. No additional copy, receipt identity, or capacity is introduced.
type rc35ReceiptClass struct {
 urgent, other bool
}

func (c *rc35ReceiptClass) add(r receiptRequest) {
 if r.bulk || r.background {
  c.other = true
 } else {
  c.urgent = true
 }
}

func (c rc35ReceiptClass) urgentOnly() bool {
 return c.urgent && !c.other
}
