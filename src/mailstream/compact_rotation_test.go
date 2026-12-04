package mailstream

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

type rotationAuditCommands struct {
	examine, search, unselect atomic.Int64
}

type rotationAuditObserver struct {
	imapserver.Session
	commands *rotationAuditCommands
}

func (s rotationAuditObserver) Select(name string, options *imap.SelectOptions) (*imap.SelectData, error) {
	if options != nil && options.ReadOnly {
		s.commands.examine.Add(1)
	}
	return s.Session.Select(name, options)
}

func (s rotationAuditObserver) Search(kind imapserver.NumKind, criteria *imap.SearchCriteria, options *imap.SearchOptions) (*imap.SearchData, error) {
	s.commands.search.Add(1)
	return s.Session.Search(kind, criteria, options)
}

func (s rotationAuditObserver) Unselect() error {
	s.commands.unselect.Add(1)
	return s.Session.Unselect()
}

func TestCompactRotationProvesInventoryBeforeAnnouncement(t *testing.T) {
	for _, tc := range []struct {
		name      string
		gap       bool
		uncertain bool
		uid       uint32
		audits    int64
	}{
		{name: "contiguous", uid: 1},
		{name: "expunged UID", gap: true, uid: 2, audits: 1},
		{name: "uncertain APPEND", uncertain: true, uid: 1, audits: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var audit rotationAuditCommands
			accounts, _ := applicationMailServerWrapped(t, true, false, func(s imapserver.Session) imapserver.Session {
				return rotationAuditObserver{s, &audit}
			})
			registry := compactRegistry(t, filepath.Join(t.TempDir(), "sender.db"))
			sender := compactOwner(t, ctx, accounts[0], registry, true)
			old, err := sender.create(ctx, compactLease(t, registry, 42), v160.ControlUp, 0)
			compactMust(t, err)
			name, err := old.Folder.Name()
			compactMust(t, err)
			if tc.gap {
				external, err := openMailPipe(ctx, accounts[0])
				compactMust(t, err)
				defer external.close()
				appendCmd, err := external.startAppend(name, []byte("temporary message"))
				compactMust(t, err)
				appended, err := appendCmd.Wait()
				compactMust(t, err)
				_, err = external.client.Select(name, nil).Wait()
				compactMust(t, err)
				uids := imap.UIDSetNum(appended.UID)
				compactMust(t, external.client.Store(uids, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
				compactMust(t, external.client.Expunge().Close())
			}
			body := []byte("owned message")
			if tc.uncertain {
				encoded := encodeMail(body)
				reservations, err := registry.Reserve(old, []int{len(encoded)}, false)
				compactMust(t, err)
				cmd, err := sender.pipe.startAppend(name, encoded)
				compactMust(t, err)
				_, err = cmd.Wait()
				compactMust(t, err)
				// Model a stored message whose tagged response never reached the ledger.
				compactMust(t, registry.UnknownAppend(reservations[0]))
			} else {
				_, err := sender.publish(ctx, old, [][]byte{body}, false)
				compactMust(t, err)
			}
			transition, err := prepareCompactTransition(ctx, sender, old)
			compactMust(t, err)
			if len(transition.uids) != 1 || transition.uids[0] != tc.uid {
				t.Fatalf("rotation inventory %v, want [%d]", transition.uids, tc.uid)
			}
			if examine, search, unselect := audit.examine.Load(), audit.search.Load(), audit.unselect.Load(); examine != tc.audits || search != tc.audits || unselect != tc.audits {
				t.Fatalf("audit commands EXAMINE=%d SEARCH=%d UNSELECT=%d, want %d each", examine, search, unselect, tc.audits)
			}
		})
	}
}

func TestRC5CompactRotationAtHardCaps(t *testing.T) {
	testSlotRotations(t, []v160.Traffic{v160.DataUp, v160.DataDown, v160.ControlUp, v160.ControlDown}, nil)
}

func TestFieldRamblerRotation(t *testing.T) {
	testSlotRotations(t, []v160.Traffic{v160.DataDown, v160.DataUp}, func(s imapserver.Session) imapserver.Session { return compactNamedMissingSession{s} })
}

func testSlotRotations(t *testing.T, kinds []v160.Traffic, wrap func(imapserver.Session) imapserver.Session) {
	for _, kind := range kinds {
		t.Run(kind.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			accounts, _ := applicationMailServerWrapped(t, true, false, wrap)
			sr := compactRegistry(t, filepath.Join(t.TempDir(), "sender.db"))
			rr := compactRegistry(t, filepath.Join(t.TempDir(), "receiver.db"))
			up := kind == v160.DataUp || kind == v160.ControlUp
			sender := compactOwner(t, ctx, accounts[0], sr, up)
			receiver := compactOwner(t, ctx, accounts[0], rr, !up)
			lease := compactLease(t, sr, 42)
			peerLease := compactLease(t, rr, 42)
			psk := bytes.Repeat([]byte{7}, 32)
			initiator, hello, err := v160.Begin(lease.Key, psk)
			compactMust(t, err)
			serverCipher, reply, err := v160.Accept(lease.Key, psk, hello)
			compactMust(t, err)
			clientCipher, err := initiator.Finish(reply)
			compactMust(t, err)
			send, recv := v160.NewReliableChannel(clientCipher), v160.NewReliableChannel(serverCipher)
			if !up {
				send, recv = recv, send
			}
			// Start at slot 63 to exercise the wrap and the full 64-slot alphabet.
			old, err := sender.create(ctx, lease, kind, 63)
			compactMust(t, err)
			oldProof, err := sr.Proof(old)
			compactMust(t, err)
			count := kind.Capacity()
			frame := func(i int) v160.Frame {
				if kind.Capacity() == 256 {
					return v160.Frame{Kind: v160.Data, Stream: 1, Offset: uint64(i), Payload: []byte{byte(i)}}
				}
				return v160.Frame{Kind: v160.Ping, Offset: uint64(i)}
			}
			for n := 0; n < count; {
				limit := kind.OrdinaryLimit()
				recovery := n >= limit
				if recovery {
					limit = count
				}
				batch := min(maxContainerPackets, limit-n)
				bodies := make([][]byte, batch)
				for i := range bodies {
					wire, _, err := send.Send([]v160.Frame{frame(n + i)})
					compactMust(t, err)
					bodies[i], err = v160.Pack([][]byte{wire})
					compactMust(t, err)
				}
				_, err := sender.publish(ctx, old, bodies, recovery)
				compactMust(t, err)
				n += batch
			}
			trans, err := prepareCompactTransition(ctx, sender, old)
			compactMust(t, err)
			if trans.next.Folder.Slot != 0 || len(trans.uids) != count {
				t.Fatal("incorrect wrap or inventory", trans.next, len(trans.uids))
			}
			if _, err := sender.publish(ctx, old, [][]byte{[]byte("must not append")}, true); err == nil {
				t.Fatal("draining slot writable")
			}
			compactMust(t, trans.announce(ctx, send))
			cursor := compactReadCursor{folder: old.Folder, generation: old.Generation, validity: oldProof.UIDValidity}
			if _, err := cursor.acceptSuccessor(ctx, receiver, recv); !errors.Is(err, errCompactNotYetPublished) {
				t.Fatal("skipped unread predecessor", err)
			}
			seen := 0
			apply := func(fs []v160.Frame) error {
				if len(fs) != 1 {
					return v160.ErrProtocol
				}
				want := frame(seen)
				if fs[0].Kind != want.Kind || fs[0].Offset != want.Offset || !bytes.Equal(fs[0].Payload, want.Payload) {
					return v160.ErrProtocol
				}
				seen++
				return nil
			}
			for i := 0; i < count; i++ {
				ids, err := cursor.readNext(ctx, receiver, recv, apply)
				compactMust(t, err)
				if len(ids) != 1 {
					t.Fatal("missing receipt", ids)
				}
			}
			if seen != count {
				t.Fatal("wrong consumed count", seen)
			}
			// An authenticated but wrong-generation acknowledgment must not
			// authorize collection or storage refunds.
			wrong, _, err := recv.Send([]v160.Frame{{Kind: v160.SlotAck, Offset: trans.next.Generation + 1}})
			compactMust(t, err)
			if err := trans.acceptAck(ctx, send, wrong); err == nil {
				t.Fatal("wrong generation accepted")
			}
			ack, err := cursor.acceptSuccessor(ctx, receiver, recv)
			compactMust(t, err)
			if cursor.folder != trans.next.Folder || len(cursor.uids) != 1 {
				t.Fatal("successor not attached", cursor)
			}
			control := v160.ControlUp
			if up {
				control = v160.ControlDown
			}
			ackFolder, err := receiver.create(ctx, peerLease, control, 0)
			compactMust(t, err)
			body, err := v160.Pack([][]byte{ack})
			compactMust(t, err)
			_, err = receiver.publish(ctx, ackFolder, [][]byte{body}, true)
			compactMust(t, err)
			msg, err := sender.readCompactMessage(ctx, ackFolder.Folder, 1, 0, v160.MaxContainer)
			compactMust(t, err)
			wires, err := v160.Unpack(msg.body)
			compactMust(t, err)
			compactMust(t, trans.acceptAck(ctx, send, wires[0]))
			name, _ := old.Folder.Name()
			if wrap == nil {
				compactMust(t, sender.verifyAbsent(name))
			} else if err := sender.verifyAbsent(name); err == nil {
				t.Fatal("unconfirmed deletion accepted provider-specific absence")
			}
			if _, err := sr.Proof(old); err == nil {
				t.Fatal("verified old slot still charged")
			}
			wire, _, err := send.Send([]v160.Frame{frame(count)})
			compactMust(t, err)
			body, err = v160.Pack([][]byte{wire})
			compactMust(t, err)
			_, err = sender.publish(ctx, trans.next, [][]byte{body}, false)
			compactMust(t, err)
			_, err = cursor.readNext(ctx, receiver, recv, apply)
			compactMust(t, err)
			if seen != count+1 {
				t.Fatal("successor delivery failed", seen)
			}
			compactMust(t, trans.finish(ctx)) // idempotent completion
		})
	}
}
