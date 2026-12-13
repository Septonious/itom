package field

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"time"

	"itom.local/engine/carrier/imap"
	"itom.local/engine/estimate"
)

// The invitation and final receipt carry no sample. Every other publication
// acknowledges the exact preceding UID and challenges the opposite endpoint.
const final = 2*rounds + 3

func size(seq int) int {
	if seq < 3 || seq == final {
		return 0
	}
	return [...]int{64, 1400, 16384, maxPayload}[(seq-3)/2%4]
}

// Only the fixed corpus is accepted. No untrusted message fields are parsed.
// Short ASCII lines avoid provider-dependent binary encodings.
func payload(seq int) []byte {
	p := make([]byte, size(seq))
	for i := range p {
		p[i] = byte('!' + (i+seq)%90)
	}
	return p
}

func (t *trial) message(seq int, ack uint32) []byte {
	mac := hmac.New(sha256.New, t.key)
	fmt.Fprintf(mac, "%s/%d/%d/", t.binding, seq, ack)
	p := payload(seq)
	mac.Write(p)
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: ITOM trial <field@example.invalid>\r\nSubject: ITOM field %d\r\nX-ITOM-Receipt: %x\r\n\r\n", seq, mac.Sum(nil))
	for len(p) > 0 {
		n := min(76, len(p))
		b.Write(p[:n])
		b.WriteString("\r\n")
		p = p[n:]
	}
	return b.Bytes()
}

type publication struct {
	id, end uint64
	uid     uint32
}

func (t *trial) publish(ctx context.Context, seq int) error {
	msg := t.message(seq, uint32(t.cursor.UID))
	n := uint64(size(seq))
	var p publication
	if n > 0 {
		off, err := t.tx.Reserve(n)
		if err != nil {
			return err
		}
		p.end = off + n
	}
	id, err := t.store.Ledger().Reserve(t.slot, uint64(len(msg)), n == 0)
	if err != nil {
		return err
	}
	p.id = id
	start := time.Now()
	ref, err := t.writer.Append(ctx, t.slot.Folder, msg)
	elapsed := time.Since(start)
	if n > 0 {
		s := &t.report.Samples[len(t.report.Samples)-1]
		s.Literal = len(msg)
		s.Append = elapsed
	}
	if err != nil || ref.Validity != t.slot.Validity || ref.Mailbox != t.slot.Folder || ref.UID == 0 {
		t.report.Status = "uncertain APPEND, review required"
		if err != nil {
			return err
		}
		return invalid
	}
	t.report.Sent += len(msg)
	p.uid = uint32(ref.UID)
	t.report.Status = "commit APPEND tag"
	if err = t.store.Ledger().Confirm(t.slot, p.id, p.uid); err != nil {
		return err
	}
	if n > 0 {
		if err = t.tx.Published(p.end); err != nil {
			return err
		}
	}
	t.pending = p
	return nil
}

// Waiting for the operator is deliberately separate from measured samples.
func (t *trial) receive(ctx context.Context, seq int, interval time.Duration) error {
	for {
		ref, body, err := t.reader.ReadNextWait(ctx, t.cursor, interval)
		t.report.Reads++
		if errors.Is(err, imap.ErrNoMessage) {
			continue
		}
		if err != nil {
			return err
		}
		t.report.Fetched += len(body)
		if ref.UID <= t.cursor.UID || ref.Mailbox != t.cursor.Mailbox || ref.Validity != t.cursor.Validity ||
			!hmac.Equal(body, t.message(seq, t.pending.uid)) {
			t.report.Status = "unexpected body, sequence or receipt"
			return invalid
		}
		if n := size(seq); n > 0 {
			// The exact body check has matched all payload bytes, including CRLF.
			// Deliver the actual received corpus to the bounded application buffer.
			_, lines, ok := bytes.Cut(body, []byte("\r\n\r\n"))
			if !ok {
				return invalid
			}
			data := bytes.ReplaceAll(lines, []byte("\r\n"), nil)
			added, e := t.rx.Insert(t.consumed, data)
			if e != nil || added != uint64(n) {
				return invalid
			}
			read, e := t.rx.Read(data)
			if e != nil || read != n || !bytes.Equal(data, payload(seq)) {
				return invalid
			}
			t.consumed += added
			t.report.Consumed += n
		}
		t.cursor = ref
		return nil
	}
}

func (t *trial) acknowledge() error {
	p := t.pending
	if err := t.store.Ledger().Receive(t.slot, p.id, p.uid); err != nil {
		return err
	}
	if p.end != 0 {
		if err := t.tx.Received(p.end); err != nil {
			return err
		}
		if err := t.tx.Consumed(p.end); err != nil {
			return err
		}
	}
	t.pending = publication{}
	return nil
}

func (t *trial) exchange(ctx context.Context) error {
	// Exchange a ready pair before measuring. The invitation wait, login and
	// operator reaction must not enter the first RTT or be silently discarded.
	seq := 3
	if t.peer {
		t.report.Status = "waiting for phone"
		wait, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := t.receive(wait, 1, 500*time.Millisecond)
		cancel()
		if err != nil {
			return err
		}
		if err = t.acknowledge(); err != nil {
			return err
		}
		seq = 4
	}
	warm := seq - 2
	t.report.Status = "ready exchange"
	if err := t.publish(ctx, warm); err != nil {
		return err
	}
	ready, stop := context.WithTimeout(ctx, timeout)
	err := t.receive(ready, warm+1, 100*time.Millisecond)
	stop()
	if err != nil {
		return err
	}
	if err := t.acknowledge(); err != nil {
		return err
	}
	t.report.Armed = time.Since(t.clock)
	for ; seq < final; seq += 2 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.round(ctx, seq); err != nil {
			return err
		}
	}
	t.report.Status = "application completion"
	if err := t.rx.Finish(t.consumed); err != nil {
		return err
	}
	if _, err := t.rx.Read(make([]byte, 1)); err != io.EOF {
		return invalid
	}
	if !t.peer {
		t.report.Status = "final receipt"
		return t.publish(ctx, final)
	}
	return nil
}

func (t *trial) round(ctx context.Context, seq int) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	t.report.Status = "flight admission"
	ticket, err := t.flight.Begin(1, t.direction, 0, uint64(size(seq)), start.Sub(t.clock))
	if err != nil {
		return err
	}
	t.report.Samples = append(t.report.Samples, Sample{Sequence: seq, Payload: size(seq), Reply: size(seq + 1)})
	s := &t.report.Samples[len(t.report.Samples)-1]
	t.report.Status = "reservation and APPEND"
	err = t.publish(ctx, seq)
	if err == nil {
		t.report.Status = "verified reply"
		err = t.receive(ctx, seq+1, 40*time.Millisecond)
	}
	now := time.Now()
	outcome := estimate.Measured
	if err == nil {
		s.RTT = now.Sub(start)
	} else if errors.Is(err, context.DeadlineExceeded) {
		outcome = estimate.Timeout
	} else {
		outcome = estimate.Ambiguous
	}
	finish := t.flight.Finish(ticket, now.Sub(t.clock), outcome)
	accepted, foldErr := t.timing.Fold(estimate.Observation{Generation: 1, Direction: t.direction, Kind: estimate.VerifiedDelivery, Phase: estimate.Loaded, Sequence: uint64(seq), At: now.Sub(t.clock), Duration: s.RTT, Outcome: outcome, LiteralBytes: uint64(s.Literal)})
	if err != nil {
		return err
	}
	t.report.Status = "settling receipt"
	if finish != nil || !accepted || foldErr != nil {
		return invalid
	}
	return t.acknowledge()
}
