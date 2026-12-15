//go:build itom_bulk256 && !itom_rc35_bulk512 && !itom_rc35_bulk1024

package mailstream

const (
	maxBulkMailPlain    = maxMailPlain
	maxBulkMailPackets  = 16
	segmentAppends      = 128
	bulkProfilePrologue = ""
)
