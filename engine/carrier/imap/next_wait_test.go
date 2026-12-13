package imap

import (
	"bytes"
	"context"
	"errors"
	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"testing"
	"time"
)

type wakeFixture struct {
	imapserver.Session
	waiting chan struct{}
	notify  chan struct{}
}

func (s wakeFixture) Idle(w *imapserver.UpdateWriter, stop <-chan struct{}) error {
	close(s.waiting)
	select {
	case <-s.notify:
		if err := w.WriteNumMessages(1); err != nil {
			return err
		}
		<-stop
	case <-stop:
	}
	return nil
}

func TestWaitNextWakeAndRepair(t *testing.T) {
	for _, test := range []string{"notification", "missing", "false-hint", "cancel"} {
		t.Run(test, func(t *testing.T) {
			waiting, notify := make(chan struct{}), make(chan struct{})
			cfg, _ := tlsFixtureWithCaps(t, func(s imapserver.Session) imapserver.Session { return wakeFixture{s, waiting, notify} }, protocol.CapSet{protocol.CapIMAP4rev1: {}, protocol.CapUIDPlus: {}, protocol.CapIdle: {}})
			cfg.Timeout = 3 * time.Second
			reader, writer := fixtureOwner(t, cfg), fixtureOwner(t, cfg)
			slot := fixtureSlot(t, reader)
			cursor := Reference{slot.Folder, slot.Validity, 0}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan struct{})
			var got Reference
			var body []byte
			var err error
			delay := 2 * time.Second
			if test == "missing" {
				delay = 80 * time.Millisecond
			}
			go func() { defer close(done); got, body, err = reader.ReadNextWait(ctx, cursor, delay) }()
			select {
			case <-waiting:
			case <-time.After(time.Second):
				t.Fatal("IDLE never started")
			}
			var want Reference
			switch test {
			case "cancel":
				cancel()
			case "false-hint":
				close(notify)
			default:
				var e error
				want, e = writer.Append(ctx, slot.Folder, fixtureText(1, bodyBytes))
				if e != nil {
					t.Fatal(e)
				}
				if test == "notification" {
					close(notify)
				}
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("wake or stop failed")
			}
			switch test {
			case "cancel":
				if !errors.Is(err, context.Canceled) || got.UID != 0 || body != nil {
					t.Fatal(got, err)
				}
			case "false-hint":
				if err != ErrNoMessage || got.UID != 0 || body != nil {
					t.Fatal(got, err)
				}
			default:
				if err != nil || got != want || !bytes.Equal(body, fixtureText(1, bodyBytes)) {
					t.Fatal(got, err)
				}
			}
		})
	}
}
