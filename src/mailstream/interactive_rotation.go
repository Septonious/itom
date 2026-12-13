package mailstream

import (
	"cmp"
	"slices"
	"time"
)

// Reserve a unique ticket under the link lock, independently of receipt
// bursts. Resolve it against this packet's grant snapshot outside the lock.
// Walking every configured mailbox would give the writer after a gap all
// the standby turns. This is only a starting position for unmeasured paths
// and ties. Actual writer capacity and all exclusions are still rechecked.
func (l *IMAPLink) interactiveStart(turn uint64, allowed [20]bool, exclude *mailAccountState) int {
	var active [20]uint8
	count := 0
	for i, a := range l.accounts {
		if allowed[i] && a != exclude && !a.scaleBlocked.Load() {
			active[count] = uint8(i)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return int(active[turn%uint64(count)])
}

// Bucket costs before sorting. Equal-cost writers retain their rotating
// position. The caller owns both small buffers for this admission attempt.
func rankInteractive(routes []interactiveRoute, quantum time.Duration, ranked *[20]int) []int {
	for i := range routes {
		routes[i].cost /= quantum
	}
	slices.SortStableFunc(routes, func(a, b interactiveRoute) int { return cmp.Compare(a.cost, b.cost) })
	for i, r := range routes {
		ranked[i] = r.index
	}
	return ranked[:len(routes)]
}
