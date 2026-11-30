package measure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const fieldSize = 256 * 1024
const fieldSeconds = 12
const fieldMbps = 50
const fieldP95 = 650

type FieldRate struct {
	Account int
	TX, RX  int64
}
type FieldWindow struct {
	Workers, Repeat, OfferedMbps    int
	Direction, Result, Gate         string
	StartMS, WallMS, TXMbps, RXMbps float64
	Accounts                        []FieldRate
	Seconds                         []FieldRate // one entry per second; summed across accounts
	EchoP95, EchoMax                []float64
	EchoCount                       []int
	SlowestTXMS, SlowestRXMS        float64
}
type fieldPlan struct {
	direction string
	rate, rep int
}

func fieldPlans(n int) []fieldPlan {
	var a []fieldPlan
	for rep := 1; rep <= 2; rep++ {
		for _, s := range []string{"upload", "download", "duplex"} {
			a = append(a, fieldPlan{s, 0, rep})
		}
		if n == 8 && rep == 1 {
			for _, rate := range []int{10, 25, 50, 100} {
				a = append(a, fieldPlan{"duplex", rate, rep})
			}
		}
	}
	return a
}

type fieldWorker struct {
	p     *pair
	w, r  []byte
	count int
}

func (w *fieldWorker) body(upload bool, n int) []byte {
	b := w.r
	if upload {
		b = w.w
	}
	const prefix = "X-Probe-Sequence: "
	for k := len(prefix) + 8; k >= len(prefix); k-- {
		b[k] = byte('0' + n%10)
		n /= 10
	}
	return b
}

// Reserve an audit FETCH for each write as well as the write itself.
type fieldBudget struct{ left atomic.Int64 }

func (b *fieldBudget) take(n int64) bool {
	for {
		v := b.left.Load()
		if n > v {
			return false
		}
		if b.left.CompareAndSwap(v, v-n) {
			return true
		}
	}
}

var errFieldBudget = errors.New("capacity payload budget exhausted")

func fieldWindow(ctx context.Context, c Config, l *collector, ws []*fieldWorker, plan fieldPlan, d time.Duration, b *fieldBudget) (row FieldWindow, err error) {
	row = FieldWindow{Workers: len(ws), Repeat: plan.rep, OfferedMbps: plan.rate, Direction: plan.direction, Accounts: make([]FieldRate, 5), Seconds: make([]FieldRate, int((d+time.Second-1)/time.Second))}
	for i := range row.Accounts {
		row.Accounts[i].Account = i
	}
	old := make([]int, len(ws))
	for i, w := range ws {
		old[i] = w.count
	}
	start := time.Now()
	end := start.Add(d)
	row.StartMS = ms(start.Sub(l.start))
	var mu sync.Mutex
	err = parallel(2*len(ws), func(k int) error {
		i := k % len(ws)
		w := ws[i]
		up := k < len(ws)
		if (up && plan.direction == "download") || (!up && plan.direction == "upload") {
			return nil
		}
		for j := 0; time.Now().Before(end); j++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if plan.rate > 0 {
				// Stagger the workers rather than injecting the whole offered load at once.
				due := start.Add(time.Duration(float64(j*len(ws)+i) * fieldSize * 8 / float64(plan.rate*1000000) * float64(time.Second)))
				if !due.Before(end) {
					return sleepContext(ctx, time.Until(end))
				}
				if e := sleepContext(ctx, time.Until(due)); e != nil {
					return e
				}
				if !time.Now().Before(end) {
					break
				}
			}
			cost := int64(fieldSize)
			if up {
				cost *= 2
			}
			if !b.take(cost) {
				return errFieldBudget
			}
			op := time.Now()
			if up {
				seq := w.count + 1
				if e := w.p.append(l, "capacity-append", w.body(true, seq), fieldSize); e != nil {
					return e
				}
				w.count++
			} else {
				seq := 1 + j%old[i]
				if e := w.p.fetch(l, "capacity-fetch", uint32(seq), w.body(false, seq), fieldSize); e != nil {
					return e
				}
			}
			elapsed := time.Since(start)
			duration := ms(time.Since(op))
			mu.Lock()
			a := &row.Accounts[w.p.idx]
			if up {
				a.TX += fieldSize
				row.SlowestTXMS = max(row.SlowestTXMS, duration)
			} else {
				a.RX += fieldSize
				row.SlowestRXMS = max(row.SlowestRXMS, duration)
			}
			bin := int(elapsed / time.Second)
			for len(row.Seconds) <= bin {
				row.Seconds = append(row.Seconds, FieldRate{})
			}
			if up {
				row.Seconds[bin].TX += fieldSize
			} else {
				row.Seconds[bin].RX += fieldSize
			}
			mu.Unlock()
		}
		return nil
	})
	row.WallMS = ms(time.Since(start))
	// Drain is in measured wall time; subsequent independent byte verification is outside it.
	if err == nil {
		err = parallel(len(ws), func(i int) error {
			w := ws[i]
			if old[i] == w.count {
				return nil
			}
			if e := w.p.rd.waitPoll(ctx, uint32(w.count), c); e != nil {
				return e
			}
			for j := old[i] + 1; j <= w.count; j++ {
				if e := fetchMsg(w.p.rd, uint32(j), w.body(false, j)); e != nil {
					return e
				}
			}
			return nil
		})
	}
	row.Result = outcome(err)
	if err == nil {
		for _, a := range row.Accounts {
			row.TXMbps += float64(a.TX) * .008 / row.WallMS
			row.RXMbps += float64(a.RX) * .008 / row.WallMS
		}
	}
	return
}
func fieldLayout(ctx context.Context, c Config, l *collector, b *fieldBudget, n int, d time.Duration, progress func(string)) error {
	ws := make([]*fieldWorker, n)
	defer func() {
		for _, w := range ws {
			if w != nil {
				w.p.close(l)
			}
		}
	}()
	err := parallel(n, func(i int) error {
		p, e := newPair(ctx, c, l, i%5, i, n, "RAWINFRA-"+NewToken(), true)
		if e != nil {
			return e
		}
		body := append([]byte("X-Probe-Sequence: 000000000\r\n"), message(p.folder, 0, fieldSize, c.Encoding)...)
		w := &fieldWorker{p: p, w: body, r: bytes.Clone(body)}
		ws[i] = w
		for j := 1; j <= 4; j++ {
			if !b.take(fieldSize) {
				return errFieldBudget
			}
			if e = appendMsg(p.wr, p.folder, w.body(true, j)); e != nil {
				return e
			}
			w.count++
		}
		return p.rd.waitPoll(ctx, 4, c)
	})
	if err != nil {
		return err
	}
	for _, plan := range fieldPlans(n) {
		progress(fmt.Sprintf("%d workers · %s · offered %d Mbps (0 = unpaced) · repeat %d", n, plan.direction, plan.rate, plan.rep))
		step, cancel := context.WithTimeout(ctx, d+80*time.Second)
		interrupt := context.AfterFunc(step, func() {
			for _, w := range ws {
				w.p.wr.raw.Close()
				w.p.rd.raw.Close()
			}
		})
		w, e := fieldWindow(step, c, l, ws, plan, d, b)
		interrupt()
		cancel()
		l.r.Field = append(l.r.Field, w)
		if e != nil {
			return e
		}
	}
	return nil
}
func classifyField(r *Report, d time.Duration) {
	for i := range r.Field {
		w := &r.Field[i]
		w.Gate = "observation"
		w.EchoCount = make([]int, 5)
		w.EchoP95 = make([]float64, 5)
		w.EchoMax = make([]float64, 5)
		end := w.StartMS + w.WallMS
		echoOK := true
		enough := true
		for a := 0; a < 5; a++ {
			var times []float64
			for _, p := range r.FieldEcho {
				if p.Account != a || p.StartMS < w.StartMS || p.StartMS >= end {
					continue
				}
				if p.Result != "ok" {
					echoOK = false
					continue
				}
				// Attribute the full RTT to the window in which the request started, including slow replies after load stops.
				times = append(times, p.EndMS-p.StartMS)
			}
			slices.Sort(times)
			w.EchoCount[a] = len(times)
			if len(times) < 5 {
				enough = false
			}
			if len(times) > 0 {
				w.EchoP95[a] = quantile(times, .95)
				w.EchoMax[a] = times[len(times)-1]
				if w.EchoP95[a] > fieldP95 {
					echoOK = false
				}
			}
		}
		if w.Direction != "duplex" || w.OfferedMbps != 0 {
			continue
		}
		w.Gate = "incomplete"
		if w.Result != "ok" || w.WallMS < ms(d) || !enough {
			continue
		}
		w.Gate = "miss"
		all := len(w.Accounts) == 5
		for _, a := range w.Accounts {
			all = all && a.TX > 0 && a.RX > 0
		}
		if all && echoOK && min(w.TXMbps, w.RXMbps) >= fieldMbps {
			w.Gate = "pass"
		}
	}
}
func fieldRun(ctx context.Context, c Config, l *collector, d time.Duration, progress func(string)) error {
	var budget fieldBudget
	budget.left.Store(c.BudgetMB * 1000000)
	echoCtx, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	// Stop readers before summarising shared samples. A failed echo leaves capacity measurable.
	var clients []*link
	defer func() {
		stop()
		wg.Wait()
		for _, x := range clients {
			x.close()
		}
		classifyField(&l.r, d)
	}()
	for i := 0; i < 5; i++ {
		q, r := fieldFolders(c, i)
		x, e := open(ctx, c, i, 0, 1, l)
		if e != nil {
			return e
		}
		clients = append(clients, x)
		if e = selectBox(x, r); e != nil {
			l.check(i, "capacity peer readiness", outcome(e), "check READY, token and matching account order")
			return e
		}
		echo := &fieldEcho{x, q, r, 0}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for echoCtx.Err() == nil {
				timer := time.AfterFunc(12*time.Second, func() { x.raw.Close() })
				point, err := echo.ping(ctx, c, l, i)
				timer.Stop()
				l.mu.Lock()
				l.r.FieldEcho = append(l.r.FieldEcho, point)
				l.mu.Unlock()
				if err != nil {
					l.warn(accountLabel(i) + " remote echo: " + outcome(err))
					return
				}
				if sleepContext(echoCtx, 150*time.Millisecond) != nil {
					break
				}
			}
			if ctx.Err() == nil {
				timer := time.AfterFunc(5*time.Second, func() { x.raw.Close() })
				defer timer.Stop()
				if err := appendMsg(x, q, echo.body(-echo.seq-1)); err != nil {
					l.warn(accountLabel(i) + " peer finish: " + outcome(err))
				}
			}
		}()
	}
	progress("Five-account unloaded remote echoes")
	baseline := func(label string) error {
		s := time.Now()
		e := sleepContext(ctx, d)
		l.r.Field = append(l.r.Field, FieldWindow{Direction: label, StartMS: ms(s.Sub(l.start)), WallMS: ms(time.Since(s)), Result: outcome(e)})
		return e
	}
	if e := baseline("idle-before"); e != nil {
		return e
	}
	for _, n := range []int{5, 8} {
		e := fieldLayout(ctx, c, l, &budget, n, d, progress)
		if e != nil {
			l.warn(fmt.Sprintf("%d-worker capacity: %s", n, outcome(e)))
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(e, errFieldBudget) {
				break
			}
		}
	}
	return baseline("idle-after")
}
func fieldText(b *strings.Builder, r Report) {
	if len(r.Field) == 0 && len(r.FieldEcho) == 0 {
		return
	}
	fmt.Fprintln(b, "\nFIVE-ACCOUNT CAPACITY · decimal payload Mbps · remote 64-byte echo")
	for _, w := range r.Field {
		fmt.Fprintf(b, "%d workers %s offered=%d repeat=%d wall=%.2fs TX/RX=%.2f/%.2f Mbps result=%s gate=%s\n", w.Workers, w.Direction, w.OfferedMbps, w.Repeat, w.WallMS/1000, w.TXMbps, w.RXMbps, w.Result, w.Gate)
		for i, n := range w.EchoCount {
			fmt.Fprintf(b, " A%d echoes=%d", i+1, n)
			if n > 0 {
				fmt.Fprintf(b, " p95/max=%.0f/%.0fms", w.EchoP95[i], w.EchoMax[i])
			}
			if i < len(w.Accounts) {
				a := w.Accounts[i]
				fmt.Fprintf(b, " TX/RX=%d/%dB", a.TX, a.RX)
			}
			fmt.Fprintln(b)
		}
		if len(w.Seconds) > 0 {
			fmt.Fprintf(b, " Slowest APPEND/FETCH %.0f/%.0fms. Completion bytes per second TX/RX:", w.SlowestTXMS, w.SlowestRXMS)
			for _, v := range w.Seconds {
				fmt.Fprintf(b, " %d/%d", v.TX, v.RX)
			}
			fmt.Fprintln(b)
		}
	}
	for _, n := range []int{5, 8} {
		for _, direction := range []string{"upload", "download", "duplex"} {
			var tx, rx []float64
			for _, w := range r.Field {
				if w.Workers == n && w.Direction == direction && w.OfferedMbps == 0 && w.Result == "ok" {
					tx = append(tx, w.TXMbps)
					rx = append(rx, w.RXMbps)
				}
			}
			if len(tx) == 2 {
				fmt.Fprintf(b, "%d workers %s · lower verified TX/RX across two repeats: %.2f/%.2f Mbps\n", n, direction, slices.Min(tx), slices.Min(rx))
			}
		}
		pass, miss, seen := 0, 0, 0
		for _, w := range r.Field {
			if w.Workers == n && w.Direction == "duplex" && w.OfferedMbps == 0 {
				seen++
				if w.Gate == "pass" {
					pass++
				}
				if w.Gate == "miss" {
					miss++
				}
			}
		}
		verdict := "incomplete"
		if miss > 0 {
			verdict = "miss"
		} else if pass == 2 && seen == 2 {
			verdict = "pass"
		}
		fmt.Fprintf(b, "Five-account field gate · %d workers · %s (%d/2 passed)\n", n, verdict, pass)
	}
	fmt.Fprintln(b, "Raw remote echoes · account/start ms/end ms/result")
	for _, p := range r.FieldEcho {
		fmt.Fprintf(b, "A%d %.3f %.3f %s\n", p.Account+1, p.StartMS, p.EndMS, p.Result)
	}
}
