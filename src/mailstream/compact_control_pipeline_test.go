package mailstream

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

type pipelineTagGate struct {
	imapserver.Session
	armed            *atomic.Bool
	entered, release chan struct{}
	drop             bool
	conn             *imapserver.Conn
}

func (s pipelineTagGate) Append(n string, r imap.LiteralReader, o *imap.AppendOptions) (*imap.AppendData, error) {
	data, err := s.Session.Append(n, r, o)
	if s.armed.CompareAndSwap(true, false) {
		close(s.entered)
		<-s.release
		if s.drop {
			s.conn.NetConn().Close()
		}
	}
	return data, err
}

func TestRC3ControlPipelinePhysicalProof(t *testing.T) {
	for _, drop := range []bool{false, true} {
		name := "both_tags"
		if drop {
			name = "lost_tag"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			var armed atomic.Bool
			entered, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()
			accounts, _ := applicationMailServerAccountsCaps(t, true, false, nil, nil, 1, imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}, imap.CapUIDPlus: {}, imap.CapLiteralMinus: {}}, func(s imapserver.Session, c *imapserver.Conn) imapserver.Session {
				return pipelineTagGate{s, &armed, entered, release, drop, c}
			})
			reg := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
			m := compactOwner(t, ctx, accounts[0], reg, true)
			fl, err := m.create(ctx, compactLease(t, reg, 1), v160.ControlUp, 0)
			compactMust(t, err)
			if !m.currentPipe().client.Caps().Has(imap.CapLiteralMinus) {
				t.Fatal("fixture did not negotiate non-sync literals")
			}
			armed.Store(true)
			var timing [2]compactAppendTiming
			done := make(chan error, 2)
			launch := func(i int) {
				go func() {
					_, e := m.publishPipelinedCarrier(ctx, fl, bytes.Repeat([]byte{byte(i + 1)}, 32), false, &accounts[0], "test", uint64(i+1), uint64(i+1), &timing[i])
					done <- e
				}()
			}
			launch(0)
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal("first APPEND not observed")
			}
			launch(1)
			// The provider withholds the first tag. Both durable reservations must
			// exist while it is withheld; a serial writer cannot pass this assertion.
			for {
				p, e := reg.Usage(fl)
				compactMust(t, e)
				if p.Reserved == 2 {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal("second command never reserved", p)
				case <-time.After(time.Millisecond):
				}
			}
			unblock()
			err1, err2 := <-done, <-done
			p, e := reg.Usage(fl)
			compactMust(t, e)
			if drop {
				if err1 == nil || err2 == nil || p.Uncertain != 2 || p.Reserved != 0 || p.Messages != 2 {
					t.Fatalf("ambiguous writes must remain charged: %+v %v %v", p, err1, err2)
				}
				return
			}
			compactMust(t, err1)
			compactMust(t, err2)
			if !timing[1].literalEnd.Before(timing[0].tagEnd) || p.Confirmed != 2 || p.Messages != 2 || p.Bytes != len(encodeMail(bytes.Repeat([]byte{1}, 32)))+len(encodeMail(bytes.Repeat([]byte{2}, 32))) {
				t.Fatalf("not independent tags or accounting: %+v %+v %+v", timing[0], timing[1], p)
			}
			if p.Reserved != 0 || p.Uncertain != 0 {
				t.Fatal(p)
			}
		})
	}
}
func TestRC3ControlPipelineSingleLostTag(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var armed atomic.Bool
	accounts, _ := applicationMailServerAccountsCaps(t, true, false, nil, nil, 1, imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}, imap.CapUIDPlus: {}, imap.CapLiteralMinus: {}}, func(s imapserver.Session, c *imapserver.Conn) imapserver.Session {
		return dropControlAppendTag{s, c, &armed, true}
	})
	reg := compactRegistry(t, filepath.Join(t.TempDir(), "owner.db"))
	m := compactOwner(t, ctx, accounts[0], reg, true)
	fl, err := m.create(ctx, compactLease(t, reg, 1), v160.ControlUp, 0)
	compactMust(t, err)
	armed.Store(true)
	old := m.currentPipe()
	var timing compactAppendTiming
	_, err = m.publishPipelinedCarrier(ctx, fl, []byte("test single"), false, &accounts[0], "test", 1, 1, &timing)
	compactMust(t, err)
	p, err := reg.Usage(fl)
	compactMust(t, err)
	if p.Confirmed != 1 || p.Uncertain != 0 || m.currentPipe() == old {
		t.Fatal(p)
	}
}
func TestRC3ControlPipelineOwnerFence(t *testing.T) {
	s := &compactSessionIO{tuning: compactTuning{controlPipeline: true}, lanes: make([]compactIOLane, 2), writerBusy: make(map[int]compactWriterWork)}
	s.claimPublicationWriter(0, compactWriterApplication, true)
	if !s.canShareControl(0) || s.canShareControl(1) {
		t.Fatal("wrong eligibility")
	}
	s.claimPublicationWriter(0, compactWriterProbe, true)
	if s.canShareControl(0) || !errors.Is(s.writable(context.Background(), 0, false), v160.ErrCapacity) {
		t.Fatal("third writer or maintenance allowed")
	}
	s.releasePublicationWriter(0, true)
	if s.writerBusy[0] == compactWriterIdle {
		t.Fatal("premature rotation")
	}
	s.releasePublicationWriter(0, true)
	if s.writerBusy[0] != compactWriterIdle || len(s.pipelineDepth) != 0 {
		t.Fatal("writer not released")
	}
}
func TestRC3ControlPipelineCarrier(t *testing.T) {
	// The separate physical proof fixture exercises negotiated LITERAL-. This
	// ordinary fixture verifies that unsupported servers retain fallback.
	tune := compactDefaultTuning()
	tune.controlPipeline = true
	tune.useCurrentRuntime = true
	runCompactCarrierWithSkew(t, tune, 2<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}
