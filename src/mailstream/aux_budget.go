package mailstream

import "time"

const (
	auxBudgetInterval    = 250 * time.Millisecond
	auxBudgetBuckets     = 20
	auxFeedbackMarginBPS = int64(16000)
	auxCapacityLimitBPS  = int64(100000000)
	auxDataBurst         = 100 * time.Millisecond
	// Before the authenticated downstream estimate arrives, only bounded
	// bootstrap/feedback traffic is allowed. No application credit is issued.
	auxBootstrapCeilingBPS = int64(48000)
)

// auxiliaryBudget accounts for bytes of ITOM records, not DNS/IP headers.
// One aggregate token bucket is shared by every lane in one direction.
// An additional DATA sub-budget protects the feedback reservation.
// Feedback is measured at offer time, even when DNS is unavailable or its
// queue is full. This makes the reservation independent of successful DNS
// publication. Retry offers deliberately count as extra demand.
// All methods are called with PacketLanes.mu held.
type auxiliaryBudget struct {
	buckets                                      [auxBudgetBuckets]int64
	bucketAt                                     time.Time
	index                                        int
	capacity                                     int64
	feedbackNow, feedbackMean, reserve, dataRate int64
	updated                                      time.Time
	tokens                                       float64 // DATA sub-budget, bytes
	totalRate                                    int64
	totalTokens                                  float64 // shared aggregate, bytes
}

func (b *auxiliaryBudget) advance(now time.Time) {
	if b.bucketAt.IsZero() {
		b.bucketAt = now
		return
	}
	steps := int(now.Sub(b.bucketAt) / auxBudgetInterval)
	if steps <= 0 {
		return
	}
	if steps >= len(b.buckets) {
		clear(b.buckets[:])
		b.index = 0
	} else {
		for range steps {
			b.index = (b.index + 1) % len(b.buckets)
			b.buckets[b.index] = 0
		}
	}
	b.bucketAt = b.bucketAt.Add(time.Duration(steps) * auxBudgetInterval)
}

func budgetBurst(rate int64) float64 {
	if rate <= 0 {
		return 0
	}
	return max(1, float64(rate)/8*auxDataBurst.Seconds())
}

func (b *auxiliaryBudget) burst() float64      { return budgetBurst(b.dataRate) }
func (b *auxiliaryBudget) totalBurst() float64 { return budgetBurst(b.totalRate) }

func (b *auxiliaryBudget) refresh(now time.Time, capacity int64) {
	b.refreshWithBootstrap(now, capacity, 0)
}

func (b *auxiliaryBudget) refreshWithBootstrap(now time.Time, capacity, bootstrap int64) {
	// Accrue only at the previous rates, never retroactively at a new rate.
	if !b.updated.IsZero() && now.After(b.updated) {
		elapsed := now.Sub(b.updated).Seconds()
		b.tokens = min(b.burst(), b.tokens+float64(b.dataRate)/8*elapsed)
		b.totalTokens = min(b.totalBurst(), b.totalTokens+float64(b.totalRate)/8*elapsed)
	}
	b.updated = now
	b.advance(now)
	var sum int64
	for _, n := range b.buckets {
		sum += n
	}
	previous := (b.index + len(b.buckets) - 1) % len(b.buckets)
	b.feedbackNow = max(b.buckets[b.index], b.buckets[previous]) * 32
	b.feedbackMean = sum * 8 / 5
	b.capacity = min(auxCapacityLimitBPS, max(int64(0), capacity))
	// The 25% headroom is outside BOTH traffic classes, not merely DATA.
	b.totalRate = b.capacity * 3 / 4
	b.reserve = min(b.totalRate, b.feedbackNow+b.feedbackMean+auxFeedbackMarginBPS)
	b.dataRate = b.totalRate - b.reserve
	if b.capacity == 0 {
		b.totalRate = min(auxBootstrapCeilingBPS, max(0, bootstrap))
		b.reserve = b.totalRate
	}
	b.tokens = min(b.tokens, b.burst())
	b.totalTokens = min(b.totalTokens, b.totalBurst())
}

func (b *auxiliaryBudget) offerFeedback(now time.Time, capacity int64, size int) {
	b.recordFeedback(now, size)
	b.refresh(now, capacity)
}

func (b *auxiliaryBudget) recordFeedback(now time.Time, size int) {
	b.advance(now)
	// Keep arithmetic bounded even if a failed local producer spins.
	b.buckets[b.index] = min(auxCapacityLimitBPS, b.buckets[b.index]+int64(size))
}

func (b *auxiliaryBudget) availableData() float64 {
	return min(b.tokens, b.totalTokens)
}

func (b *auxiliaryBudget) take(maximum int) int {
	if maximum <= 0 || b.dataRate <= 0 {
		return 0
	}
	n := min(maximum, int(b.availableData()))
	b.tokens -= float64(n)
	b.totalTokens -= float64(n)
	return n
}

func (b *auxiliaryBudget) takeFeedback(maximum int) int {
	if maximum <= 0 || b.totalRate <= 0 {
		return 0
	}
	n := min(maximum, int(b.totalTokens))
	b.totalTokens -= float64(n)
	return n
}

// recordCharge is an upper bound valid even on a freshly replaced lane.
// The actual writer spends tokens for the encoded, possibly compact record.
func recordCharge(wire []byte) int { return len(wire) + 3 }
