package imap

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// Local synthetic text only. The receiver knows the fixture offsets and
// independently discovers each UID. No stream metadata is sent on the wire.
func TestStreamTLSOutOfOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const total = 128 + 384 + 512 + 192 + 64
	lengths := []uint64{128, 384, 512, 192, 64}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	credit, err := session.NewSendCredit(total)
	check(err)
	budget, err := session.NewReceiveBudget(total)
	check(err)
	receiver, err := session.NewReceiveBuffer(total, 4, budget)
	check(err)
	defer receiver.Reset()
	var application []byte
	for i, n := range lengths {
		off, err := credit.Reserve(n)
		check(err)
		if off != uint64(len(application)) {
			t.Fatal("noncontiguous application credit")
		}
		line := append(bytes.Repeat([]byte{byte('a' + i)}, 62), '\r', '\n')
		application = append(application, bytes.Repeat(line, int(n/64))...)
	}
	flight, err := conductor.NewWriterFlight(1, 0, conductor.Config{Accounts: 2, Unit: 1024, Ceiling: 2048, Target: 200 * time.Millisecond})
	check(err)
	var routes [2]fixturePair
	var tickets [2]conductor.StreamGrant
	var ids [2]uint64
	var messages [2][]byte
	// Separate TLS fixtures. Both mailboxes can legally assign the same
	// numeric UID. Each lookup stays on its original physical ledger.
	for i := range routes {
		cfg, _ := tlsFixture(t)
		routes[i] = flightPair(t, cfg)
		w, err := flight.BindWriter(1, estimate.Upload, i, 0)
		check(err)
		check(w.SetReady(true, 0))
	}
	starts := [3]int{0, 1024, total}
	for i, p := range routes {
		msg := sizeExperimentMessage(application[starts[i]:starts[i+1]], i)
		messages[i] = msg
		ids[i], err = p.ledger.Reserve(p.slot, uint64(len(msg)), false)
		check(err)
		at := time.Duration(i) * 10 * time.Millisecond
		g, _, err := flight.BeginStream(1, estimate.Upload, i, lengths, at)
		check(err)
		if g.Writes != 3-i || g.Bytes != uint64(starts[i+1]-starts[i]) || g.Ticket.Path() != i {
			t.Fatal("incorrect grant", g)
		}
		tickets[i] = g
		lengths = lengths[g.Writes:]
		ref, err := p.writer.Append(ctx, p.slot.Folder, msg)
		check(err)
		if ref.Validity != p.slot.Validity || ref.Mailbox != p.slot.Folder {
			t.Fatal("wrong generation")
		}
		check(p.ledger.Confirm(p.slot, ids[i], uint32(ref.UID)))
		check(flight.WriterDone(g.Ticket, true, at+time.Millisecond))
		check(credit.Published(uint64(starts[i+1])))
	}
	for _, i := range []int{1, 0} {
		p := routes[i]
		ref, msg, err := p.reader.ReadNext(ctx, Reference{Mailbox: p.slot.Folder, Validity: p.slot.Validity})
		check(err)
		if !bytes.Equal(msg, messages[i]) {
			t.Fatal("content mismatch")
		}
		_, body, ok := bytes.Cut(msg, []byte("\r\n\r\n"))
		if !ok {
			t.Fatal("missing text")
		}
		n, err := receiver.Insert(uint64(starts[i]), body)
		check(err)
		if n != tickets[i].Bytes {
			t.Fatal("new bytes", n)
		}
		dup, err := receiver.Insert(uint64(starts[i]), body)
		check(err)
		if dup != 0 {
			t.Fatal("duplicate delivery")
		}
		check(p.ledger.Receive(p.slot, ids[i], uint32(ref.UID)))
		check(flight.Finish(tickets[i].Ticket, time.Duration(100-i)*time.Millisecond, estimate.Measured))
		if i == 1 {
			if _, err := receiver.Read(make([]byte, 1)); !errors.Is(err, session.ErrGap) {
				t.Fatal("delivered past missing prefix", err)
			}
		}
	}
	check(credit.Received(total))
	check(receiver.Finish(total))
	if credit.Status().Available != 0 || budget.Used() != total {
		t.Fatal("premature release")
	}
	plan, err := flight.Tick(1, conductor.MinTick)
	check(err)
	if v := plan.Directions[estimate.Upload]; v.Verified != 2 || v.VerifiedBytes != total || v.InFlight != 0 {
		t.Fatal(v)
	}
	dst := make([]byte, total)
	consumed := 0
	for _, size := range []int{101, 517, total - 618} {
		n, err := receiver.Read(dst[consumed : consumed+size])
		check(err)
		if n != size {
			t.Fatal("short read", n)
		}
		consumed += n
		check(credit.Consumed(uint64(consumed)))
		if budget.Used() != uint64(total-consumed) || credit.Status().Available != uint64(consumed) {
			t.Fatal("incorrect partial credit")
		}
	}
	if _, err := receiver.Read(dst); err != io.EOF || !bytes.Equal(dst, application) {
		t.Fatal("reconstruction", err)
	}
}

func TestStreamTLSUncertainCommand(t *testing.T) {
	var commits atomic.Int32
	cfg, _ := tlsFixtureWith(t, func(s imapserver.Session) imapserver.Session {
		return appendFault{s, &commits, func() bool { return true }}
	})
	p := flightPair(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	msg := fixtureText(9, 1024)
	if _, err := p.ledger.Reserve(p.slot, uint64(len(msg)), false); err != nil {
		t.Fatal(err)
	}
	f, err := conductor.NewWriterFlight(1, 0, conductor.Config{Accounts: 1, Unit: 1024, Ceiling: 1024, Target: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	w, err := f.BindWriter(1, estimate.Upload, 0, 0)
	if err != nil || w.SetReady(true, 0) != nil {
		t.Fatal("bind", err)
	}
	sizes := []uint64{128, 512, 384}
	g, _, err := f.BeginStream(1, estimate.Upload, 0, sizes, 0)
	if err != nil || g.Writes != len(sizes) {
		t.Fatal(g, err)
	}
	_, err = p.writer.Append(ctx, p.slot.Folder, msg)
	if !errors.Is(err, ErrAppendUncertain) || commits.Load() != 1 {
		t.Fatal("missing fault", err)
	}
	if f.WriterDone(g.Ticket, false, time.Millisecond) != nil || f.Finish(g.Ticket, 2*time.Millisecond, estimate.Ambiguous) != nil {
		t.Fatal("unable to settle")
	}
	if _, _, err = f.BeginStream(1, estimate.Upload, 0, sizes, 100*time.Millisecond); err != conductor.ErrBusy {
		t.Fatal("failed worker reused", err)
	}
	plan, err := f.Tick(1, conductor.MinTick)
	v := plan.Directions[estimate.Upload]
	records := p.ledger.Snapshot().Generations[0].Records
	if err != nil || v.Verified != 0 || v.VerifiedBytes != 0 || v.Ambiguous != 1 || len(records) != 1 ||
		records[0].Bytes != uint64(len(msg)) || records[0].Terminal || records[0].Received {
		t.Fatal("uncertain publication credited", v, records, err)
	}
}
