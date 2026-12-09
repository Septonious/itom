//go:build !itom_rc35_bulk512

package mailstream

const (
 maxBulkMailPlain = maxMailPlain
 maxBulkMailPackets = 16
 segmentAppends = 128
 bulkProfilePrologue = ""
)
