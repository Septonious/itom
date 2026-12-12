package estimate

// SizeClass groups complete IMAP literals by length, not TCP segments or
// application payload bytes. Boundaries are diagnostic, not scheduling targets.
// The first boundary is the LITERAL- continuation threshold; the remaining
// coarse bins separate common message sizes including MIME header overhead.
type SizeClass uint8

const (
	SizeUnknown SizeClass = iota
	SizeLE4K
	SizeLE8K
	SizeLE24K
	SizeLE48K
	SizeLE96K
	SizeGT96K
	sizeClasses
)
const MaxLiteralBytes uint64 = 64 << 20

func ClassifyLiteral(n uint64) SizeClass {
	switch {
	case n == 0:
		return SizeUnknown
	case n <= 4<<10:
		return SizeLE4K
	case n <= 8<<10:
		return SizeLE8K
	case n <= 24<<10:
		return SizeLE24K
	case n <= 48<<10:
		return SizeLE48K
	case n <= 96<<10:
		return SizeLE96K
	default:
		return SizeGT96K
	}
}

// SizeMix counts messages by full literal size. It describes the observed
// workload, not the fraction of wire bytes. A zero total is unknown evidence.
type SizeMix [sizeClasses]uint64

// validLiteralTotals verifies a count and byte sum without multiplication
// overflow. Unknown-size completions have no known literal bytes.
func validLiteralTotals(count, bytes uint64, c SizeClass) bool {
	if c >= sizeClasses {
		return false
	}
	if c == SizeUnknown {
		return bytes == 0
	}
	if count == 0 {
		return bytes == 0
	}
	var lower, upper uint64
	switch c {
	case SizeLE4K:
		lower, upper = 1, 4<<10
	case SizeLE8K:
		lower, upper = (4<<10)+1, 8<<10
	case SizeLE24K:
		lower, upper = (8<<10)+1, 24<<10
	case SizeLE48K:
		lower, upper = (24<<10)+1, 48<<10
	case SizeLE96K:
		lower, upper = (48<<10)+1, 96<<10
	case SizeGT96K:
		lower, upper = (96<<10)+1, MaxLiteralBytes
	default:
		return false
	}
	q, r := bytes/count, bytes%count
	return q >= lower && (q < upper || q == upper && r == 0)
}
