// Package field measures a paired, fixed workload over one dedicated IMAP
// account. Neither endpoint accepts a destination or caller-supplied payload.
package field

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"itom.local/engine/carrier/imap"
	"itom.local/engine/carrier/imap/retention"
	"itom.local/engine/conductor"
	"itom.local/engine/estimate"
	"itom.local/engine/session"
)

// Revision is set at link time to the same full commit for both artifacts.
var Revision = "local"

const (
	upFolder   = "ITOM-Field-Up"
	downFolder = "ITOM-Field-Down"
	maxPayload = 49152
	maxLiteral = 64 << 10
	target     = 200 * time.Millisecond
	timeout    = 10 * time.Second
	rounds     = 20
)

type Config struct {
	User, Password, Directory string
	// Provision must be chosen explicitly on the first run only.
	Provision bool
}

type trial struct {
	cfg            Config
	peer           bool
	key            []byte
	binding        string
	reader, writer *imap.Mailbox
	cursor         imap.Reference
	slot           retention.Slot
	store          *retention.DiskStore
	tx             *session.SendCredit
	rx             *session.ReceiveBuffer
	consumed       uint64
	pending        publication
	flight         *conductor.Flight
	clock          time.Time
	timing         *estimate.Timing
	direction      estimate.Direction
	report         Report
}

var server = imap.TLSConfig{Address: "imap.rambler.ru:993", ServerName: "imap.rambler.ru", Timeout: timeout, MaxMessageBytes: maxLiteral}

// Phone starts only in response to an explicit foreground action.
func Phone(ctx context.Context, cfg Config, code string) Report {
	return run(ctx, cfg, server, code, nil)
}

// Peer supplies the ephemeral pairing code only after arming the trial.
// ready must write to a private local destination. Never include it in reports.
func Peer(ctx context.Context, cfg Config, ready func(string) error) Report {
	if ready == nil {
		return Report{Status: "missing pairing destination"}
	}
	return run(ctx, cfg, server, "", ready)
}

func run(ctx context.Context, cfg Config, endpoint imap.TLSConfig, code string, ready func(string) error) (out Report) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	t := trial{cfg: cfg, peer: ready != nil, clock: time.Now()}
	if t.peer {
		t.direction = estimate.Download
	}
	t.report.Direction = []string{"up", "down"}[t.direction]
	t.report.Revision = Revision
	defer func() {
		if t.rx != nil {
			t.rx.Reset()
		}
		if t.reader != nil {
			t.reader.Close()
		}
		if t.writer != nil {
			t.writer.Close()
		}
		if t.store != nil {
			for _, g := range t.store.Ledger().Snapshot().Generations {
				for _, r := range g.Records {
					t.report.Retained += r.Bytes
					if !r.Terminal {
						t.report.Unconfirmed++
					}
					if !r.Received {
						t.report.NoReceipt++
					}
				}
			}
			if t.store.Close() != nil {
				t.report.Status = "ledger close failed"
			}
		}
		t.report.Wall = time.Since(t.clock)
		out = t.report
	}()
	if cfg.User == "" || cfg.User != strings.TrimSpace(cfg.User) || len(cfg.User) > 254 || cfg.Password == "" || len(cfg.Password) > 512 ||
		strings.ContainsAny(cfg.User+cfg.Password, "\r\n\x00") {
		t.report.Status = "invalid account input"
		return
	}
	if t.peer {
		t.key = make([]byte, 16)
		rand.Read(t.key)
	} else {
		k, e := hex.DecodeString(code)
		if e != nil || len(k) != 16 {
			t.report.Status = "expected 32 hex characters"
			return
		}
		t.key = k
	}
	defer clear(t.key)
	// No server-provided error strings, local paths or account identifiers escape.
	err := t.start(ctx, endpoint, ready)
	if err == nil {
		t.report.Setup = time.Since(t.clock)
		err = t.exchange(ctx)
	}
	switch {
	case err == nil:
		t.report.Status = "complete"
	case errors.Is(ctx.Err(), context.Canceled):
		t.report.Status = "cancelled"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(ctx.Err(), context.DeadlineExceeded):
		t.report.Status = "deadline during " + t.report.Status
	}
	return
}

func (t *trial) start(ctx context.Context, endpoint imap.TLSConfig, ready func(string) error) error {
	t.report.Status = "private state directory required"
	info, err := os.Lstat(t.cfg.Directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return invalid
	}
	t.report.Status = "verified IMAP login or connection failed"
	t.writer, err = imap.ConnectTLS(ctx, endpoint, t.cfg.User, t.cfg.Password)
	if err != nil {
		return err
	}
	t.reader, err = imap.ConnectTLS(ctx, endpoint, t.cfg.User, t.cfg.Password)
	if err != nil {
		return err
	}
	t.report.Status = "check dedicated folders and UIDVALIDITY"
	u, err := t.reader.Inspect(ctx, upFolder)
	if err != nil {
		return err
	}
	d, err := t.reader.Inspect(ctx, downFolder)
	if err != nil {
		return err
	}
	// The Linux side writes a single invitation before the phone may join.
	want := uint32(1)
	if t.peer {
		want = 0
	}
	if u.Messages != 0 || d.Messages != want {
		t.report.Status = "unexpected folder contents"
		return invalid
	}
	local, remote := u, d
	if t.peer {
		local, remote = d, u
	}
	t.cursor = imap.Reference{Mailbox: remote.Mailbox, Validity: remote.Validity}
	t.binding = fmt.Sprintf("ITOM-field-1/%s/%s/%s/%d/%d", Revision, endpoint.ServerName, t.cfg.User, u.Validity, d.Validity)
	t.report.Trial = fmt.Sprintf("%x", sha256.Sum256(t.key))[:12]
	// Authenticate the invitation before provisioning or writing on the phone.
	if !t.peer {
		t.report.Status = "invalid invitation, account, code or build"
		ref, body, e := t.reader.ReadNext(ctx, t.cursor)
		t.report.Reads++
		t.report.Fetched += len(body)
		if e != nil || !hmac.Equal(body, t.message(0, 0)) {
			return invalid
		}
		t.cursor = ref
	}
	t.report.Status = "check initial provisioning or existing ledger"
	account := fmt.Sprintf("%x", sha256.Sum256([]byte(endpoint.ServerName+"\x00"+t.cfg.User)))
	t.slot = retention.Slot{Folder: local.Mailbox, Session: "field-1", Direction: t.report.Direction, Validity: local.Validity, Generation: 1}
	limits := retention.Limits{Bytes: 4 << 20, Reserve: 64 << 10, Slots: 1, Records: retention.GenerationMessages}
	t.store, err = retention.OpenDiskStore(filepath.Join(t.cfg.Directory, "field-"+t.report.Direction+".db"), account, limits, t.cfg.Provision, time.Second)
	if err != nil {
		return err
	}
	l := t.store.Ledger()
	if t.cfg.Provision {
		if err = l.Open(t.slot); err != nil {
			return err
		}
	}
	t.report.Status = "ledger identity, generation or trial limit"
	s := l.Snapshot()
	if len(s.Generations) != 1 || s.Generations[0].Slot != t.slot || s.Generations[0].Retired {
		return invalid
	}
	g := s.Generations[0]
	if len(g.Records)+rounds+2 > retention.GenerationMessages {
		return invalid
	}
	for _, r := range g.Records {
		if !r.Terminal || r.UID >= uint32(local.NextUID) {
			t.report.Status = "outstanding APPEND or stale mailbox, review required"
			return invalid
		}
	}
	// O_EXCL prevents replay after restart. Reserve each trial identity once,
	// only after the invitation has been authenticated. Never replace a ledger.
	marker, err := os.OpenFile(filepath.Join(t.cfg.Directory, "used-"+t.report.Trial), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = marker.Close(); err != nil {
		return err
	}
	if t.tx, err = session.NewSendCredit(maxPayload); err != nil {
		return err
	}
	b, err := session.NewReceiveBudget(maxPayload)
	if err != nil {
		return err
	}
	if t.rx, err = session.NewReceiveBuffer(maxPayload, 1, b); err != nil {
		return err
	}
	if t.flight, err = conductor.NewFlight(1, 0, conductor.Config{Accounts: 1, Unit: maxPayload, Ceiling: maxPayload, Target: target}); err != nil {
		return err
	}
	if t.timing, err = estimate.NewTiming(1, 1, time.Minute); err != nil {
		return err
	}
	if t.peer {
		t.report.Status = "invitation APPEND failed"
		if err = t.publish(ctx, 0); err != nil {
			return err
		}
		t.report.Status = "private pairing destination unavailable"
		if err = ready(hex.EncodeToString(t.key)); err != nil {
			return err
		}
	}
	return nil
}

var invalid = errors.New("field trial stopped")
