//go:build !itom_bulk256 && !itom_rc35_bulk1024

package mailstream

// Both endpoints authenticate the DATA geometry before any publication.
// Keep the 32 MiB segment bound. Each session starts with fresh DATA
// folders. The CONTROL geometry and historical inventory rules stay fixed.
const (
	maxBulkMailPlain    = 512 << 10
	maxBulkMailPackets  = 64
	segmentAppends      = 64
	bulkProfilePrologue = "bulk512-segment64\x00"
)
