// A narrow, unselected IMAP connection for choosing the exact literal syntax.
// The regular IMAP library verifies each resulting message on an independent
// TLS session. This connection sends only LOGIN, CAPABILITY and scratch APPEND.
package measure

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
)

type literalWriter struct {
	conn   *tls.Conn
	reader *bufio.Reader
	caps   imap.CapSet
}

func (w *literalWriter) response(tag string, continuation bool) error {
	for i := 0; i < 256; i++ {
		b, e := w.reader.ReadSlice('\n')
		if e != nil {
			return e
		}
		fields := strings.Fields(string(b))
		if len(fields) == 0 {
			return errors.New("empty protocol line")
		}
		switch {
		case fields[0] == "+":
			if continuation {
				return nil
			}
			return errors.New("unexpected continuation")
		case fields[0] == "*" && len(fields) > 1 && strings.EqualFold(fields[1], "BYE"):
			return io.EOF
		case fields[0] == "*" && len(fields) > 1 && strings.EqualFold(fields[1], "CAPABILITY"):
			for _, s := range fields[2:] {
				switch strings.ToUpper(s) {
				case "IMAP4REV2":
					w.caps[imap.CapIMAP4rev2] = struct{}{}
				case "IMAP4REV1":
					w.caps[imap.CapIMAP4rev1] = struct{}{}
				default:
					w.caps[imap.Cap(strings.ToUpper(s))] = struct{}{}
				}
			}
		case fields[0] == tag && len(fields) > 1:
			if continuation || !strings.EqualFold(fields[1], "OK") {
				return errors.New("IMAP command rejected")
			}
			return nil
		}
	}
	return errors.New("excess response lines")
}

func (w *literalWriter) login(a Account) error {
	line, e := w.reader.ReadSlice('\n')
	if e != nil {
		return e
	}
	if !bytes.HasPrefix(bytes.ToUpper(line), []byte("* OK")) {
		return errors.New("unexpected IMAP greeting")
	}
	if _, e = fmt.Fprintf(w.conn, "L LOGIN {%d}\r\n", len(a.User)); e != nil {
		return e
	}
	if e = w.response("L", true); e != nil {
		return e
	}
	if _, e = fmt.Fprintf(w.conn, "%s {%d}\r\n", a.User, len(a.Password)); e != nil {
		return e
	}
	if e = w.response("L", true); e != nil {
		return e
	}
	if _, e = io.WriteString(w.conn, a.Password+"\r\n"); e != nil {
		return e
	}
	if e = w.response("L", false); e != nil {
		return e
	}
	if _, e = io.WriteString(w.conn, "C CAPABILITY\r\n"); e != nil {
		return e
	}
	return w.response("C", false)
}

func (w *literalWriter) append(folder string, body []byte, binary, nonSync bool) (*float64, error) {
	marker := ""
	if binary {
		marker = "~"
	}
	plus := ""
	if nonSync {
		plus = "+"
	}
	st := time.Now()
	if _, e := fmt.Fprintf(w.conn, "A APPEND %s %s{%d%s}\r\n", folder, marker, len(body), plus); e != nil {
		return nil, e
	}
	var cont *float64
	if !nonSync {
		if e := w.response("A", true); e != nil {
			return nil, e
		}
		cont = durationMS(time.Since(st))
	}
	if _, e := w.conn.Write(body); e != nil {
		return cont, e
	}
	if _, e := io.WriteString(w.conn, "\r\n"); e != nil {
		return cont, e
	}
	return cont, w.response("A", false)
}

func literalTests(ctx context.Context, c Config, l *collector, idx int) error {
	x, e := open(ctx, c, idx, 0, 1, l)
	if e != nil {
		return e
	}
	p := &pair{wr: x, idx: idx, n: 1, folder: "RAWINFRA-" + NewToken()}
	defer p.close(l)
	if e = x.c.Create(p.folder, nil).Wait(); e != nil {
		return e
	}
	p.owned = true
	if e = selectBox(x, p.folder); e != nil {
		return e
	}
	tc, raw, stop, e := dialTLS(ctx, c, idx, 0, 1, l)
	if e != nil {
		return e
	}
	defer func() { stop(); raw.Close() }()
	w := literalWriter{conn: tc, reader: bufio.NewReaderSize(tc, 32768), caps: imap.CapSet{}}
	if e = w.login(c.Accounts[idx]); e != nil {
		return e
	}
	seq := uint32(0)
	// Test below and above the 4096-octet LITERAL- boundary. LITERAL+ and
	// literal8 are independent capabilities.
	for _, spec := range []struct {
		name         string
		size         int
		binary, plus bool
	}{
		{"sync-small", 512, false, false}, {"non-sync-small", 512, false, true}, {"sync-large", 8192, false, false}, {"non-sync-large", 8192, false, true}, {"binary-literal8", 512, true, false},
	} {
		b := message(p.folder, int(seq)+1, spec.size, "base64")
		var payload []byte
		if spec.binary {
			if !w.caps.Has(imap.CapBinary) {
				l.check(idx, spec.name, "unsupported", "BINARY absent")
				continue
			}
			payload = make([]byte, spec.size)
			for i := range payload {
				payload[i] = byte(i)
			}
			b = append([]byte("From: probe@example.invalid\r\nMIME-Version: 1.0\r\nContent-Type: application/octet-stream\r\nContent-Transfer-Encoding: binary\r\n\r\n"), payload...)
		}
		if spec.plus && !(w.caps.Has(imap.CapLiteralPlus) || len(b) <= 4096 && w.caps.Has(imap.CapLiteralMinus)) {
			l.check(idx, spec.name, "unsupported", "non-synchronizing literal unavailable at this size")
			continue
		}
		st := time.Now()
		tx, rx := raw.tx.Load(), raw.rx.Load()
		cont, err := w.append(p.folder, b, spec.binary, spec.plus)
		l.add(Sample{Phase: "literal-" + spec.name, Parallel: 1, Account: idx, PayloadBytes: int64(spec.size), MessageBytes: int64(len(b)), MS: ms(time.Since(st)), WireTX: raw.tx.Load() - tx, WireRX: raw.rx.Load() - rx, Result: outcome(err)})
		if cont != nil {
			l.add(Sample{Phase: "literal-continuation", Parallel: 1, Account: idx, MessageBytes: int64(len(b)), MS: *cont, Result: "ok"})
		}
		if err != nil {
			l.check(idx, spec.name, outcome(err), "could not confirm APPEND")
			return err
		}
		seq++
		if err = x.waitPoll(ctx, seq, c); err != nil {
			return err
		}
		if spec.binary {
			section := &imap.FetchItemBinarySection{Part: []int{1}, Peek: true}
			rs, e := x.c.Fetch(imap.SeqSetNum(seq), &imap.FetchOptions{BinarySection: []*imap.FetchItemBinarySection{section}}).Collect()
			err = e
			if err == nil && (len(rs) != 1 || !bytes.Equal(rs[0].FindBinarySection(section), payload)) {
				err = errIntegrity
			}
		} else {
			err = fetchMsg(x, seq, b)
		}
		l.check(idx, spec.name, outcome(err), fmt.Sprintf("%d literal bytes, independent FETCH verification", len(b)))
		if err != nil {
			return err
		}
	}
	return nil
}
