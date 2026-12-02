package mailstream

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"itom.local/mailstream/v160"
)

func admissionBatch(t testing.TB, channel *v160.ReliableChannel) []compactApplicationWork {
	t.Helper()
	payload := bytes.Repeat([]byte{0x42}, v160.MaxData)
	var batch []compactApplicationWork
	for i := 0; i < 11; i++ {
		wire, seq, err := channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Offset: uint64(i * len(payload)), Payload: payload}})
		if err != nil {
			t.Fatal(err)
		}
		batch = append(batch, compactApplicationWork{class: compactBulkClass, seq: seq, wire: wire, payloadBytes: len(payload)})
	}
	return batch
}

func TestCompactPublicationSurvivesBusyWriter(t *testing.T) {
	ctx := t.Context()
	accounts, _ := applicationMailServer(t, true, false)
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	client, server := compactIOPair(t, ctx, accounts[0], reg, compactOwner(t, ctx, accounts[0], reg, false))
	link := &compactApplicationLink{io: client}
	batch := admissionBatch(t, client.channel)
	client.writerBusy = map[int]compactWriterWork{1: compactWriterApplication}
	for range 3 {
		if job, err := link.preparePublication(ctx, batch, nil); job != nil || !errors.Is(err, v160.ErrCapacity) {
			t.Fatalf("busy writer admitted the batch: job=%v error=%v", job != nil, err)
		}
	}
	// A receipt may arrive while these immutable records await admission.
	received, err := server.channel.Receive(batch[0].wire, func([]v160.Frame) error { return nil })
	compactMust(t, err)
	receipt, _, err := server.channel.Feedback([]uint64{received.Sequence})
	compactMust(t, err)
	_, err = client.channel.Receive(receipt, nil)
	compactMust(t, err)
	delete(client.writerBusy, 1)
	job, err := link.preparePublication(ctx, batch, nil)
	compactMust(t, err)
	records, err := v160.Unpack(job.body)
	compactMust(t, err)
	if len(records) != len(batch)-1 || job.lane != 1 {
		t.Fatalf("admitted %d records on lane %d", len(records), job.lane)
	}
	for i, wire := range records {
		if !bytes.Equal(wire, batch[i+1].wire) {
			t.Fatalf("record %d changed before admission", i)
		}
	}
}

func BenchmarkCompactBusyBulkAdmission(b *testing.B) {
	key, psk := v160.Key{User: "abcd", Session: 1}, bytes.Repeat([]byte{7}, 32)
	initiator, hello, err := v160.Begin(key, psk)
	if err != nil {
		b.Fatal(err)
	}
	_, reply, err := v160.Accept(key, psk, hello)
	if err != nil {
		b.Fatal(err)
	}
	cipher, err := initiator.Finish(reply)
	if err != nil {
		b.Fatal(err)
	}
	io := &compactSessionIO{lanes: make([]compactIOLane, 16), writerBusy: make(map[int]compactWriterWork), channel: v160.NewReliableChannel(cipher)}
	for lane := 1; lane < len(io.lanes); lane += 2 {
		io.writerBusy[lane] = compactWriterApplication
	}
	link := &compactApplicationLink{io: io}
	batch := admissionBatch(b, io.channel)
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if job, err := link.preparePublication(ctx, batch, nil); job != nil || !errors.Is(err, v160.ErrCapacity) {
			b.Fatal(err)
		}
	}
}
