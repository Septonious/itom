package mailstream

import "time"

// A tagged physical APPEND is evidence of that command's service time, not
// of peer delivery. Maintain independent bounded estimates even for copies of
// a hedged logical record. Never use bulk or uncertain/recovered publications.
func (l *compactIOLane) observeSmallService(t compactAppendTiming) {
	if !t.tagOK || t.literalEnd.IsZero() || t.tagEnd.IsZero() || t.pipe == 0 {
		return
	}
	d := t.tagEnd.Sub(t.literalEnd)
	if d <= 0 || d > 2*time.Second {
		return
	}
	if l.writer != nil && l.writer.currentPipe().traceID != t.pipe {
		return
	}
	if l.smallServicePipe != t.pipe || l.smallServiceAt.IsZero() || t.tagEnd.Sub(l.smallServiceAt) > 10*time.Second {
		l.smallServiceMean = d
		l.smallServiceDeviation = 0
	} else {
		if !t.tagEnd.After(l.smallServiceAt) {
			return
		}
		delta := d - l.smallServiceMean
		if delta < 0 {
			delta = -delta
		}
		l.smallServiceDeviation = (3*l.smallServiceDeviation + delta) / 4
		l.smallServiceMean = (3*l.smallServiceMean + d) / 4
	}
	l.smallServiceAt = t.tagEnd
	l.smallServicePipe = t.pipe
}

func (l *compactIOLane) smallServiceCost(now time.Time) (time.Duration, bool) {
	if l.smallServiceAt.IsZero() || now.Sub(l.smallServiceAt) > 10*time.Second || l.writer != nil && l.writer.currentPipe().traceID != l.smallServicePipe {
		return 0, false
	}
	return min(500*time.Millisecond, l.smallServiceMean+l.smallServiceDeviation/2), true
}
