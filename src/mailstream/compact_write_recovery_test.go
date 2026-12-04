package mailstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

type dropControlAppendTag struct {
	imapserver.Session
	conn  *imapserver.Conn
	armed *atomic.Bool
	store bool
}

func (s dropControlAppendTag) Append(name string, literal imap.LiteralReader, options *imap.AppendOptions) (*imap.AppendData, error) {
	slot, err := v160.ParseFolder(name)
	if err != nil || slot.Type != v160.ControlUp || !s.armed.CompareAndSwap(true, false) {
		return s.Session.Append(name, literal, options)
	}
	var result *imap.AppendData
	if s.store {
		result, err = s.Session.Append(name, literal, options)
	} else {
		_, err = io.Copy(io.Discard, literal)
	}
	_ = s.conn.NetConn().Close()
	return result, err
}

func TestFieldControlWriterLosesAppendTag(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store bool
	}{{"committed", true}, {"unobserved", false}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var armed atomic.Bool
			accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 1, func(s imapserver.Session, c *imapserver.Conn) imapserver.Session {
				return dropControlAppendTag{s, c, &armed, tc.store}
			})
			cfg := accounts[0]
			reg := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
			owner := compactOwner(t, ctx, cfg, reg, false)
			client, server := compactIOPair(t, ctx, cfg, reg, owner)
			client.roster = &liveRoster{configs: map[string]MailAccount{cfg.ID: cfg}}
			link := &compactApplicationLink{io: client}

			send := func(token uint64) *compactPublishJob {
				t.Helper()
				wire, seq, err := client.channel.Send([]v160.Frame{{Kind: v160.Ping, Offset: token}})
				compactMust(t, err)
				job, err := link.preparePublication(ctx, []compactApplicationWork{{seq: seq, wire: wire, class: compactControlClass}}, nil)
				compactMust(t, err)
				link.executePublication(ctx, job)
				return job
			}
			lane := &client.lanes[0]
			old := lane.writer.currentPipe()
			defer lane.writer.close()
			before, err := lane.writer.registry.Usage(lane.out)
			compactMust(t, err)
			armed.Store(true)
			job := send(33)
			after, err := lane.writer.registry.Usage(lane.out)
			compactMust(t, err)
			faults, _ := lane.writer.trace.writes.snapshot()
			if armed.Load() || len(faults) != 1 || faults[0].Phase != "append_tag" ||
				faults[0].KeptReservations != 1 || faults[0].Replacement == old.traceID ||
				after.Messages != before.Messages+1 {
				t.Fatalf("wrong failure evidence or APPEND count: before=%+v after=%+v trace=%+v", before, after, faults)
			}
			if !tc.store {
				if !errors.Is(job.err, errCompactAppendUnobserved) || after.Uncertain != 1 || faults[0].Outcome != "unresolved" {
					t.Fatalf("unknown APPEND must stay charged: %v %+v %+v", job.err, after, faults)
				}
				return
			}
			compactMust(t, link.completePublication(job))
			if after.Uncertain != 0 || after.Confirmed != before.Confirmed+1 || faults[0].Outcome != "confirmed_by_inventory" {
				t.Fatalf("observed APPEND was not reconciled: %+v %+v", after, faults)
			}
			compactMust(t, link.completePublication(send(34)))
			var seen []uint64
			for len(seen) < 2 && ctx.Err() == nil {
				_, err := server.poll(ctx, func(frames []v160.Frame) error {
					for _, frame := range frames {
						if frame.Kind == v160.Ping {
							seen = append(seen, frame.Offset)
						}
					}
					return nil
				})
				compactMust(t, err)
			}
			if len(seen) != 2 || seen[0] != 33 || seen[1] != 34 {
				t.Fatalf("session did not deliver original and subsequent records exactly once: %v", seen)
			}
		})
	}
}

func TestFieldControlWriterSurvivesStreamOpenBurst(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var armed atomic.Bool
	accounts, _ := applicationMailServerAccounts(t, true, false, nil, nil, 3, func(s imapserver.Session, c *imapserver.Conn) imapserver.Session {
		return dropControlAppendTag{s, c, &armed, true}
	})
	serverRegistry := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	clientRegistry := compactRegistry(t, filepath.Join(t.TempDir(), "client.db"))
	psk := bytes.Repeat([]byte{0x62}, 32)
	stopped := make(chan error, 1)
	go func() {
		stopped <- ServeCompactEndpoint(ctx, serverRegistry, "a7K9", psk, accounts, func(ctx context.Context, _, _ string) (net.Conn, error) {
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				stop := context.AfterFunc(ctx, func() { _ = b.Close() })
				defer stop()
				_, _ = io.Copy(b, b)
			}()
			return a, nil
		}, CompactEndpointOptions{Admit: func(v160.Key, string) ([]string, func(), error) {
			return []string{accounts[0].ID, accounts[1].ID, accounts[2].ID}, func() {}, nil
		}})
	}()
	defer func() { cancel(); <-stopped }()
	conn, err := ConnectCompactEndpoint(ctx, ctx, clientRegistry, "a7K9", psk, accounts)
	compactMust(t, err)
	defer conn.Close()
	stream, err := conn.Session.OpenTCP(ctx, "example.invalid:443")
	compactMust(t, err)
	defer stream.Close()

	echo := func(stream net.Conn, payload []byte) error {
		if err := stream.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
			return err
		}
		if _, err := stream.Write(payload); err != nil {
			return err
		}
		buf := make([]byte, len(payload))
		if _, err := io.ReadFull(stream, buf); err != nil {
			return err
		}
		if !bytes.Equal(payload, buf) {
			return errors.New("echo payload changed")
		}
		return nil
	}
	compactMust(t, echo(stream, []byte("before fault")))
	armed.Store(true)
	results := make(chan error, 8)
	for i := range cap(results) {
		go func() {
			d, err := conn.Session.OpenTCP(ctx, "example.invalid:443")
			if err == nil {
				defer d.Close()
				err = echo(d, []byte{byte(i), 31, 47})
			}
			results <- err
		}()
	}
	for range cap(results) {
		compactMust(t, <-results)
	}
	compactMust(t, echo(stream, []byte("same stream after fault")))
	if armed.Load() || conn.Session.Err() != nil {
		t.Fatalf("fault did not run or session closed: %v", conn.Session.Err())
	}
	compactMust(t, conn.Session.Close())
	if !conn.WaitFinalTrace(ctx) {
		t.Fatal("terminal snapshot never arrived")
	}
	for _, lane := range conn.TraceSnapshot().Lanes {
		for _, fail := range lane.WriteFailures {
			if fail.Outcome == "confirmed_by_inventory" && fail.Direction == "CU" && fail.Phase == "append_tag" {
				return
			}
		}
	}
	t.Fatal("terminal trace omitted the recovered publication")
}
