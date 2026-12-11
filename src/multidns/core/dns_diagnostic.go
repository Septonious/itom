package core

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Diagnostic RPCs are authenticated synthetic transactions, not stream opens.
// The only caller-supplied bytes accepted are a nonce and bounded length;
// upload/download payload is zero-filled, never passed to a dialer.
const (
	opDNSDiagnostic          byte = 11
	dnsDiagnosticHeader           = 18
	dnsDiagnosticReplyHeader      = 10
	maxDNSDiagnosticUpload        = 160
	maxDNSDiagnosticDownload      = 256
)

var errDNSDiagnostic = errors.New("DNS_DIAGNOSTIC_REJECTED")

func (s *Server) EnableDNSDiagnostic(allow func(uint32) bool) {
	// Called once during authority construction, before starting its listener.
	if s.feedbackExchange != nil {
		s.dnsDiagnosticAllowed = allow
	}
}

func dnsDiagnosticReply(data []byte) []byte {
	if len(data) < dnsDiagnosticHeader || len(data) > dnsDiagnosticHeader+maxDNSDiagnosticUpload {
		return []byte{statusError}
	}
	for _, v := range data[8:16] {
		if v != 0 {
			return []byte{statusError}
		}
	}
	for _, v := range data[dnsDiagnosticHeader:] {
		if v != 0 {
			return []byte{statusError}
		}
	}
	down := int(binary.BigEndian.Uint16(data[16:18]))
	if down > maxDNSDiagnosticDownload {
		return []byte{statusError}
	}
	out := make([]byte, 1+dnsDiagnosticReplyHeader+down)
	out[0] = statusOK
	copy(out[1:9], data[:8])
	binary.BigEndian.PutUint16(out[9:11], uint16(len(data)-dnsDiagnosticHeader))
	return out
}

type DNSDiagnosticShape struct {
	UploadPayload   int `json:"upload_payload_bytes"`
	DownloadPayload int `json:"download_payload_bytes"`
	QueryCharge     int `json:"query_charge_bytes"`
	ReplyCharge     int `json:"reply_charge_bytes"`
	MaxQPS          int `json:"max_qps"`
}

func diagnosticShape(p Profile, direction string) (DNSDiagnosticShape, error) {
	up, down := 0, 0
	if direction == "upload" {
		for lo, hi := 0, maxDNSDiagnosticUpload; lo <= hi; {
			mid := (lo + hi) / 2
			q, e := capacityQuery(p, opDNSDiagnostic, dnsDiagnosticHeader+mid)
			if e == nil && capacityResponse(q, p, 1+dnsDiagnosticReplyHeader).Len() <= EmbeddedDNSMaxSize {
				up = mid
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
	}
	q, e := capacityQuery(p, opDNSDiagnostic, dnsDiagnosticHeader+up)
	if e != nil {
		return DNSDiagnosticShape{}, e
	}
	if opt := q.IsEdns0(); opt != nil {
		opt.SetUDPSize(EmbeddedDNSMaxSize)
	}
	if direction == "download" {
		for lo, hi := 0, maxDNSDiagnosticDownload; lo <= hi; {
			mid := (lo + hi) / 2
			r, e := capacityResponse(q, p, 1+dnsDiagnosticReplyHeader+mid).Pack()
			if e == nil && len(r) <= EmbeddedDNSMaxSize {
				down = mid
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
	}
	qb, e := q.Pack()
	if e != nil {
		return DNSDiagnosticShape{}, e
	}
	rb, e := capacityResponse(q, p, 1+dnsDiagnosticReplyHeader+down).Pack()
	if e != nil || len(qb) > EmbeddedDNSMaxSize || len(rb) > EmbeddedDNSMaxSize || direction == "upload" && up == 0 || direction == "download" && down == 0 {
		return DNSDiagnosticShape{}, errDNSDiagnostic
	}
	u, d := len(qb)+EmbeddedWireOverhead, len(rb)+EmbeddedWireOverhead
	return DNSDiagnosticShape{UploadPayload: up, DownloadPayload: down, QueryCharge: u, ReplyCharge: d, MaxQPS: EmbeddedQueryRate(u, EmbeddedMaxResponseCharge)}, nil
}

func (c *Client) diagnosticExchange(ctx context.Context, shape DNSDiagnosticShape, nonce uint64, load bool) error {
	if !c.Profile.FeedbackOnly || c.Profile.ProtocolVersion != 4 || c.Profile.EmbeddedWireQPS <= 0 {
		return errDNSDiagnostic
	}
	data := make([]byte, dnsDiagnosticHeader+shape.UploadPayload)
	binary.BigEndian.PutUint64(data[:8], nonce)
	binary.BigEndian.PutUint16(data[16:18], uint16(shape.DownloadPayload))
	f := frame{Op: opDNSDiagnostic, Data: data, Bulk: load, Feedback: !load}
	answer, e := c.race(ctx, f, c.chooseGroup(0, load, opDNSDiagnostic))
	if e != nil {
		return e
	}
	b := answer.Data
	if len(b) != 1+dnsDiagnosticReplyHeader+shape.DownloadPayload || b[0] != statusOK ||
		!bytes.Equal(b[1:9], data[:8]) || int(binary.BigEndian.Uint16(b[9:11])) != shape.UploadPayload {
		return errDNSDiagnostic
	}
	for _, v := range b[11:] {
		if v != 0 {
			return errDNSDiagnostic
		}
	}
	return nil
}

type DNSDiagnosticStage struct {
	Direction           string             `json:"direction"`
	Percent             int                `json:"percent"`
	Shape               DNSDiagnosticShape `json:"shape"`
	TargetQPS           int                `json:"target_qps"`
	ElapsedMS           int64              `json:"elapsed_ms"`
	Offered             uint64             `json:"offered"`
	Attempted           uint64             `json:"attempted"`
	Succeeded           uint64             `json:"succeeded"`
	Failed              uint64             `json:"failed"`
	BoundaryCanceled    uint64             `json:"boundary_canceled"`
	DispatchLimited     uint64             `json:"dispatch_limited"`
	UploadBPS           int64              `json:"upload_bps"`
	DownloadBPS         int64              `json:"download_bps"`
	WireUploadBPS       int64              `json:"wire_upload_bps"`
	WireDownloadBPS     int64              `json:"wire_download_bps"`
	WireQueries         uint64             `json:"wire_queries"`
	WireReplies         uint64             `json:"wire_replies"`
	WireQPS             float64            `json:"wire_qps"`
	ProbeAttempts       int                `json:"probe_attempts"`
	ProbeFailures       int                `json:"probe_failures"`
	RTTSamplesUS        []int64            `json:"rtt_samples_us"`
	MedianRTTMS         float64            `json:"median_rtt_ms"`
	P95RTTMS            float64            `json:"p95_rtt_ms"`
	MeanRTTMS           float64            `json:"mean_rtt_ms"`
	MaxRTTMS            float64            `json:"max_rtt_ms"`
	LatencyDeteriorated bool               `json:"latency_deteriorated"`
}

type DNSDiagnosticReport struct {
	State        string               `json:"state"`
	Stage        string               `json:"stage"`
	StagePercent int                  `json:"stage_percent"`
	Completed    int                  `json:"completed"`
	Total        int                  `json:"total"`
	Stages       []DNSDiagnosticStage `json:"stages"`
	Error        string               `json:"error,omitempty"`
}

// One bounded load dispatcher, a bounded worker pool and an independent
// latency probe. No new proxy, stream, VPN/TUN, external target, or retry loop.
// Scheduled work is skipped rather than queued if every worker is occupied.
func (c *Client) diagnosticStage(parent context.Context, direction string, percent int, shape, pingShape DNSDiagnosticShape, duration time.Duration, baselineP95 float64, seq *atomic.Uint64) DNSDiagnosticStage {
	r := DNSDiagnosticStage{Direction: direction, Percent: percent, Shape: shape}
	if percent > 0 {
		r.TargetQPS = max(1, min(c.WireQPSLimit(), shape.MaxQPS)*percent/100)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, duration)
	defer cancel()
	before := c.Stats()
	var attempted, succeeded, failed, boundary atomic.Uint64
	var rejected atomic.Bool
	var wg sync.WaitGroup
	jobs := make(chan struct{})
	if r.TargetQPS > 0 {
		workers := min(128, max(4, (r.TargetQPS*max(30, int(baselineP95))*2+999)/1000))
		for range workers {
			wg.Go(func() {
				for range jobs {
					if ctx.Err() != nil {
						return
					}
					attempted.Add(1)
					call, stop := context.WithTimeout(ctx, 1200*time.Millisecond)
					e := c.diagnosticExchange(call, shape, seq.Add(1), true)
					stop()
					if e == nil {
						succeeded.Add(1)
					} else if ctx.Err() != nil {
						boundary.Add(1)
					} else {
						failed.Add(1)
						if errors.Is(e, errDNSDiagnostic) {
							rejected.Store(true)
						}
					}
				}
			})
		}
	}
	var probes []int64
	probeAttempts, probeFailures := 0, 0
	wg.Go(func() {
		timer := time.NewTicker(250 * time.Millisecond)
		defer timer.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			at := time.Now()
			call, stop := context.WithTimeout(ctx, 1200*time.Millisecond)
			e := c.diagnosticExchange(call, pingShape, seq.Add(1), false)
			stop()
			if ctx.Err() != nil {
				return
			} // not an in-phase completed sample
			probeAttempts++
			if e != nil {
				probeFailures++
				probes = append(probes, -1)
				if errors.Is(e, errDNSDiagnostic) {
					rejected.Store(true)
				}
			} else {
				probes = append(probes, time.Since(at).Microseconds())
			}
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
	})
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
dispatch:
	for {
		select {
		case <-ctx.Done():
			break dispatch
		case now := <-ticker.C:
			if rejected.Load() {
				cancel()
				break dispatch
			}
			due := uint64(max(int64(0), min(duration, now.Sub(start)).Nanoseconds()) * int64(r.TargetQPS) / int64(time.Second))
			if due <= r.Offered {
				continue
			}
			n := due - r.Offered
			r.Offered = due
			for range n {
				select {
				case jobs <- struct{}{}:
				default:
					r.DispatchLimited++
				}
			}
		}
	}
	close(jobs)
	wg.Wait()
	r.ElapsedMS = max(1, time.Since(start).Milliseconds())
	r.Attempted, r.Succeeded, r.Failed, r.BoundaryCanceled = attempted.Load(), succeeded.Load(), failed.Load(), boundary.Load()
	after := c.Stats()
	r.WireQueries = after.WireQueries - before.WireQueries
	r.WireReplies = after.WireReplies - before.WireReplies
	r.WireQPS = float64(r.WireQueries) * 1000 / float64(r.ElapsedMS)
	r.UploadBPS = int64(r.Succeeded) * int64(shape.UploadPayload) * 8000 / r.ElapsedMS
	r.DownloadBPS = int64(r.Succeeded) * int64(shape.DownloadPayload) * 8000 / r.ElapsedMS
	r.WireUploadBPS = int64(after.WireTxBytes-before.WireTxBytes) * 8000 / r.ElapsedMS
	r.WireDownloadBPS = int64(after.WireRxBytes-before.WireRxBytes) * 8000 / r.ElapsedMS
	r.ProbeAttempts, r.ProbeFailures = probeAttempts, probeFailures
	r.RTTSamplesUS = probes
	var valid []int64
	var sum int64
	for _, v := range probes {
		if v >= 0 {
			valid = append(valid, v)
			sum += v
		}
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i] < valid[j] })
	if n := len(valid); n > 0 {
		r.MedianRTTMS = float64(valid[n/2]+valid[(n-1)/2]) / 2000
		r.P95RTTMS = float64(valid[(95*n+99)/100-1]) / 1000
		r.MeanRTTMS = float64(sum) / float64(n) / 1000
		r.MaxRTTMS = float64(valid[n-1]) / 1000
	}
	// A diagnostic flag, not an absolute pass/fail criterion. Preserve every
	// stage and sample so the onset can be inspected without this heuristic.
	r.LatencyDeteriorated = baselineP95 > 0 && (r.P95RTTMS > max(baselineP95*1.5, baselineP95+30) || r.ProbeAttempts > 0 && r.ProbeFailures*10 > r.ProbeAttempts)
	return r
}

// RunDNSDiagnostic tests only the authenticated restricted authority. The
// configured directional wire ceilings still apply. The test stops at the
// bounded configured maximum, not at an unbounded line-rate experiment.
func (c *Client) RunDNSDiagnostic(ctx context.Context, publish func(DNSDiagnosticReport)) error {
	if !c.Profile.FeedbackOnly || c.Profile.ProtocolVersion != 4 {
		return errDNSDiagnostic
	}
	ping, e := diagnosticShape(c.Profile, "idle")
	if e != nil {
		return e
	}
	up, e := diagnosticShape(c.Profile, "upload")
	if e != nil {
		return e
	}
	down, e := diagnosticShape(c.Profile, "download")
	if e != nil {
		return e
	}
	var seq atomic.Uint64
	preflight, stop := context.WithTimeout(ctx, 5*time.Second)
	e = c.diagnosticExchange(preflight, ping, seq.Add(1), false)
	stop()
	if e != nil {
		return errDNSDiagnostic
	}
	type phase struct {
		direction string
		percent   int
		shape     DNSDiagnosticShape
		duration  time.Duration
	}
	plan := []phase{{"idle", 0, ping, 8 * time.Second}}
	for _, p := range []int{10, 25, 50, 75, 100} {
		plan = append(plan, phase{"upload", p, up, 8 * time.Second})
	}
	plan = append(plan, phase{"recovery_upload", 0, ping, 5 * time.Second})
	for _, p := range []int{10, 25, 50, 75, 100} {
		plan = append(plan, phase{"download", p, down, 8 * time.Second})
	}
	plan = append(plan, phase{"recovery_download", 0, ping, 8 * time.Second})
	report := DNSDiagnosticReport{State: "running", Total: len(plan)}
	emit := func() {
		if publish != nil {
			copyReport := report
			copyReport.Stages = append([]DNSDiagnosticStage(nil), report.Stages...)
			publish(copyReport)
		}
	}
	var baselineP95 float64
	for _, p := range plan {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		report.Stage, report.StagePercent = p.direction, p.percent
		emit()
		stage := c.diagnosticStage(ctx, p.direction, p.percent, p.shape, ping, p.duration, baselineP95, &seq)
		report.Stages = append(report.Stages, stage)
		report.Completed = len(report.Stages)
		emit()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p.direction == "idle" {
			if stage.ProbeAttempts-stage.ProbeFailures < 3 {
				return errDNSDiagnostic
			}
			baselineP95 = stage.P95RTTMS
		}
		if stage.ProbeAttempts == 0 || stage.ProbeFailures == stage.ProbeAttempts {
			return errDNSDiagnostic
		}
		// Stop briefly between phases so outstanding physical DNS datagrams
		// do not silently become the next stage's offered application load.
		timer := time.NewTimer(1200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	report.State = "complete"
	report.Stage = ""
	report.StagePercent = 0
	emit()
	return nil
}
