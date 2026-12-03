package mailstream

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"itom.local/mailstream/v160"
)

func compactIOPair(t *testing.T, ctx context.Context, cfg MailAccount, serverRegistry *v160.Registry, serverOwner *compactMailbox) (*compactSessionIO, *compactSessionIO) {
	t.Helper()
	return compactIOPairGrant(t, ctx, cfg, serverRegistry, serverOwner, cfg.ID)
}

func compactIOPairGrant(t *testing.T, ctx context.Context, cfg MailAccount, serverRegistry *v160.Registry, serverOwner *compactMailbox, grant string) (*compactSessionIO, *compactSessionIO) {
	t.Helper()
	cr := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
	cw := compactOwner(t, ctx, cfg, cr, true)
	psk := bytes.Repeat([]byte{0x62}, 32)
	c, err := beginCompactClient(ctx, cw, "a7K9", psk)
	compactMust(t, err)
	s, err := acceptCompactBootstrap(ctx, serverOwner, c.out.Folder, psk)
	compactMust(t, err)
	compactMust(t, c.sendReady(ctx))
	compactMust(t, s.confirmReady(ctx, func(v160.Key) ([]byte, func(), error) { return []byte(grant), func() {}, nil }))
	compactMust(t, c.finishReady(ctx, func(b []byte) error {
		if string(b) != grant {
			return v160.ErrProtocol
		}
		return nil
	}))
	newIO := func(c *compactCandidate, r *v160.Registry, client bool) *compactSessionIO {
		io, err := newCompactSessionIO(c, compactOwner(t, ctx, cfg, r, client), compactOwner(t, ctx, cfg, r, client), compactOwner(t, ctx, cfg, r, client))
		compactMust(t, err)
		return io
	}
	return newIO(c, cr, true), newIO(s, serverRegistry, false)
}

func TestRC5CompactSessionIOInterleavedRotation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	server := compactOwner(t, ctx, accounts[0], r, false)
	c, s := compactIOPair(t, ctx, accounts[0], r, server)
	if _, err := newCompactSessionIO(c.candidate, c.candidate.owner, c.lanes[1].writer, c.lanes[1].reader); !errors.Is(err, v160.ErrConflict) {
		t.Fatal("same socket accepted as independent role", err)
	}
	var sent [2][2]uint64
	var got [2][2]uint64
	apply := func(peer int) func([]v160.Frame) error {
		return func(fs []v160.Frame) error {
			if len(fs) != 1 {
				return v160.ErrProtocol
			}
			f := fs[0]
			lane := 0
			if f.Kind == v160.Data {
				lane = 1
				if f.Stream != 1 || !bytes.Equal(f.Payload, []byte{byte(peer), byte(f.Offset)}) {
					return v160.ErrProtocol
				}
			} else if f.Kind != v160.Ping {
				return v160.ErrProtocol
			}
			if f.Offset != got[peer][lane] {
				t.Fatalf("peer%d lane%d: offset %d want %d", peer, lane, f.Offset, got[peer][lane])
			}
			got[peer][lane]++
			return nil
		}
	}
	endpoints := []*compactSessionIO{c, s}
	// Each direction and lane crosses its own rotation boundary, with real
	// receipt messages sharing CONTROL capacity and a single cipher sequence.
	for round := 0; round < 800; round++ {
		for peer, io := range endpoints {
			for lane := 0; lane < 2; lane++ {
				if sent[peer][lane] >= 400 {
					continue
				}
				off := sent[peer][lane]
				f := v160.Frame{Kind: v160.Ping, Offset: off}
				if lane == 1 {
					f = v160.Frame{Kind: v160.Data, Stream: 1, Offset: off, Payload: []byte{byte(1 - peer), byte(off)}}
				}
				seq, err := io.send(ctx, []v160.Frame{f})
				if errors.Is(err, v160.ErrCapacity) && seq == 0 {
					continue
				}
				compactMust(t, err)
				sent[peer][lane]++
			}
		}
		for peer, io := range endpoints {
			for range 3 {
				progress, err := io.poll(ctx, apply(peer))
				compactMust(t, err)
				if !progress {
					break
				}
			}
		}
		if got == [2][2]uint64{{400, 400}, {400, 400}} && sent == got {
			break
		}
	}
	if got != [2][2]uint64{{400, 400}, {400, 400}} || sent != got {
		t.Fatal("interleaved progress stalled", sent, got)
	}
	for round := 0; round < 100; round++ {
		for peer, io := range endpoints {
			_, err := io.poll(ctx, apply(peer))
			compactMust(t, err)
		}
		cn, _ := c.channel.Pending()
		sn, _ := s.channel.Pending()
		if cn == 0 && sn == 0 && c.lanes[0].transition == nil && c.lanes[1].transition == nil && s.lanes[0].transition == nil && s.lanes[1].transition == nil {
			break
		}
	}
	for _, io := range endpoints {
		if n, b := io.channel.Pending(); n != 0 || b != 0 {
			t.Fatal("reliable records leaked", n, b)
		}
		for _, l := range io.lanes {
			if l.out.Folder.Slot == 0 || l.transition != nil || l.in.folder.Slot == 0 {
				t.Fatal("lane did not rotate/drain", l.out.Folder, l.in.folder)
			}
		}
		compactMust(t, io.retire(ctx))
	}
}

func TestRC5CompactSessionIOTwoDeviceIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	server := compactOwner(t, ctx, accounts[0], r, false)
	c1, s1 := compactIOPair(t, ctx, accounts[0], r, server)
	c2, s2 := compactIOPair(t, ctx, accounts[0], r, server)
	if c1.candidate.lease.Key == c2.candidate.lease.Key {
		t.Fatal("device identity collision")
	}
	for i, pair := range [][2]*compactSessionIO{{c1, s1}, {c2, s2}} {
		_, err := pair[0].send(ctx, []v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte{byte(i)}}})
		compactMust(t, err)
		seen := false
		_, err = pair[1].poll(ctx, func(fs []v160.Frame) error {
			seen = len(fs) == 1 && bytes.Equal(fs[0].Payload, []byte{byte(i)})
			if !seen {
				return v160.ErrConflict
			}
			return nil
		})
		compactMust(t, err)
		if !seen {
			t.Fatal("device data not received")
		}
	}
	compactMust(t, c1.retire(ctx))
	compactMust(t, s1.retire(ctx))
	_, err := s2.send(ctx, []v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("other device still alive")}})
	compactMust(t, err)
	seen := false
	_, err = c2.poll(ctx, func(fs []v160.Frame) error {
		seen = len(fs) == 1 && string(fs[0].Payload) == "other device still alive"
		if !seen {
			return v160.ErrConflict
		}
		return nil
	})
	compactMust(t, err)
	if !seen {
		t.Fatal("closing device one interrupted device two")
	}
	compactMust(t, c2.retire(ctx))
	compactMust(t, s2.retire(ctx))
}

func TestRC5CompactSessionIOMultipathGrantAndReceipts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 4)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	server := compactOwner(t, ctx, accounts[0], r, false)
	grant := accounts[0].ID + "," + accounts[1].ID + "," + accounts[2].ID
	c, s := compactIOPairGrant(t, ctx, accounts[0], r, server, grant)
	add := func(io *compactSessionIO, cfg MailAccount) error {
		r := io.candidate.owner.registry
		client := io.candidate.owner.client
		return io.addAccount(compactOwner(t, ctx, cfg, r, client), compactOwner(t, ctx, cfg, r, client), compactOwner(t, ctx, cfg, r, client), compactOwner(t, ctx, cfg, r, client), false)
	}
	for _, io := range []*compactSessionIO{c, s} {
		for _, cfg := range accounts[1:3] {
			compactMust(t, add(io, cfg))
		}
		if err := add(io, accounts[3]); !errors.Is(err, v160.ErrConflict) {
			t.Fatal("unauthorized account accepted", err)
		}
		if err := add(io, accounts[1]); !errors.Is(err, v160.ErrConflict) {
			t.Fatal("duplicate physical account accepted", err)
		}
	}
	var repaired uint64
	for peer, io := range []*compactSessionIO{c, s} {
		for n := 0; n < 30; n++ {
			seq, err := io.send(ctx, []v160.Frame{{Kind: v160.Data, Stream: 1, Offset: uint64(n), Payload: []byte{byte(1 - peer), byte(n)}}})
			compactMust(t, err)
			if peer == 0 && n == 0 {
				repaired = seq
			}
		}
	}
	// A repair can travel over a different authorized physical account. Its
	// original immutable record must not create a second application delivery.
	before, ok := c.channel.Repair(repaired)
	if !ok {
		t.Fatal("lost pending record")
	}
	compactMust(t, c.repair(ctx, repaired))
	after, ok := c.channel.Repair(repaired)
	if !ok || !bytes.Equal(before, after) {
		t.Fatal("repair changed ciphertext")
	}
	var seen [2][30]bool
	apply := func(peer int) func([]v160.Frame) error {
		return func(fs []v160.Frame) error {
			if len(fs) != 1 || fs[0].Kind != v160.Data || fs[0].Stream != 1 || fs[0].Offset >= 30 || !bytes.Equal(fs[0].Payload, []byte{byte(peer), byte(fs[0].Offset)}) {
				return v160.ErrProtocol
			}
			if seen[peer][fs[0].Offset] {
				t.Fatal("duplicate application delivery")
			}
			seen[peer][fs[0].Offset] = true
			return nil
		}
	}
	for range 80 {
		for peer, io := range []*compactSessionIO{c, s} {
			_, err := io.poll(ctx, apply(peer))
			compactMust(t, err)
		}
		cn, _ := c.channel.Pending()
		sn, _ := s.channel.Pending()
		if cn == 0 && sn == 0 {
			break
		}
	}
	for peer, io := range []*compactSessionIO{c, s} {
		for _, ok := range seen[peer] {
			if !ok {
				t.Fatal("missing application delivery", peer)
			}
		}
		if n, b := io.channel.Pending(); n != 0 || b != 0 || len(io.pending) != 0 {
			t.Fatal("receipt leak", n, b, len(io.pending))
		}
		for i := 1; i < len(io.lanes); i += 2 {
			l := &io.lanes[i]
			if l.sent == 0 || l.delivered == 0 || l.flight != 0 || l.receiptRTT <= 0 {
				t.Fatal("no directional receipt evidence", i, l.sent, l.delivered, l.flight, l.receiptRTT)
			}
		}
		compactMust(t, io.retire(ctx))
	}
}

func TestRC5CompactBatchPartialAcceptance(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	c, s := compactIOPair(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false))
	link := &compactApplicationLink{io: c}
	var work []compactApplicationWork
	for n := range 3 {
		wire, seq, err := c.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Offset: uint64(n), Payload: []byte{byte(n)}}})
		compactMust(t, err)
		work = append(work, compactApplicationWork{seq: seq, wire: wire, class: 2})
	}
	compactMust(t, link.publish(ctx, work))
	proof, err := c.lanes[1].writer.registry.Proof(c.lanes[1].out)
	compactMust(t, err)
	if proof.Messages != 1 || proof.Confirmed != 1 {
		t.Fatal("batch was not one physical publication", proof.Messages, proof.Confirmed)
	}
	var applied [3]int
	blocked := true
	apply := func(fs []v160.Frame) error {
		if len(fs) != 1 || fs[0].Offset >= 3 {
			return v160.ErrProtocol
		}
		n := int(fs[0].Offset)
		if n == 1 && blocked {
			return v160.ErrCapacity
		}
		applied[n]++
		return nil
	}
	_, err = s.poll(ctx, apply)
	compactMust(t, err)
	_, err = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
	compactMust(t, err)
	if applied != [3]int{1, 0, 0} || c.channel.HasPending(work[0].seq) || !c.channel.HasPending(work[1].seq) {
		t.Fatal("partial acceptance lost or invented receipt", applied)
	}
	blocked = false
	for range 10 {
		_, err = s.poll(ctx, apply)
		compactMust(t, err)
		_, err = c.poll(ctx, func([]v160.Frame) error { return v160.ErrProtocol })
		compactMust(t, err)
		if n, _ := c.channel.Pending(); n == 0 {
			break
		}
	}
	if n, _ := c.channel.Pending(); n != 0 || applied != [3]int{1, 1, 1} {
		t.Fatal("batch retry violated exact-once", n, applied)
	}
	compactMust(t, c.retire(ctx))
	compactMust(t, s.retire(ctx))
}

func TestCompactProbeTracesWriterWaitTransitions(t *testing.T) {
	io := &compactSessionIO{
		lanes:      []compactIOLane{{writer: &compactMailbox{id: "a01"}}},
		writerBusy: make(map[int]compactWriterWork),
	}
	probe := newCompactProbes()
	var waitReason string
	for i, work := range []compactWriterWork{compactWriterApplication, compactWriterApplication, compactWriterApplication, compactWriterMaintenance} {
		io.writerBusy[0] = work
		if i == 2 {
			io.lanes[0].publicationClass = compactFeedbackClass
		}
		if err := probe.publish(context.Background(), io, 0, v160.AccountPing, 7, time.Time{}, &waitReason); !errors.Is(err, v160.ErrCapacity) {
			t.Fatalf("blocked writer returned %v", err)
		}
	}
	events := io.probeEvents.snapshot()
	if len(events) != 3 || events[0].Stage != "wait_application_append" || events[0].WriterClass != "control" ||
		events[1].Stage != "wait_application_append" || events[1].WriterClass != "stream_credit" ||
		events[2].Stage != "wait_mailbox_maintenance" || events[2].WriterClass != "" || events[2].ID != 7 {
		t.Fatalf("unexpected probe waits: %+v", events)
	}
}

func TestCompactControlCleanupUsesIdleDataWriter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	owner := compactOwner(t, ctx, accounts[0], r, false)
	client, _ := compactIOPair(t, ctx, accounts[0], r, owner)
	lane := &client.lanes[0]
	transition, err := prepareCompactTransition(ctx, lane.writer, lane.out)
	compactMust(t, err)
	compactMust(t, transition.announce(ctx, client.channel))

	// Model an already authenticated SlotAck from the peer. Keep the
	// CONTROL writer occupied while the idle DATA role audits the old slot.
	transition.acknowledged = true
	lane.out, lane.transition = transition.next, transition
	wake := make(chan struct{}, 1)
	client.maintenance = newCompactAsyncMaintenance(ctx, client, wake)
	defer client.maintenance.stop()
	client.writerBusy[0] = compactWriterApplication
	client.maintenance.cleanup(0)
	if client.writerBusy[1] != compactWriterMaintenance {
		t.Fatal("idle DATA writer was not reserved for control cleanup")
	}
	select {
	case <-wake:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err = client.maintenance.collect()
	compactMust(t, err)
	if client.writerBusy[0] != compactWriterApplication || client.writerBusy[1] != compactWriterIdle || lane.transition != nil {
		t.Fatal("cleanup failed to preserve the live CONTROL operation")
	}
	name, err := transition.old.Folder.Name()
	compactMust(t, err)
	compactMust(t, lane.writer.verifyAbsent(name))
}

func TestCompactWriterReopensBeforeUnsentAppend(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1)
	registry := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	owner := compactOwner(t, ctx, accounts[0], registry, false)
	client, _ := compactIOPair(t, ctx, accounts[0], registry, owner)
	client.roster = &liveRoster{configs: map[string]MailAccount{accounts[0].ID: accounts[0]}}
	link := &compactApplicationLink{io: client}
	writer := newCompactAsyncWriters(ctx, link)
	defer writer.stop()
	wire, seq, err := client.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("verified payload")}})
	compactMust(t, err)
	work := []compactApplicationWork{{seq: seq, wire: wire, class: compactBulkClass}}
	job, err := link.preparePublication(ctx, work, nil)
	compactMust(t, err)
	old := job.path.writer.currentPipe()
	defer job.path.writer.close()
	old.close()

	writer.publish(job)
	if !job.reopened || !errors.Is(job.err, v160.ErrCapacity) || len(job.res) != 0 || job.path.writer.currentPipe() == old {
		t.Fatalf("unsent write failed to reconnect: %v", job.err)
	}
	work[0].reopened = true
	retry, err := link.preparePublication(ctx, work, nil)
	compactMust(t, err)
	writer.publish(retry)
	compactMust(t, retry.err)
	usage, err := retry.path.writer.registry.Usage(retry.path.out)
	compactMust(t, err)
	if len(retry.res) != 1 || usage.Messages != 1 || usage.Uncertain != 0 || !bytes.Equal(job.body, retry.body) {
		t.Fatalf("retry changed record identity or charged an unstarted APPEND: %+v", usage)
	}
}
