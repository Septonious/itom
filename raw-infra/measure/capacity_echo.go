package measure

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/emersion/go-imap/v2"
)

// Each account gets an independent, single-socket echo session at each endpoint.
// Scoping the folder names by index makes a different account ordering fail closed.
type fieldEcho struct {
	link     *link
	req, rep string
	seq      int
}

func fieldFolders(c Config, idx int) (string, string) {
	p := fmt.Sprintf("RAWINFRA-%s-F%d", c.Token, idx+1)
	return p + "-Q", p + "-R"
}
func (e *fieldEcho) body(seq int) []byte { return message(e.req, seq, 64, "ascii") }
func fieldPeer(ctx context.Context, c Config, l *collector, progress func(string)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	links := make([]*fieldEcho, len(c.Accounts))
	for idx := range c.Accounts {
		x, err := open(ctx, c, idx, 0, 1, l)
		if err != nil {
			return err
		}
		defer x.close()
		q, r := fieldFolders(c, idx)
		for _, folder := range []string{q, r} {
			if err = x.c.Create(folder, nil).Wait(); err != nil {
				return err
			}
			defer func() {
				if err := x.c.Delete(folder).Wait(); err != nil {
					l.warn(accountLabel(idx) + " · peer scratch cleanup incomplete")
				}
			}()
		}
		if err = selectBox(x, q); err != nil {
			return err
		}
		if x.caps.Has(imap.CapUnselect) {
			defer func() { _ = x.c.Unselect().Wait() }()
		}
		links[idx] = &fieldEcho{x, q, r, 0}
	}
	progress("READY: all five capacity echo accounts are listening")
	return parallel(len(links), func(i int) error {
		e := links[i]
		err := func() error {
			for seq := 1; ctx.Err() == nil; seq++ {
				if err := e.link.waitPoll(ctx, uint32(seq), c); err != nil {
					return err
				}
				part := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: 1024}}
				rows, err := e.link.c.Fetch(imap.SeqSetNum(uint32(seq)), &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{part}}).Collect()
				if err != nil {
					return err
				}
				if len(rows) != 1 || len(rows[0].BodySection) != 1 {
					return errIntegrity
				}
				b := rows[0].BodySection[0].Bytes
				if bytes.Equal(b, e.body(-seq)) {
					return nil
				}
				if !bytes.Equal(b, e.body(seq)) {
					return errIntegrity
				}
				if err = appendMsg(e.link, e.rep, b); err != nil {
					return err
				}
			}
			return ctx.Err()
		}()
		if err != nil {
			cancel()
		}
		return err
	})
}

type EchoPoint struct {
	Account        int
	StartMS, EndMS float64
	Result         string
}

func (e *fieldEcho) ping(ctx context.Context, c Config, l *collector, idx int) (point EchoPoint, err error) {
	start := time.Now()
	point.Account = idx
	point.StartMS = ms(start.Sub(l.start))
	defer func() { point.EndMS = ms(time.Since(l.start)); point.Result = outcome(err) }()
	e.seq++
	b := e.body(e.seq)
	if err = appendMsg(e.link, e.req, b); err != nil {
		return
	}
	if err = e.link.waitPoll(ctx, uint32(e.seq), c); err != nil {
		return
	}
	err = fetchMsg(e.link, uint32(e.seq), b)
	return
}
