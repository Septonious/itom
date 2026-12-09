//go:build itom_rc35_bulk1024 && !itom_rc35_bulk512

package mailstream

// Fresh matched fixture peers only. Keep the nominal 32 MiB plaintext
// segment ceiling and independent control encoder/decoder bounds.
const (
 maxBulkMailPlain = 1024 << 10
 maxBulkMailPackets = 128
 segmentAppends = 32
 bulkProfilePrologue = "bulk1024-segment32\x00"
)
