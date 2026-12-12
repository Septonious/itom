package estimate_test

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
	"time"

	"itom.local/engine/estimate"
)

// This is an offline FIFO service fixture, not an IMAP/TCP implementation.
// Counters originate at the simulated service and receiver, independently of
// the estimator. Timing is sampled from completed work, not generated probes.
const (
	step = 10*time.Millisecond
	interval = 500*time.Millisecond
	ttl = 3*time.Second
	finish = 44*time.Second
)

type band struct {
	up, down uint64 // decimal Mbps
	rtt, jitter int // milliseconds
	loss, uncertain int // permille
}
type profile struct {
	name string
	bands []band
	queue uint64
	outage bool
}
var profiles = []profile{
	{"home_500", []band{{500,500,18,3,1,1},{485,495,23,5,1,1},{500,480,19,4,0,1},{495,500,16,2,0,0}}, 1<<20, false},
	{"cell_good", []band{{28,85,42,12,3,3},{12,45,65,20,7,5},{22,70,50,18,5,4},{35,100,35,10,2,2}}, 128<<10, false},
	{"cell_mediocre", []band{{8,26,80,30,10,8},{2,8,180,65,30,15},{5,15,120,45,20,10},{10,32,65,20,8,5}}, 64<<10, false},
	{"cell_bad", []band{{2,5,180,80,40,25},{1,1,480,160,100,45},{1,3,300,120,70,30},{3,6,140,60,30,20}}, 32<<10, true},
}

type unit struct {
	payload, literal, remaining uint64
	start time.Duration
	phase estimate.Phase
}
type event struct {
	at time.Duration
	kind uint8 // 0 sink success, 1 lost unit, 2 timing
	u unit
	obs estimate.Observation
}
type endpoint struct {
	direction estimate.Direction
	random *rand.Rand
	queue []unit
	queued, flight, offerCarry uint64
	events []event
	counters estimate.Counters
	sequence uint64
	nextTiming time.Duration
	history [2][]estimate.Observation
	all [2][]estimate.Observation
	previous estimate.Counters
	previousAt time.Duration
	saturated estimate.RateWindow
	bulkRates []uint64
	latencies []time.Duration
	lost, ambiguous, samples, duplicates, zeroBusy int
}

func phaseAt(at time.Duration) (estimate.Phase, bool, uint64) {
	switch {
	case at < 3*time.Second:
		return estimate.Idle,false,0
	case at < 6*time.Second:
		return estimate.Idle,false,128000
	case at < 30*time.Second:
		return estimate.Loaded,true,600000000
	case at < 34*time.Second:
		return estimate.Idle,false,0 // application-credit starved
	case at < 40*time.Second:
		return estimate.Loaded,true,600000000
	default:
		return estimate.Idle,false,0
	}
}

func (e *endpoint) enqueue(at time.Duration, p profile, phase estimate.Phase, demand uint64) {
	// Offered bytes accumulate in integer units. Admission is fixed fixture
	// behavior; rejected offered work never becomes physical wire bytes.
	if demand == 0 {
		e.offerCarry = 0
		return
	}
	e.offerCarry += demand/800
	payload := uint64(16384)
	if phase == estimate.Idle { payload = 1024 }
	for e.offerCarry >= payload {
		e.offerCarry -= payload
		literal := payload+128
		wire := literal+64
		if e.queued+wire > p.queue { continue }
		e.queue = append(e.queue, unit{payload:payload,literal:literal,remaining:wire,start:at,phase:phase})
		e.queued += wire
	}
}

func (e *endpoint) transmit(at time.Duration, p profile, b band, outage bool) {
	rate := b.up
	if e.direction == estimate.Download { rate = b.down }
	// Deterministic sub-Mbps fluctuation plus occasional full outage.
	bps := rate*1000000
	bps = bps*uint64(90+e.random.Intn(11))/100
	if outage { bps=0 }
	budget := bps/800
	for budget>0 && len(e.queue)>0 {
		u := &e.queue[0]
		n := min(budget,u.remaining)
		budget -= n
		u.remaining -= n
		e.queued -= n
		e.counters.WireBytes += n
		if u.remaining!=0 { break }
		done := *u
		e.queue=e.queue[1:]
		rtt := time.Duration(b.rtt+e.random.Intn(2*b.jitter+1)-b.jitter)*time.Millisecond
		lost := e.random.Intn(1000)<b.loss
		uncertain := !lost && e.random.Intn(1000)<b.uncertain
		e.flight += done.payload
		if lost {
			e.events=append(e.events,event{at:at+2*time.Second,kind:1,u:done})
		} else {
			e.events=append(e.events,event{at:at+rtt/2,kind:0,u:done})
		}
		if at>=e.nextTiming {
			e.nextTiming=at+50*time.Millisecond
			e.sequence++
			o:=estimate.Observation{Generation:1,Path:0,Direction:e.direction,Kind:estimate.VerifiedDelivery,Phase:done.phase,Sequence:e.sequence,At:at+rtt,Duration:at+rtt-done.start,LiteralBytes:done.literal}
			if lost || uncertain {
				o.At=at+2*time.Second
				o.Duration=0
				o.Outcome=estimate.Ambiguous
				if lost { o.Outcome=estimate.Timeout }
			}
			e.events=append(e.events,event{at:o.At,kind:2,obs:o})
		}
	}
}

func (e *endpoint) advance(t *testing.T, m *estimate.Estimator, now time.Duration) {
	// Keep receipt arrival order, including callbacks arriving after newer
	// operations. Sink delivery and receipt outcome are separate events.
	keep:=e.events[:0]
	for _, ev:=range e.events {
		if ev.at>now { keep=append(keep,ev); continue }
		switch ev.kind {
		case 0:
			e.flight-=ev.u.payload
			e.counters.DeliveredBytes+=ev.u.payload
			c:=estimate.SizeLE24K
			if ev.u.payload==1024 { c=estimate.SizeLE4K }
			e.counters.Completed[c]++
			e.counters.CompletedLiteralBytes[c]+=ev.u.literal
		case 1:
			e.flight-=ev.u.payload
		case 2:
			o:=ev.obs
			ok,err:=m.Fold(o)
			if err!=nil || !ok { t.Fatalf("valid sample rejected: %+v %v %v",o,ok,err) }
			e.samples++
			if o.Outcome==estimate.Timeout { e.lost++ }
			if o.Outcome==estimate.Ambiguous { e.ambiguous++ }
			if o.Outcome==estimate.Measured && o.Phase==estimate.Loaded {
				e.latencies=append(e.latencies,o.Duration)
			}
			h:=append(e.history[o.Phase],o)
			if len(h)>128 { h=h[len(h)-128:] }
			e.history[o.Phase]=h
			e.all[o.Phase]=append(e.all[o.Phase],o)
			if o.Sequence%13==0 {
				if ok,err:=m.Fold(o); err!=nil || ok { t.Fatal("duplicate accepted",ok,err) }
				e.duplicates++
			}
		}
	}
	e.events=keep
}

func oracleTiming(history, all []estimate.Observation, now time.Duration) estimate.Distribution {
	var d estimate.Distribution
	values:=[]time.Duration{}
	var newest time.Duration
	var ever bool
	for _,o:=range all {
		if o.Outcome==estimate.Measured && (!ever || o.At>newest) { newest=o.At; ever=true }
	}
	var sum uint64
	for _,o:=range history {
		if o.At<now-ttl { continue }
		switch o.Outcome {
		case estimate.Timeout: d.Timeouts++
		case estimate.Ambiguous: d.Ambiguous++
		default:
			if len(values)==0 || now-o.At<d.Age { d.Age=now-o.At }
			values=append(values,o.Duration)
			if o.LiteralBytes>0 {
				if d.KnownSizes==0 || o.LiteralBytes<d.MinLiteralBytes { d.MinLiteralBytes=o.LiteralBytes }
				if o.LiteralBytes>d.MaxLiteralBytes { d.MaxLiteralBytes=o.LiteralBytes }
				d.KnownSizes++
				sum+=o.LiteralBytes
			}
		}
	}
	d.Count=len(values)
	if d.Count==0 {
		if ever { d.State=estimate.Stale; d.Age=now-newest }
		return d
	}
	sort.Slice(values,func(i,j int)bool{return values[i]<values[j]})
	d.State=estimate.Fresh
	if d.KnownSizes>0 { d.MeanLiteralBytes=sum/uint64(d.KnownSizes) }
	d.Min=values[0]
	d.Median=values[(len(values)-1)/2]
	d.P95=values[(95*len(values)+99)/100-1]
	d.P99=values[(99*len(values)+99)/100-1]
	d.Max=values[len(values)-1]
	return d
}

func (e *endpoint) check(t *testing.T, m *estimate.Estimator, now time.Duration, busy bool) {
	s:=estimate.CounterSample{Generation:1,Path:0,Direction:e.direction,At:now,Totals:e.counters,Busy:busy,Pending:e.queued,InFlight:e.flight,Window:65536}
	ok,err:=m.FoldCounters(s)
	if err!=nil || !ok { t.Fatal("counter sample",ok,err) }
	snap,err:=m.Model(now)
	if err!=nil { t.Fatal(err) }
	got:=snap.Capacity.Paths[0][e.direction]
	if got.QueueState!=estimate.Fresh || got.QueueAge!=0 || got.Pending!=s.Pending || got.InFlight!=s.InFlight || got.Window!=s.Window { t.Fatal("queue snapshot mismatch",got,s) }
	if now==0 {
		if got.Observed.State!=estimate.Unknown { t.Fatal("invented baseline rate") }
	} else if now-e.previousAt>interval {
		if got.Observed.State!=estimate.Unknown || got.Saturated.State!=estimate.Unknown { t.Fatal("rate invented over missing sample interval",got) }
		e.saturated=estimate.RateWindow{}
	} else {
		du:=e.counters.DeliveredBytes-e.previous.DeliveredBytes
		dw:=e.counters.WireBytes-e.previous.WireBytes
		// 500 ms interval; exact independent arithmetic, no call into bps.
		want:=estimate.RateWindow{State:estimate.Fresh,Start:now-interval,End:now,UsefulBPS:du*16,WireBPS:dw*16,UsefulBytes:du,WireBytes:dw,Busy:busy}
		for i:=range want.Mix {
			want.Mix[i]=e.counters.Completed[i]-e.previous.Completed[i]
			want.LiteralBytesBySize[i]=e.counters.CompletedLiteralBytes[i]-e.previous.CompletedLiteralBytes[i]
		}
		if got.Observed!=want { t.Fatalf("at %v observed mismatch got=%+v want=%+v",now,got.Observed,want) }
		if busy {
			e.saturated=want
			e.bulkRates=append(e.bulkRates,want.UsefulBPS)
			if du==0 { e.zeroBusy++ }
		}
		sat:=e.saturated
		if sat.State!=estimate.Unknown {
			sat.Age=now-sat.End
			if sat.Age>ttl { sat.State=estimate.Stale }
		}
		if got.Saturated!=sat { t.Fatalf("at %v saturated mismatch got=%+v want=%+v",now,got.Saturated,sat) }
	}
	e.previous=e.counters
	e.previousAt=now
	for ph:=estimate.Phase(0);ph<=estimate.Loaded;ph++ {
		actual:=snap.Timing.Paths[0].Measurements[e.direction][estimate.VerifiedDelivery][ph]
		want:=oracleTiming(e.history[ph],e.all[ph],now)
		if actual!=want { t.Fatalf("at %v timing mismatch got=%+v want=%+v",now,actual,want) }
		// The separate size cohorts have their own bounded histories.
		for _,c:=range []estimate.SizeClass{estimate.SizeLE4K,estimate.SizeLE24K} {
			var h []estimate.Observation
			for _,o:=range e.all[ph] {
				if (c==estimate.SizeLE4K && o.LiteralBytes==1152)||(c==estimate.SizeLE24K && o.LiteralBytes==16512) { h=append(h,o) }
			}
			keep:=h
			if len(keep)>128 { keep=keep[len(keep)-128:] }
			want:=oracleTiming(keep,h,now)
			if got:=snap.Timing.Paths[0].BySize[e.direction][estimate.VerifiedDelivery][c][ph];got!=want {
				t.Fatalf("at %v size cohort mismatch got=%+v want=%+v",now,got,want)
			}
		}
	}
	if snap.Capacity.Paths[1][e.direction].QueueState!=estimate.Unknown || snap.Timing.Paths[1].Measurements[e.direction][estimate.VerifiedDelivery][estimate.Loaded].State!=estimate.Unknown { t.Fatal("cross-path contamination") }
}

func TestSimulatedEstimatorProfiles(t *testing.T) { runProfiles(t,false) }
func TestSimulatedEstimatorVariedSchedules(t *testing.T) { runProfiles(t,true) }

func runProfiles(t *testing.T, varied bool) {
	seeds:=16
	if varied { seeds=32 }
	if testing.Short(){seeds=2}
	for _,p:=range profiles {
		t.Run(p.name,func(t *testing.T){
			var rates [2][]uint64
			var latencies [2][]time.Duration
			var loaded [2]sampleTotals
			var loss,ambiguous,observations,duplicates,zero int
			for seed:=0;seed<seeds;seed++ {
				m,err:=estimate.NewEstimator(1,2,ttl,interval,interval)
				if err!=nil {t.Fatal(err)}
				seedBase:=int64(2*seed+1)
				if varied { seedBase+=2000 }
				es:=[2]endpoint{{direction:estimate.Upload,random:rand.New(rand.NewSource(seedBase))},{direction:estimate.Download,random:rand.New(rand.NewSource(seedBase+1))}}
				schedule:=rand.New(rand.NewSource(seedBase+100000))
				var nextRate,nextRTT time.Duration
				var rateBand,rttBand band
				for i:=range es {es[i].check(t,m,0,false)}
				for now:=step;now<=finish;now+=step {
					phase,busy,demand:=phaseAt(now-step)
					b:=p.bands[int((now-step)/(3*time.Second))%len(p.bands)]
					outage:=p.outage && ((now>=17*time.Second && now<19*time.Second)||(now>=25*time.Second && now<26*time.Second))
					if varied {
						// RTT and rate changes are independent, with distinct dwell
						// times. Seeds exercise rate-only and delay-only transitions.
						if now>=nextRate {
							rateBand=p.bands[schedule.Intn(len(p.bands))]
							nextRate=now+time.Duration(150+schedule.Intn(351))*step
						}
						if now>=nextRTT {
							rttBand=p.bands[schedule.Intn(len(p.bands))]
							nextRTT=now+time.Duration(100+schedule.Intn(401))*step
						}
						b=band{rateBand.up,rateBand.down,rttBand.rtt,rttBand.jitter,rttBand.loss,rttBand.uncertain}
						start:=time.Duration(14+seed%5)*time.Second
						outage=p.outage && ((now>=start && now<start+4*time.Second)||(now>=26*time.Second && now<27500*time.Millisecond))
					}
					for i:=range es {
						e:=&es[i]
						e.enqueue(now-step,p,phase,demand)
						e.transmit(now,p,b,outage)
						e.advance(t,m,now)
					}
					if now%interval==0 {
						if varied && now>=20*time.Second && now<24*time.Second {
							// The link and timing events continue while the counter
							// producer is silent. Do not refresh either rate or queue.
							snap,err:=m.Model(now)
							if err!=nil { t.Fatal(err) }
							for i:=range es {
								e:=&es[i]
								c:=snap.Capacity.Paths[0][e.direction]
								age:=now-e.previousAt
								state:=estimate.Fresh
								if age>ttl {state=estimate.Stale}
								if c.QueueAge!=age || c.QueueState!=state || c.Observed.State!=state || c.Observed.Age!=age || c.Saturated.State!=state || c.Saturated.Age!=age {
									t.Fatal("counter silence freshness mismatch",c,age,state)
								}
							}
						} else {
							for i:=range es {es[i].check(t,m,now,busy)}
						}
					}
				}
				// Stop all callbacks: observed rates and queue samples must
				// expire, and no new positive evidence can appear.
				snap,err:=m.Model(finish+ttl+1)
				if err!=nil {t.Fatal(err)}
				for i:=range es {
					e:=&es[i]
					c:=snap.Capacity.Paths[0][e.direction]
					if c.QueueState!=estimate.Stale || c.QueueAge!=ttl+1 || c.Observed.State!=estimate.Stale || c.Saturated.State!=estimate.Stale {t.Fatal("silence did not age evidence",c)}
					d:=snap.Timing.Paths[0].Measurements[e.direction][estimate.VerifiedDelivery][estimate.Loaded]
					if d.State!=estimate.Stale || d.Count!=0 || d.Median!=0 {t.Fatal("silence kept timing fresh",d)}
					rates[i]=append(rates[i],e.bulkRates...)
					latencies[i]=append(latencies[i],e.latencies...)
					loaded[i].record(e.all[estimate.Loaded])
					loss+=e.lost;ambiguous+=e.ambiguous;observations+=e.samples;duplicates+=e.duplicates;zero+=e.zeroBusy
				}
				if err:=m.Reset(2);err!=nil {t.Fatal(err)}
				if ok,err:=m.FoldCounters(estimate.CounterSample{Generation:1,Path:0,At:finish});ok||err!=nil {t.Fatal("old counters accepted",ok,err)}
				if ok,err:=m.Fold(estimate.Observation{Generation:1});ok||err!=nil {t.Fatal("old observation accepted",ok,err)}
				reset,err:=m.Model(0)
				if err!=nil || reset.Generation!=2 || reset.Capacity.Paths[0][estimate.Upload].QueueState!=estimate.Unknown || reset.Timing.Paths[0].Measurements[estimate.Upload][estimate.VerifiedDelivery][estimate.Loaded].State!=estimate.Unknown {t.Fatal("reset failed",err)}
			}
			if observations==0||duplicates==0 {t.Fatal("empty campaign")}
			if p.outage && (zero==0||loss==0||ambiguous==0) {t.Fatal("bad profile did not exercise outage and loss",zero,loss,ambiguous)}
			for i:=range rates {
				if len(rates[i])==0||len(latencies[i])==0 {t.Fatal("no loaded evidence")}
				var total uint64
				for _,r:=range rates[i] {total+=r}
				mean:=float64(total)/float64(len(rates[i]))/1e6
				sort.Slice(latencies[i],func(a,b int)bool{return latencies[i][a]<latencies[i][b]})
				loaded[i].report(t, p.name, varied, i, latencies[i])
				median:=latencies[i][(len(latencies[i])-1)/2]
				p95:=latencies[i][(95*len(latencies[i])+99)/100-1]
				t.Logf("SIM %s dir=%d seeds=%d windows=%d mean_mbps=%.3f sampled_median_ms=%.3f sampled_p95_ms=%.3f",p.name,i,seeds,len(rates[i]),mean,float64(median)/float64(time.Millisecond),float64(p95)/float64(time.Millisecond))
				if mean<=0 || (p.name=="home_500" && (mean<400||mean>500)) {t.Fatal(fmt.Sprintf("fixture rate sanity: %.3f Mbps",mean))}
			}
			t.Logf("SIM %s observations=%d duplicate_callbacks=%d timeout=%d ambiguous=%d zero_busy_windows=%d",p.name,observations,duplicates,loss,ambiguous,zero)
		})
	}
}

// Account for every loaded timing callback. The 750 ms comparison point
// makes the slow tail visible alongside the existing fixture rates. It
// does not change expiration, sampling, or the estimator's passive inputs.
type sampleTotals struct {
	attempts, timeouts, ambiguous, late int
}

func (s *sampleTotals) record(events []estimate.Observation) {
	for _, o := range events {
		s.attempts++
		switch o.Outcome {
		case estimate.Timeout:
			s.timeouts++
		case estimate.Ambiguous:
			s.ambiguous++
		case estimate.Measured:
			if o.Duration > 750*time.Millisecond {
				s.late++
			}
		}
	}
}

func (s sampleTotals) report(t *testing.T, name string, varied bool, dir int, sorted []time.Duration) {
	t.Helper()
	n := len(sorted)
	if n == 0 || n+s.timeouts+s.ambiguous != s.attempts {
		t.Fatal("incomplete loaded timing series", name, dir, s, n)
	}
	ms := func(i int) float64 { return float64(sorted[i]) / float64(time.Millisecond) }
	t.Logf("LOADED %s varied=%t dir=%d attempted=%d measured=%d timeout=%d ambiguous=%d late=%d min_ms=%.3f median_ms=%.3f p95_ms=%.3f p99_ms=%.3f max_ms=%.3f",
		name, varied, dir, s.attempts, n, s.timeouts, s.ambiguous, s.late,
		ms(0), ms((n-1)/2), ms((95*n-1)/100), ms((99*n-1)/100), ms(n-1))
}
