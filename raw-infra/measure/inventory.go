package measure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
)

func probeCheck(l *collector, idx int, x *link, name string, supported bool, fn func() (string, error)) {
	if !supported {
		l.check(idx, name, "unsupported", "capability absent")
		return
	}
	var detail string
	e := x.timed(l, name, 1, 0, idx, 0, 0, func() error { var e error; detail, e = fn(); return e })
	l.check(idx, name, outcome(e), detail)
	if e != nil {
		l.warn(fmt.Sprintf("%s %s: %s", accountLabel(idx), name, outcome(e)))
	}
}

// These commands need authentication but no writable scratch mailbox.
func sessionInventory(ctx context.Context, c Config, l *collector, idx int) error {
	x, e := open(ctx, c, idx, 0, 1, l)
	if e != nil {
		return e
	}
	defer x.close()
	caps := x.caps
	probeCheck(l, idx, x, "namespace", caps.Has(imap.CapNamespace), func() (string, error) {
		ns, e := x.c.Namespace().Wait()
		if e != nil {
			return "", e
		}
		var delims []string
		for _, d := range ns.Personal {
			delims = append(delims, fmt.Sprintf("%q", d.Delim))
		}
		return fmt.Sprintf("personal=%d shared=%d other=%d delimiters=%s", len(ns.Personal), len(ns.Shared), len(ns.Other), strings.Join(delims, ",")), nil
	})
	probeCheck(l, idx, x, "quota", caps.Has(imap.CapQuota), func() (string, error) {
		roots, e := x.c.GetQuotaRoot("INBOX").Wait()
		if e != nil {
			return "", e
		}
		var parts []string
		for _, root := range roots {
			for r, v := range root.Resources {
				parts = append(parts, fmt.Sprintf("%s usage=%d limit=%d", r, v.Usage, v.Limit))
			}
		}
		if len(parts) == 0 {
			return "no quota resource returned", nil
		}
		return strings.Join(parts, ", ") + " (STORAGE units are 1024 bytes)", nil
	})
	for j := 0; j < c.Samples; j++ {
		probeCheck(l, idx, x, "noop", true, func() (string, error) { return "", x.c.Noop().Wait() })
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}

func inventory(ctx context.Context, c Config, l *collector, idx int, p *pair) error {
	caps := p.wr.caps
	limit, hasLimit := caps.AppendLimit()
	probeCheck(l, idx, p.wr, "append-limit", hasLimit, func() (string, error) {
		if limit == nil {
			s, e := p.wr.c.Status(p.folder, &imap.StatusOptions{AppendLimit: true}).Wait()
			if e != nil {
				return "", e
			}
			limit = s.AppendLimit
		}
		if limit == nil {
			return "no finite limit reported for owned folder", nil
		}
		return fmt.Sprintf("%d bytes", *limit), nil
	})
	probeCheck(l, idx, p.wr, "mailbox-status", true, func() (string, error) {
		s, e := p.wr.c.Status(p.folder, &imap.StatusOptions{NumMessages: true, UIDValidity: true, UIDNext: true, HighestModSeq: caps.Has(imap.CapCondStore), Size: caps.Has(imap.CapStatusSize)}).Wait()
		if e != nil {
			return "", e
		}
		d := fmt.Sprintf("UIDVALIDITY=%d UIDNEXT=%d", s.UIDValidity, s.UIDNext)
		if s.NumMessages != nil {
			d += fmt.Sprintf(" MESSAGES=%d", *s.NumMessages)
		}
		if s.Size != nil {
			d += fmt.Sprintf(" SIZE=%d", *s.Size)
		}
		if s.HighestModSeq != 0 {
			d += fmt.Sprintf(" HIGHESTMODSEQ=%d", s.HighestModSeq)
		}
		return d, nil
	})
	for j := 0; j < c.Samples; j++ {
		if e := p.rd.timed(l, "empty-search", 1, 0, idx, 0, 0, func() error { _, e := p.rd.c.Search(&imap.SearchCriteria{}, nil).Wait(); return e }); e != nil {
			return e
		}
	}
	// Measure writable selection, UID correspondence and scoped reclamation only
	// on the folder just created by this process.
	selected, e := p.wr.c.Select(p.folder, nil).Wait()
	if e != nil {
		return e
	}
	if caps.Has(imap.CapUnselect) {
		defer func() { _ = p.wr.c.Unselect().Wait() }()
	}
	body := message(p.folder, 1, 512, "base64")
	var appended *imap.AppendData
	e = p.wr.timed(l, "uid-append", 1, 0, idx, 512, len(body), func() error { var e error; appended, e = appendData(p.wr, p.folder, body); return e })
	if e != nil {
		return e
	}
	if e = p.rd.waitPoll(ctx, 1, c); e != nil {
		return e
	}
	got, e := p.rd.c.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{UID: true}).Collect()
	if e != nil {
		return e
	}
	if len(got) != 1 || got[0].UID == 0 {
		return errors.New("missing UID")
	}
	uid := got[0].UID
	if appended.UID == 0 {
		if caps.Has(imap.CapUIDPlus) {
			l.check(idx, "APPENDUID", "unavailable", "server returned no UID")
		} else {
			l.check(idx, "APPENDUID", "unsupported", "capability absent")
		}
	} else {
		if appended.UIDValidity != selected.UIDValidity || appended.UID != uid {
			return errIntegrity
		}
		l.check(idx, "APPENDUID", "verified", fmt.Sprintf("UIDVALIDITY=%d UID=%d matches independent reader", selected.UIDValidity, uid))
	}
	probeCheck(l, idx, p.rd, "uid-fetch-verify", true, func() (string, error) { return "", fetchSet(p.rd, imap.UIDSetNum(uid), body) })
	probeCheck(l, idx, p.wr, "uid-store-expunge", caps.Has(imap.CapUIDPlus), func() (string, error) {
		_, e := p.wr.c.Store(imap.UIDSetNum(uid), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Collect()
		if e != nil {
			return "", e
		}
		_, e = p.wr.c.UIDExpunge(imap.UIDSetNum(uid)).Collect()
		if e != nil {
			return "", e
		}
		s, e := p.wr.c.Status(p.folder, &imap.StatusOptions{NumMessages: true}).Wait()
		if e != nil {
			return "", e
		}
		if s.NumMessages == nil || *s.NumMessages != 0 {
			return "", errors.New("missing cleanup confirmation")
		}
		return "scoped deletion confirmed by STATUS", nil
	})
	return nil
}

func accountIndices(c Config) []int {
	a := make([]int, len(c.Accounts))
	for i := range a {
		a[i] = i
	}
	return a
}

// Paired echo requires a real second endpoint. The local two-leg measurement
// below uses two independent socket pairs on this device and is labeled accordingly.
func localEcho(ctx context.Context, c Config, l *collector, idx int) error {
	req, e := newPair(ctx, c, l, idx, 0, 1, "RAWINFRA-"+NewToken(), true)
	if e != nil {
		return e
	}
	defer req.close(l)
	rep, e := newPair(ctx, c, l, idx, 1, 1, "RAWINFRA-"+NewToken(), true)
	if e != nil {
		return e
	}
	defer rep.close(l)
	seq := 0
	for _, size := range c.Sizes {
		for j := 0; j < c.Samples; j++ {
			seq++
			b := message(req.folder, seq, size, c.Encoding)
			e = req.wr.timed(l, "same-device-two-leg-echo", 1, 0, idx, size, len(b), func() error {
				if e := appendMsg(req.wr, req.folder, b); e != nil {
					return e
				}
				if e := req.rd.waitPoll(ctx, uint32(seq), c); e != nil {
					return e
				}
				if e := fetchMsg(req.rd, uint32(seq), b); e != nil {
					return e
				}
				if e := appendMsg(rep.wr, rep.folder, b); e != nil {
					return e
				}
				if e := rep.rd.waitPoll(ctx, uint32(seq), c); e != nil {
					return e
				}
				return fetchMsg(rep.rd, uint32(seq), b)
			})
			if e != nil {
				return e
			}
		}
	}
	return nil
}

// Keep the same authenticated connection quiet and recheck it after a measured
// interval. This establishes survival over this interval only.
func quiet(ctx context.Context, c Config, l *collector, idx int, d time.Duration) error {
	x, e := open(ctx, c, idx, 0, 1, l)
	if e != nil {
		return e
	}
	defer x.close()
	start := time.Now()
	if e = sleepContext(ctx, d); e != nil {
		return e
	}
	l.check(idx, "quiet interval", "observed", fmt.Sprintf("%.1f ms without probe commands", ms(time.Since(start))))
	return x.timed(l, "first-noop-after-quiet", 1, 0, idx, 0, 0, func() error { return x.c.Noop().Wait() })
}
