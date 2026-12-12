// Package conductor contains pure evidence evaluation for the controller. This
// checkpoint does not choose account counts, pacing, or message sizes. A single
// eventual controller must own those decisions, using verified evidence.
package conductor

import (
	"math/bits"
	"time"

	"itom.local/engine/estimate"
)

type Verdict uint8

const (
	Insufficient Verdict = iota
	WorkloadChanged
	NoProgress
	Comparable
)

type Comparison struct {
	Verdict                 Verdict
	PreviousBPS, CurrentBPS uint64
	// MixDistance is total variation distance, in [0,1], over message counts.
	// It is not a measurement of wire-byte distribution.
	MixDistance float64
	// Largest symmetric relative change of mean literal size in shared bins.
	MeanSizeDistance float64
}

// CompareCapacity considers two complete, fresh, busy delivery windows from
// the same measurement scope. No rate change is interpreted if the mix changed.
// A positive comparable rate is achieved service, not a proven upper limit.
// The caller must fence any change of literal capabilities or path identity
// with a new generation. Paths sharing a physical bottleneck cannot be summed.
func CompareCapacity(before, after estimate.CapacityModel, path int, dir estimate.Direction, maxAge time.Duration, minMessages uint64, maxMixDistance, maxMeanSizeDistance float64) Comparison {
	out := Comparison{Verdict: Insufficient}
	if before.Generation == 0 || before.Generation != after.Generation || path < 0 || path >= len(before.Paths) || path >= len(after.Paths) || dir > estimate.Download || maxAge <= 0 || minMessages == 0 || !(maxMixDistance >= 0 && maxMixDistance <= 1) || !(maxMeanSizeDistance >= 0 && maxMeanSizeDistance <= 1) {
		return out
	}
	a, b := before.Paths[path][dir].Observed, after.Paths[path][dir].Observed
	if !validWindow(b, maxAge) || !b.Busy {
		return out
	}
	if b.UsefulBytes == 0 {
		out.Verdict = NoProgress
		return out
	}
	if !validWindow(a, maxAge) || !a.Busy || a.UsefulBytes == 0 || a.End > b.Start || b.End-a.End > maxAge-b.Age {
		return out
	}
	n, ok := total(a.Mix)
	m, ok2 := total(b.Mix)
	if !ok || !ok2 || n < minMessages || m < minMessages || a.Mix[estimate.SizeUnknown] != 0 || b.Mix[estimate.SizeUnknown] != 0 {
		return out
	}
	for i, v := range a.Mix {
		x := float64(v)/float64(n) - float64(b.Mix[i])/float64(m)
		if x < 0 {
			x = -x
		}
		out.MixDistance += x / 2
		if v > 0 && b.Mix[i] > 0 {
			p, q := float64(a.LiteralBytesBySize[i])/float64(v), float64(b.LiteralBytesBySize[i])/float64(b.Mix[i])
			if p <= 0 || q <= 0 {
				return Comparison{Verdict: Insufficient}
			}
			change := 1 - min(p, q)/max(p, q)
			out.MeanSizeDistance = max(out.MeanSizeDistance, change)
		}
	}
	if out.MixDistance > maxMixDistance || out.MeanSizeDistance > maxMeanSizeDistance {
		out.Verdict = WorkloadChanged
		return out
	}
	out.Verdict = Comparable
	out.PreviousBPS = a.UsefulBPS
	out.CurrentBPS = b.UsefulBPS
	return out
}
func validWindow(w estimate.RateWindow, maxAge time.Duration) bool {
	return w.State == estimate.Fresh && w.Start >= 0 && w.End > w.Start && w.Age >= 0 && w.Age <= maxAge
}
func total(m estimate.SizeMix) (uint64, bool) {
	var n uint64
	for _, v := range m {
		var carry uint64
		n, carry = bits.Add64(n, v, 0)
		if carry != 0 {
			return 0, false
		}
	}
	return n, true
}

// DelayComparison is size-conditioned delivery evidence, not a congestion
// verdict. APPEND and read service times remain separate from delivery RTT.
// A controller must corroborate any congestion claim with additional evidence.
type DelayComparison struct {
	Known                    bool
	IdleMedian, LoadedMedian time.Duration
	Inflation                time.Duration
}

func CompareDeliveryDelay(p estimate.PathTiming, d estimate.Direction, size estimate.SizeClass, minSamples int, maxAge time.Duration, maxSizeDistance float64) DelayComparison {
	if d > estimate.Download || size <= estimate.SizeUnknown || size > estimate.SizeGT96K || minSamples <= 0 || maxAge <= 0 || !(maxSizeDistance >= 0 && maxSizeDistance <= 1) {
		return DelayComparison{}
	}
	a, b := p.BySize[d][estimate.VerifiedDelivery][size][estimate.Idle], p.BySize[d][estimate.VerifiedDelivery][size][estimate.Loaded]
	if a.State != estimate.Fresh || b.State != estimate.Fresh || a.Count < minSamples || b.Count < minSamples || a.Median <= 0 || b.Median <= 0 || a.Age < 0 || b.Age < 0 || a.Age > maxAge || b.Age > maxAge {
		return DelayComparison{}
	}
	if a.KnownSizes != a.Count || b.KnownSizes != b.Count {
		return DelayComparison{}
	}
	for _, pair := range [][2]uint64{{a.MinLiteralBytes, b.MinLiteralBytes}, {a.MeanLiteralBytes, b.MeanLiteralBytes}, {a.MaxLiteralBytes, b.MaxLiteralBytes}} {
		p, q := pair[0], pair[1]
		if p == 0 || q == 0 || 1-float64(min(p, q))/float64(max(p, q)) > maxSizeDistance {
			return DelayComparison{}
		}
	}
	return DelayComparison{Known: true, IdleMedian: a.Median, LoadedMedian: b.Median, Inflation: max(0, b.Median-a.Median)}
}
