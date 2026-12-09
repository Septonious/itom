//go:build itom_rc35_bulk512 && !itom_rc35_bulk1024

package mailstream

// Fresh, matched fixture peers only. The handshake suffix rejects mixed
// container/segment geometries. Do not deploy on existing durable mailboxes.
const (
 maxBulkMailPlain = 512 << 10
 maxBulkMailPackets = 64
 segmentAppends = 64
 bulkProfilePrologue = "bulk512-segment64\x00"
)
