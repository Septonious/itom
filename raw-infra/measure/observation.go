// Observations in a row share the submitting endpoint's monotonic clock.
package measure

import (
	"context"
	"fmt"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

type Publication struct {
	Account, Sequence, Bytes                           int
	Method, Condition                                  string
	StartMS                                            float64
	LastEmptyMS, SeenMS, TagMS, BodyMS, SeenMinusTagMS *float64
	Polls                                              int
	Append, Observe, Verify                            string
}

func durationMS(d time.Duration) *float64 { v := ms(d); return &v }

// Run the writer and the independent observer concurrently. FETCH may finish
// before APPEND receives tagged OK. Never subtract times from different hosts.
func publication(ctx context.Context, c Config, l *collector, p *pair, seq, size int, method string, condition ...string) error {
	b := message(p.folder, seq, size, c.Encoding)
	var idle *imapclient.IdleCommand
	var err error
	if method == "IDLE" {
		p.rd.drainEvents()
		idle, err = p.rd.c.Idle()
		if err != nil {
			return err
		}
	}
	start := time.Now()
	row := Publication{Account: p.idx, Sequence: seq, Bytes: size, Method: method, StartMS: ms(start.Sub(l.start)), Verify: "not reached"}
	if len(condition) > 0 {
		row.Condition = condition[0]
	}
	// A lost notification is an observation timeout. Other stages keep their own lifetime.
	step, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	stopReader := context.AfterFunc(step, func() { p.rd.raw.Close() })
	defer stopReader()
	type tag struct {
		elapsed time.Duration
		err     error
	}
	done := make(chan tag, 1)
	go func() { e := p.append(l, "visibility-append-tag", b, size); done <- tag{time.Since(start), e} }()
	if idle != nil {
	loop:
		for {
			select {
			case <-step.Done():
				err = step.Err()
				break loop
			case count := <-p.rd.events:
				if count >= uint32(seq) {
					break loop
				}
			}
		}
	} else {
		for {
			var found *imap.SearchData
			row.Polls++
			issued := time.Since(start)
			found, err = p.rd.c.Search(&imap.SearchCriteria{}, nil).Wait()
			if err != nil || len(found.AllSeqNums()) >= seq {
				break
			}
			row.LastEmptyMS = durationMS(issued)
			if err = sleepContext(step, time.Duration(c.PollMS)*time.Millisecond); err != nil {
				break
			}
		}
	}
	if step.Err() != nil {
		err = step.Err()
	}
	if err == nil {
		row.SeenMS = durationMS(time.Since(start))
	}
	row.Observe = outcome(err)
	l.add(Sample{Phase: "visibility-" + method, Account: p.idx, Parallel: 1, PayloadBytes: int64(size), MS: ms(time.Since(start)), Result: row.Observe})
	if idle != nil {
		ce := p.rd.timed(l, "idle-done", 1, 0, p.idx, 0, 0, func() error {
			if e := idle.Close(); e != nil {
				return e
			}
			return idle.Wait()
		})
		if err == nil {
			err = ce
		}
	}
	if err == nil {
		err = p.fetch(l, "visibility-verify", uint32(seq), b, size)
		row.Verify = outcome(err)
		if err == nil {
			row.BodyMS = durationMS(time.Since(start))
		}
	}
	t := <-done
	row.Append = outcome(t.err)
	if t.err == nil {
		row.TagMS = durationMS(t.elapsed)
	}
	if row.SeenMS != nil && row.TagMS != nil {
		d := *row.SeenMS - *row.TagMS
		row.SeenMinusTagMS = &d
	}
	l.mu.Lock()
	l.r.Publications = append(l.r.Publications, row)
	l.mu.Unlock()
	if err != nil {
		return err
	}
	return t.err
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func visibilitySweep(ctx context.Context, c Config, l *collector, idx int, sizes []int, method string) error {
	p, e := newPair(ctx, c, l, idx, 0, 1, "RAWINFRA-"+NewToken(), true)
	if e != nil {
		return e
	}
	defer p.close(l)
	if method == "IDLE" && !p.rd.caps.Has(imap.CapIdle) {
		l.check(idx, "IDLE", "unsupported", "absent from authenticated CAPABILITY")
		return nil
	}
	seq := 0
	for _, size := range sizes {
		for j := 0; j < c.Samples; j++ {
			seq++
			if e := publication(ctx, c, l, p, seq, size, method); e != nil {
				return e
			}
		}
	}
	return nil
}

type Check struct {
	Account             int
	Name, State, Detail string
}

func (l *collector) check(a int, name, state, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.r.Checks = append(l.r.Checks, Check{a, name, state, detail})
}
func (l *collector) endpointFact(a int, name, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := Check{a, name, "observed", detail}
	for _, v := range l.r.Checks {
		if v == k {
			return
		}
	}
	l.r.Checks = append(l.r.Checks, k)
}
func (l *collector) needsCaps(a int, pre bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if pre {
		return len(l.r.PreAuth[a]) == 0
	}
	return len(l.r.Capabilities[a]) == 0
}
func (l *collector) saveCaps(a int, pre bool, caps imap.CapSet) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if pre {
		l.r.PreAuth[a] = capNames(caps)
	} else {
		l.r.Capabilities[a] = capNames(caps)
	}
}
func stage(ctx context.Context, l *collector, a int, name string, limit time.Duration, fn func(context.Context) error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	sub, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	err := fn(sub)
	if sub.Err() != nil {
		err = sub.Err()
	}
	l.check(a, name, outcome(err), "")
	if err != nil {
		l.warn(fmt.Sprintf("%s · %s · %s", accountLabel(a), name, outcome(err)))
	}
	return err
}
