package imap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

const consumerWindow = 4 * feedbackUnit

// One local test account. The first stream's consumer is stalled while
// the other consumes three windows. Each full batch has a missing head
// until the fourth publication. The reader reconstructs the test order
// independently. These files and stdout are trusted test evidence only.
type fixtureBatch struct {
	stream int
	first  int
	order  []int
}

func consumerBatches() []fixtureBatch {
	return []fixtureBatch{
		{0, 0, []int{1, 3, 2, 0}},
		{1, 0, []int{3, 2, 1, 0}},
		{1, 4, []int{1, 2, 3, 0}},
		{1, 8, []int{2, 3, 1, 0}},
		{0, 4, []int{0}},
	}
}

func (f processFixture) fixtureBlock(stream, index int) []byte {
	msg := fixtureText(1+stream*10+index, feedbackUnit)
	if f.Reverse {
		// Keep the reverse bodies distinct even when the numeric UID repeats.
		body := msg[len(msg)-feedbackUnit:]
		copy(body, bytes.ToUpper(body))
	}
	return msg
}

type consumptionProof struct {
	Refs     []Reference
	Consumed [2]uint64
	Used     uint64
}

func (f processFixture) checkConsumption(t *testing.T, b *session.ReceiveBuffer, base uint64, stream, n int) {
	t.Helper()
	at := int(base + b.Status().Consumed)
	buf := make([]byte, n)
	if got, err := b.Read(buf); err != nil || got != n {
		t.Fatalf("read %d/%d: %v", got, n, err)
	}
	sink, err := os.OpenFile(outputs[stream], os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	assertProcessOK(t, err)
	st, err := sink.Stat()
	assertProcessOK(t, err)
	if st.Size() != int64(at) {
		t.Fatal("wrong application frontier")
	}
	_, err = sink.Write(buf)
	assertProcessOK(t, err)
	assertProcessOK(t, sink.Sync())
	assertProcessOK(t, sink.Close())
	for len(buf) > 0 {
		msg := f.fixtureBlock(stream, at/feedbackUnit)
		body := msg[len(msg)-feedbackUnit+at%feedbackUnit:]
		k := min(len(body), len(buf))
		if !bytes.Equal(buf[:k], body[:k]) {
			t.Fatal("wrong application bytes")
		}
		buf, at = buf[k:], at+k
	}
}

func observeConsumer(t *testing.T, role string) {
	f, m := localFixtureInput(t)
	budget, err := session.NewReceiveBudget(2 * consumerWindow)
	assertProcessOK(t, err)
	var buffers [2]*session.ReceiveBuffer
	for i := range buffers {
		buffers[i], err = session.NewReceiveBuffer(consumerWindow, 4, budget)
		assertProcessOK(t, err)
	}
	if _, err := session.NewReceiveBuffer(1, 1, budget); err != session.ErrBudget {
		t.Fatal("overcommitted receiver")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cursor := Reference{Mailbox: f.slot().Folder, Validity: f.Validity}
	out := json.NewEncoder(os.Stdout)
	var base [2]uint64
	var held []Reference
	report := func(refs []Reference) {
		t.Helper()
		p := consumptionProof{Refs: refs, Used: budget.Used()}
		var queued uint64
		for i, b := range buffers {
			s := b.Status()
			p.Consumed[i] = base[i] + s.Consumed
			queued += s.Queued
		}
		if queued != p.Used || budget.Committed() != 2*consumerWindow {
			t.Fatal("receiver accounting")
		}
		assertProcessOK(t, out.Encode(p))
	}
	restarted := role == "resume"
	if restarted {
		saved := restoreConsumer(t, ctx, f, m, buffers[0])
		base, cursor = saved.Consumed, saved.Cursor
		// A replacement has no knowledge of the last report's delivery.
		report(nil)
		if base[0] < feedbackUnit {
			f.checkConsumption(t, buffers[0], base[0], 0, 1)
			report(nil)
		}
	}
	for batch, g := range consumerBatches() {
		if restarted && batch < 4 {
			continue
		}
		var refs []Reference
		b := buffers[g.stream]
		for _, delta := range g.order {
			var next Reference
			var msg []byte
			for {
				next, msg, err = m.ReadNext(ctx, cursor)
				if !errors.Is(err, ErrNoMessage) {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(2 * time.Millisecond):
				}
			}
			assertProcessOK(t, err)
			index := g.first + delta
			if next.Mailbox != cursor.Mailbox || next.Validity != cursor.Validity || next.UID <= cursor.UID ||
				!bytes.Equal(msg, f.fixtureBlock(g.stream, index)) {
				t.Fatal("unexpected mailbox evidence")
			}
			body := msg[len(msg)-feedbackUnit:]
			for _, want := range []uint64{feedbackUnit, 0} {
				if n, err := b.Insert(uint64(index*feedbackUnit)-base[g.stream], body); err != nil || n != want {
					t.Fatal("duplicate or missing bytes", n, err)
				}
			}
			before, used := b.Status(), budget.Used()
			bad := []byte{body[0] ^ 1}
			if added, err := b.Insert(uint64(index*feedbackUnit)-base[g.stream], bad); err != session.ErrConflict || added != 0 || b.Status() != before || budget.Used() != used {
				t.Fatal("conflicting byte changed the receive window")
			}
			if delta != 0 {
				if n, err := b.Read(make([]byte, 1)); n != 0 || err != session.ErrGap {
					t.Fatal("read past gap")
				}
			}
			cursor = next
			refs = append(refs, next)
		}
		if b.Status().Contiguous != consumerWindow {
			t.Fatal("missing contiguous bytes")
		}
		if g.stream == 1 {
			if budget.Used() != 2*consumerWindow {
				t.Fatal("missing stalled stream")
			}
			f.checkConsumption(t, b, base[1], 1, consumerWindow)
		} else if batch != 0 {
			f.checkConsumption(t, b, base[0], 0, consumerWindow)
		}
		if batch == 0 {
			held = refs
		}
		report(refs)
		if batch == 3 {
			for i, n := range []int{feedbackUnit - 1, 1} {
				f.checkConsumption(t, buffers[0], base[0], 0, n)
				if role != "normal" && i == consumerBoundary(role) {
					// UID 4 holds block zero. At 1,024 it has been fully consumed.
					saved := savedConsumer{Held: held[:len(held)-i], Cursor: cursor, Consumed: [2]uint64{buffers[0].Status().Consumed, buffers[1].Status().Consumed}}
					if !saved.valid(f) {
						t.Fatal("invalid saved state")
					}
					saveConsumer(t, saved)
					if reportsBeforeExit(role) {
						report(nil)
					}
					os.Exit(consumerExit)
				}
				report(nil)
			}
		}
	}
	if _, _, err := m.ReadNext(ctx, cursor); !errors.Is(err, ErrNoMessage) {
		t.Fatal("unexpected tail", err)
	}
	for i, b := range buffers {
		assertProcessOK(t, b.Finish([2]uint64{5 * feedbackUnit, 12 * feedbackUnit}[i]-base[i]))
		if _, err := b.Read(make([]byte, 1)); err != io.EOF {
			t.Fatal("missing EOF")
		}
		b.Reset()
	}
	if budget.Used() != 0 || budget.Committed() != 0 {
		t.Fatal("receiver leaked credit")
	}
}

func TestConsumerPressure(t *testing.T) {
	if len(os.Args) == 4 && os.Args[2] == "--" {
		switch role := os.Args[3]; role {
		case "normal", "before", "after", "before-grant", "after-grant", "resume":
			observeConsumer(t, role)
		default:
			t.Fatal("unexpected test mode")
		}
		return
	}
	for _, role := range []string{"normal", "before", "after", "before-grant", "after-grant"} {
		t.Run(role, func(t *testing.T) { runConsumer(t, role) })
	}
}

func publishToConsumer(t *testing.T, ctx context.Context, f processFixture, m *Mailbox, readRaw func(*consumptionProof) error) int {
	t.Helper()
	const unit = feedbackUnit
	slot := f.slot()
	file := filepath.Join(t.TempDir(), processDB)
	store, err := retention.OpenDiskStore(file, processAccount, processLimits(), true, time.Second)
	assertProcessOK(t, err)
	defer func() {
		if store != nil {
			if e := store.Close(); e != nil {
				t.Error(e)
			}
		}
	}()
	ledger := store.Ledger()
	assertProcessOK(t, ledger.Open(slot))
	var credits [2]*session.SendCredit
	for i := range credits {
		credits[i], err = session.NewSendCredit(consumerWindow)
		assertProcessOK(t, err)
	}
	flight, err := conductor.NewWriterFlight(1, 0, conductor.Config{Accounts: 1, Unit: unit, Ceiling: consumerWindow, Target: 200 * time.Millisecond})
	assertProcessOK(t, err)
	dir := estimate.Upload
	if f.Reverse {
		dir = estimate.Download
	}
	w, err := flight.BindWriter(1, dir, 0, 0)
	assertProcessOK(t, err)
	assertProcessOK(t, w.SetReady(true, 0))
	clock := time.Now()
	now := func() time.Duration { return time.Since(clock) }
	denied := 0
	deny := func() {
		t.Helper()
		before := credits[0].Status()
		if _, err := credits[0].Reserve(unit); err != session.ErrCredit || credits[0].Status() != before {
			t.Fatal("unearned send credit")
		}
		denied++
	}
	// A progress report can be repeated on either side of the next
	// reservation. Reapply it to the real credit ledger and require a no-op.
	repeats := 0
	readProof := func(p *consumptionProof) error {
		for {
			*p = consumptionProof{}
			if err := readRaw(p); err != nil {
				return err
			}
			prior := credits[0].Status()
			if len(p.Refs) != 0 || p.Consumed[0] != prior.Consumed {
				return nil
			}
			if repeats != 0 || (prior.Consumed != unit-1 && prior.Consumed != unit) || p.Used != consumerWindow-prior.Consumed || p.Consumed[1] != 3*consumerWindow {
				t.Fatal("invalid repeated progress", p)
			}
			for i, c := range credits {
				before := c.Status()
				assertProcessOK(t, c.Consumed(p.Consumed[i]))
				if c.Status() != before {
					t.Fatal("duplicate report changed send credit")
				}
			}
			repeats++
		}
	}
	var published [2]uint64
	var literals uint64
	for batch, g := range consumerBatches() {
		c := credits[g.stream]
		n := uint64(len(g.order) * unit)
		if at, err := c.Reserve(n); err != nil || at != uint64(g.first*unit) {
			t.Fatal("reservation", at, err)
		}
		type pending struct {
			ref    Reference
			record uint64
			ticket conductor.Ticket
		}
		var outstanding []pending
		for _, delta := range g.order {
			msg := f.fixtureBlock(g.stream, g.first+delta)
			k, retry, err := flight.BeginAvailable(1, dir, 0, unit, now())
			if err == conductor.ErrBusy && retry != 0 {
				time.Sleep(time.Until(clock.Add(retry)))
				k, _, err = flight.BeginAvailable(1, dir, 0, unit, now())
			}
			assertProcessOK(t, err)
			id, err := ledger.Reserve(slot, uint64(len(msg)), false)
			assertProcessOK(t, err)
			tag, err := m.Append(ctx, slot.Folder, msg)
			assertProcessOK(t, err)
			assertProcessOK(t, ledger.Confirm(slot, id, uint32(tag.UID)))
			assertProcessOK(t, flight.WriterDone(k, true, now()))
			literals += uint64(len(msg))
			outstanding = append(outstanding, pending{tag, id, k})
		}
		published[g.stream] += n
		assertProcessOK(t, c.Published(published[g.stream]))
		before := c.Status()
		ahead := published[g.stream] + 1
		if c.Received(ahead) != session.ErrProgress || c.Consumed(ahead) != session.ErrProgress ||
			c.Published(ahead) != session.ErrProgress || before != c.Status() {
			t.Fatal("invented credit")
		}
		var p consumptionProof
		assertProcessOK(t, readProof(&p))
		if len(p.Refs) != len(outstanding) {
			t.Fatal("missing evidence")
		}
		want := [2]uint64{0, published[1]}
		if batch == 4 {
			want[0] = published[0]
		}
		if p.Consumed != want || p.Used != published[0]-want[0] {
			t.Fatal("unexpected frontier", p)
		}
		// Validate the entire test observation before changing either ledger.
		for i, x := range outstanding {
			if p.Refs[i] != x.ref {
				t.Fatal("wrong reader reference")
			}
		}
		snap := ledger.Snapshot()
		x := outstanding[0]
		if !errors.Is(ledger.Receive(slot, x.record, uint32(x.ref.UID)+1), retention.ErrEvidence) ||
			!reflect.DeepEqual(snap, ledger.Snapshot()) {
			t.Fatal("wrong UID changed persistence")
		}
		for _, x := range outstanding {
			assertProcessOK(t, ledger.Receive(slot, x.record, uint32(x.ref.UID)))
			assertProcessOK(t, flight.Finish(x.ticket, now(), estimate.Measured))
			if flight.Finish(x.ticket, now(), estimate.Measured) != conductor.ErrTicket {
				t.Fatal("duplicate credit")
			}
		}
		assertProcessOK(t, c.Received(published[g.stream]))
		for i, x := range credits {
			assertProcessOK(t, x.Consumed(p.Consumed[i]))
		}
		if batch < 4 {
			deny()
		}
		if batch == 3 {
			for _, n := range []uint64{unit - 1, unit} {
				var partial consumptionProof
				assertProcessOK(t, readProof(&partial))
				if len(partial.Refs) != 0 || partial.Consumed != [2]uint64{n, published[1]} || partial.Used != consumerWindow-n {
					t.Fatal("invalid partial consumption", partial)
				}
				assertProcessOK(t, credits[0].Consumed(n))
				assertProcessOK(t, credits[0].Consumed(0))
				if credits[0].Status().Available != n {
					t.Fatal("credit rollback")
				}
				if n < unit {
					deny()
				}
			}
		}
	}
	for i, c := range credits {
		n := [2]uint64{5 * unit, 12 * unit}[i]
		if c.Status() != (session.SendStatus{Reserved: n, Published: n, Received: n, Consumed: n, Available: consumerWindow}) {
			t.Fatal("sender accounting", c.Status())
		}
	}
	assertProcessOK(t, w.Retire(now()))
	state := ledger.Snapshot()
	assertProcessOK(t, store.Close())
	store = nil
	store, err = retention.OpenDiskStore(file, processAccount, processLimits(), false, time.Second)
	assertProcessOK(t, err)
	if !reflect.DeepEqual(state, store.Ledger().Snapshot()) {
		t.Fatal("reopen lost evidence")
	}
	audit, err := m.ReviewRetention(ctx, store.Ledger(), processAccount, slot)
	assertProcessOK(t, err)
	if audit != (retention.Review{Both: retention.Charge{Records: 17, Bytes: literals}, Visible: 17}) || denied != 5 {
		t.Fatal("incomplete accounting", audit, denied)
	}
	t.Logf("CONSUMER verified=%d useful=%d literal=%d denials=%d", audit.Visible, published[0]+published[1], literals, denied)
	return repeats
}
