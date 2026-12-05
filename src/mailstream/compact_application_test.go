package mailstream

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"itom.local/mailstream/v160"
)

func TestRC5CompactLiveCarrier(t *testing.T) {
	runCompactCarrier(t, compactDefaultTuning(), 1<<20, 0, false, 3, "duplex")
}

// Controlled provider-command service delay, not a calibrated WAN emulator.
// This applies equally to all variants without changing storage/crypto gates.
type compactDelaySession struct {
	imapserver.Session
	delay time.Duration
}

func (s compactDelaySession) Append(n string, r imap.LiteralReader, o *imap.AppendOptions) (*imap.AppendData, error) {
	time.Sleep(s.delay)
	return s.Session.Append(n, r, o)
}
func (s compactDelaySession) Fetch(w *imapserver.FetchWriter, n imap.NumSet, o *imap.FetchOptions) error {
	time.Sleep(s.delay)
	return s.Session.Fetch(w, n, o)
}
func (s compactDelaySession) Poll(w *imapserver.UpdateWriter, expunge bool) error {
	time.Sleep(s.delay)
	return s.Session.Poll(w, expunge)
}

func TestRC5CompactTuningMatrix(t *testing.T) {
	variants := []struct {
		name string
		tune compactTuning
	}{
		{"baseline", compactTuning{}},
		{"range8", compactTuning{readPage: 8}},
		{"batch256", compactTuning{bulkBody: 256 << 10}},
		{"range8_batch256", compactTuning{readPage: 8, bulkBody: 256 << 10}},
		{"parallel3", compactTuning{bulkPaths: 3}},
		{"parallel3_batch256", compactTuning{bulkPaths: 3, bulkBody: 256 << 10}},
		{"parallel3_range8_batch256", compactTuning{bulkPaths: 3, readPage: 8, bulkBody: 256 << 10}},
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) { runCompactCarrier(t, v.tune, 4<<20, 3*time.Millisecond, false, 3, "duplex") })
	}
}

func TestRC5CompactLoadedTuning(t *testing.T) {
	variants := []struct {
		name string
		tune compactTuning
	}{
		{"baseline", compactTuning{}},
		{"parallel", compactTuning{bulkPaths: 3, readPage: 8, bulkBody: 256 << 10, rotateBytes: 16 << 20}},
		{"parallel_control", compactTuning{bulkPaths: 3, readPage: 8, bulkBody: 256 << 10, rotateBytes: 16 << 20, controlBatch: 8}},
		{"overlap", compactTuning{bulkPaths: 3, readPage: 8, bulkBody: 256 << 10, rotateBytes: 16 << 20, controlBatch: 8, overlapIO: true}},
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) { runCompactCarrier(t, v.tune, 8<<20, 3*time.Millisecond, true, 3, "duplex") })
	}
}

func TestRC5CompactEarlyByteRotation(t *testing.T) {
	runCompactCarrier(t, compactTuning{bulkPaths: 3, readPage: 8, bulkBody: 256 << 10, rotateBytes: 512 << 10, controlBatch: 8, overlapIO: true}, 4<<20, 0, false, 3, "duplex")
}

func TestRC5CompactDirectionalTuning(t *testing.T) {
	for _, paths := range []int{1, 3, 6} {
		tune := compactTuning{bulkPaths: paths, readPage: 8, bulkBody: 256 << 10, rotateBytes: 16 << 20, controlBatch: 8, overlapIO: true}
		for _, mode := range []string{"upload", "download"} {
			t.Run(fmt.Sprintf("paths%d_%s", paths, mode), func(t *testing.T) { runCompactCarrier(t, tune, 16<<20, 3*time.Millisecond, true, 6, mode) })
		}
	}
}

func TestRC5CompactRecordBatchTuning(t *testing.T) {
	for _, records := range []int{8, 16, 32} {
		tune := compactTuning{bulkPaths: 6, readPage: 8, bulkBody: 256 << 10, rotateBytes: 16 << 20, controlBatch: 8, overlapIO: true, bulkRecords: records}
		for _, mode := range []string{"upload", "download"} {
			t.Run(fmt.Sprintf("records%d_%s", records, mode), func(t *testing.T) { runCompactCarrier(t, tune, 16<<20, 3*time.Millisecond, true, 6, mode) })
		}
	}
}

func TestRC5CompactSustainedTunedCarrier(t *testing.T) {
	runCompactCarrier(t, compactDefaultTuning(), 64<<20, 3*time.Millisecond, true, 3, "duplex")
}

func runCompactCarrier(t *testing.T, tune compactTuning, payloadSize int, delay time.Duration, loaded bool, accountCount int, mode string) {
	runCompactCarrierWithSkew(t, tune, payloadSize, delay, 0, loaded, accountCount, mode)
}

func runCompactCarrierWithSkew(t *testing.T, tune compactTuning, payloadSize int, delay, skew time.Duration, loaded bool, accountCount int, mode string, extra ...rc11CarrierConfig) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var wrap func(imapserver.Session) imapserver.Session
	if delay > 0 {
		wrap = func(s imapserver.Session) imapserver.Session {
			if skew > 0 {
				return &compactSkewSession{Session: s, delay: delay, skew: skew}
			}
			return compactDelaySession{s, delay}
		}
	}
	if len(extra) > 0 && extra[0].wrap != nil {
		wrap = extra[0].wrap
	}
	accounts, _ := applicationMailServerAccounts(t, true, false, wrap, nil, accountCount)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	owner := compactOwner(t, ctx, accounts[0], r, false)
	ids := []string{}
	for _, a := range accounts {
		ids = append(ids, a.ID)
	}
	grant := strings.Join(ids, ",")
	cIO, sIO := compactIOPairGrant(t, ctx, accounts[0], r, owner, grant)
	for _, a := range accounts[1:] {
		for _, p := range []*compactSessionIO{cIO, sIO} {
			cr, client := p.candidate.owner.registry, p.candidate.owner.client
			compactMust(t, p.addAccount(compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), compactOwner(t, ctx, a, cr, client), false))
		}
	}
	if !tune.useCurrentRuntime {
		tune.reference = runReference
	}
	cIO.tuning, sIO.tuning = tune, tune
	cIO.candidate.owner.registry.SetPublicationBatching(tune.batchLedger)
	sIO.candidate.owner.registry.SetPublicationBatching(tune.batchLedger)
	server, sl, err := newCompactApplicationSession(ctx, sIO, (&net.Dialer{}).DialContext)
	compactMust(t, err)
	client, cl, err := newCompactApplicationSession(ctx, cIO, nil)
	compactMust(t, err)
	defer func() { client.Close(); server.Close(); cl.Close(); sl.Close() }()
	payload := make([]byte, payloadSize)
	_, err = rand.Read(payload)
	compactMust(t, err)
	digest := sha256.Sum256(payload)
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		_ = http.NewResponseController(w).EnableFullDuplex()
		w.Header().Set("Content-Type", "application/octet-stream")
		switch r.URL.Path {
		case "/upload":
			h := sha256.New()
			n, e := io.Copy(h, r.Body)
			if e != nil || n != int64(len(payload)) {
				http.Error(w, "upload integrity", http.StatusBadRequest)
				return
			}
			_, _ = w.Write(h.Sum(nil))
		case "/download":
			_, _ = w.Write(payload)
		default:
			_, _ = io.Copy(w, r.Body)
		}
	}))
	defer origin.Close()
	tr := origin.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, _, target string) (net.Conn, error) { return client.OpenTCP(ctx, target) }
	tr.ForceAttemptHTTP2 = false
	defer tr.CloseIdleConnections()
	hc := &http.Client{Transport: tr, Timeout: 45 * time.Second}
	if len(extra) > 0 && extra[0].idle {
		time.Sleep(200 * time.Millisecond)
		count := func() uint64 {
			var n uint64
			for _, p := range []*compactSessionIO{cIO, sIO} {
				for i := range p.lanes {
					n += p.lanes[i].reader.trace.noop.n.Load()
				}
			}
			return n
		}
		before := count()
		begin := time.Now()
		var samples []time.Duration
		for i := 0; i < 24; i++ {
			pctx, stop := context.WithTimeout(ctx, 2*time.Second)
			rtt, e := client.Ping(pctx)
			stop()
			compactMust(t, e)
			samples = append(samples, rtt)
			time.Sleep(30 * time.Millisecond)
		}
		t.Logf("idle_noop_per_second=%.3f", float64(count()-before)/time.Since(begin).Seconds())
		rc11LogSamples(t, "idle", samples)
	}
	// Independent application ping producer: sample while the transfer is live.
	// Its cancellation and join happen before retiring provider ownership.
	stopPing := make(chan struct{})
	pingDone := make(chan []time.Duration, 1)
	if loaded {
		go func() {
			var samples []time.Duration
			for {
				select {
				case <-stopPing:
					pingDone <- samples
					return
				default:
				}
				pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				rtt, err := client.Ping(pctx)
				cancel()
				if err != nil {
					rtt = 2 * time.Second
				}
				samples = append(samples, rtt)
				select {
				case <-stopPing:
					pingDone <- samples
					return
				case <-time.After(30 * time.Millisecond):
				}
			}
		}()
	}
	defer func() {
		if loaded {
			close(stopPing)
			<-pingDone
		}
	}()
	start := time.Now()
	var response *http.Response
	expect := payload
	byteCount := len(payload)
	switch mode {
	case "upload":
		response, err = hc.Post(origin.URL+"/upload", "application/octet-stream", bytes.NewReader(payload))
		expect = digest[:]
	case "download":
		response, err = hc.Get(origin.URL + "/download")
	default:
		response, err = hc.Post(origin.URL, "application/octet-stream", bytes.NewReader(payload))
		byteCount *= 2
	}
	if err != nil {
		t.Fatalf("compact HTTPS: %v client=%v server=%v clientState=%+v serverState=%+v", err, client.Err(), server.Err(), client.Snapshot(), server.Snapshot())
	}
	got, err := io.ReadAll(io.LimitReader(response.Body, int64(len(expect)+1)))
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || !bytes.Equal(got, expect) {
		t.Fatalf("HTTPS integrity: got %d: %v client=%v server=%v", len(got), err, client.Err(), server.Err())
	}
	elapsed := time.Since(start)
	if loaded {
		close(stopPing)
		samples := <-pingDone
		loaded = false
		if len(samples) == 0 {
			t.Fatal("no loaded ping samples")
		}
		slices.Sort(samples)
		var sum time.Duration
		for _, v := range samples {
			sum += v
		}
		t.Logf("loaded_ping_samples=%d mean_ms=%.3f p95_ms=%.3f max_ms=%.3f", len(samples), float64(sum)/float64(len(samples))/float64(time.Millisecond), float64(samples[(95*len(samples)+99)/100-1])/float64(time.Millisecond), float64(samples[len(samples)-1])/float64(time.Millisecond))
	}
	rtt, err := client.Ping(ctx)
	compactMust(t, err)
	t.Logf("%s HTTPS bytes=%d elapsed=%s mailbox ping=%s aggregate_mbps=%.3f", mode, byteCount, elapsed, rtt, float64(byteCount*8)/elapsed.Seconds()/1e6)
	if len(extra) > 0 && extra[0].verifyTrace {
		_, err = client.PingAccount(ctx, accounts[0].ID)
		compactMust(t, err)
		verifyRC11ProbeTrace(t, cl, sl)
	}
	client.Close()
	server.Close()
	if tune.rotateBytes > 0 && (tune.rotateBytes == 512<<10 || mode == "duplex" && payloadSize > accountCount*tune.rotateBytes) {
		rotated := 0
		for _, p := range []*compactSessionIO{cIO, sIO} {
			for _, lane := range p.lanes {
				if lane.out.Folder.Slot > 0 {
					rotated++
				}
			}
		}
		if rotated == 0 {
			t.Fatal("test did not exercise early rotation")
		}
		t.Logf("rotated_lanes=%d", rotated)
	}
	cl.Close()
	sl.Close()
	// Use the production teardown path: canceling an in-flight role command
	// can legitimately close its socket. A direct retire has no reconnect
	// fallback; CompactConnection.Close retries only registry-owned debt.
	compactMust(t, carrierFixtureConnection(client, cIO, accounts).Close())
	compactMust(t, carrierFixtureConnection(server, sIO, accounts).Close())
}

// The carrier matrix constructs the roles directly rather than discovering
// them through ConnectCompactEndpoint. Give teardown the same physical
// account map and role ownership as the production endpoint.
func carrierFixtureConnection(session *Session, io *compactSessionIO, accounts []MailAccount) *CompactConnection {
	physical := make(map[string]MailAccount, len(accounts))
	for _, cfg := range accounts {
		physical[string(retentionKey(cfg))] = cfg
	}
	roles := make([]*compactMailbox, 0, 2*len(io.lanes))
	for _, lane := range io.lanes {
		roles = append(roles, lane.writer, lane.reader)
	}
	return &CompactConnection{Session: session, io: io, roles: roles, accounts: physical}
}

func TestRC3CompactClosedWriterRetirementRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	owner := compactOwner(t, ctx, accounts[0], r, false)
	cIO, sIO := compactIOPair(t, ctx, accounts[0], r, owner)
	writer := cIO.lanes[1].writer
	cr := writer.registry
	lease := cIO.candidate.lease
	fl, err := writer.create(ctx, lease, v160.DataUp, 63)
	compactMust(t, err)
	_, err = writer.publish(ctx, fl, [][]byte{[]byte("retirement recovery fixture")}, false)
	compactMust(t, err)
	usage, err := cr.Usage(fl)
	compactMust(t, err)
	if usage.Bytes == 0 || usage.Confirmed != 1 {
		t.Fatal("fixture did not durably charge an APPEND", usage)
	}
	client, link, err := newCompactApplicationSession(ctx, cIO, nil)
	compactMust(t, err)
	defer link.Close()
	compactMust(t, client.Close())
	// Force the same failure mode as cancellation of an in-flight role
	// command, after all application workers have joined.
	writer.close()
	if compactRoleReady(writer) {
		t.Fatal("fixture writer remained usable")
	}
	before := cr.RecoveredBytes()
	compactMust(t, carrierFixtureConnection(client, cIO, accounts).Close())
	if cr.RecoveredBytes()-before < usage.Bytes {
		t.Fatal("teardown did not audit the debt through a fresh connection")
	}
	fenced, err := cr.FencedSessions()
	compactMust(t, err)
	if slices.Contains(fenced, lease) {
		t.Fatal("success left the lease fenced")
	}
	// Verify the exact folder is gone on an independent provider socket.
	fresh := compactOwner(t, ctx, accounts[0], cr, true)
	name, err := fl.Folder.Name()
	compactMust(t, err)
	compactMust(t, fresh.verifyAbsent(name))
	compactMust(t, sIO.retire(ctx))
}

func TestRC5CompactAsyncReadMatrix(t *testing.T) {
	for _, mode := range []string{"upload", "download", "duplex"} {
		for _, async := range []bool{false, true} {
			tune := compactPreviousTuning()
			tune.asyncRead = async
			t.Run(fmt.Sprintf("%s_async%t", mode, async), func(t *testing.T) {
				runCompactCarrier(t, tune, 16<<20, 3*time.Millisecond, true, 6, mode)
			})
		}
	}
}

func TestRC5CompactAsyncReadRotation(t *testing.T) {
	tune := compactPreviousTuning()
	tune.asyncRead = true
	tune.rotateBytes = 512 << 10
	runCompactCarrier(t, tune, 4<<20, 3*time.Millisecond, true, 3, "duplex")
}

func TestRC5CompactAsyncWriteMatrix(t *testing.T) {
	for _, mode := range []string{"upload", "download", "duplex"} {
		for _, asyncRead := range []bool{false, true} {
			tune := compactPreviousTuning()
			tune.asyncRead = asyncRead
			tune.asyncWrite = true
			t.Run(fmt.Sprintf("%s_read%t", mode, asyncRead), func(t *testing.T) { runCompactCarrier(t, tune, 16<<20, 3*time.Millisecond, true, 6, mode) })
		}
	}
}

func TestRC5CompactAsyncWriteRotation(t *testing.T) {
	tune := compactPreviousTuning()
	tune.asyncRead = true
	tune.asyncWrite = true
	tune.rotateBytes = 512 << 10
	runCompactCarrier(t, tune, 4<<20, 3*time.Millisecond, true, 3, "duplex")
}

func TestRC5CompactLedgerWarmMatrix(t *testing.T) {
	for _, mode := range []string{"upload", "download", "duplex"} {
		for _, option := range []string{"async", "ledger", "warm", "both"} {
			tune := compactPreviousTuning()
			tune.asyncRead = true
			tune.asyncWrite = true
			tune.batchLedger = option == "ledger" || option == "both"
			tune.warmSlots = option == "warm" || option == "both"
			t.Run(mode+"_"+option, func(t *testing.T) { runCompactCarrier(t, tune, 16<<20, 3*time.Millisecond, true, 6, mode) })
		}
	}
}

// Apply an additional command delay only to one account's DATA roles. The
// CONTROL path has the same delay in both candidates. This exposes global
// round barriers without manufacturing a faster physical link.
type compactSkewSession struct {
	imapserver.Session
	delay, skew time.Duration
	slow        bool
	selected    string
}

func (s *compactSkewSession) Login(u, p string) error {
	s.slow = u == "fixture0"
	return s.Session.Login(u, p)
}
func (s *compactSkewSession) Select(n string, o *imap.SelectOptions) (*imap.SelectData, error) {
	d, e := s.Session.Select(n, o)
	if e == nil {
		s.selected = n
	}
	return d, e
}
func (s *compactSkewSession) pause(n string) {
	d := s.delay
	if s.slow && (strings.Contains(n, "-DU-") || strings.Contains(n, "-DD-")) {
		d += s.skew
	}
	time.Sleep(d)
}
func (s *compactSkewSession) Append(n string, r imap.LiteralReader, o *imap.AppendOptions) (*imap.AppendData, error) {
	s.pause(n)
	return s.Session.Append(n, r, o)
}
func (s *compactSkewSession) Fetch(w *imapserver.FetchWriter, n imap.NumSet, o *imap.FetchOptions) error {
	s.pause(s.selected)
	return s.Session.Fetch(w, n, o)
}
func (s *compactSkewSession) Poll(w *imapserver.UpdateWriter, expunge bool) error {
	s.pause(s.selected)
	return s.Session.Poll(w, expunge)
}

func TestRC5CompactSkewMatrix(t *testing.T) {
	for _, mode := range []string{"upload", "download", "duplex"} {
		for _, option := range []string{"rounds", "async"} {
			tune := compactPreviousTuning()
			tune.asyncRead = option == "async"
			tune.asyncWrite = tune.asyncRead
			t.Run(mode+"_"+option, func(t *testing.T) {
				runCompactCarrierWithSkew(t, tune, 16<<20, 3*time.Millisecond, 20*time.Millisecond, true, 6, mode)
			})
		}
	}
}

// An authenticated receipt may beat APPENDUID back to the local owner. A
// completed job must not reintroduce a sequence or its flight debt.
func TestRC5CompactReceiptBeforeAppendResult(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accounts, _ := applicationMailServer(t, true, false)
	r := compactRegistry(t, filepath.Join(t.TempDir(), "server.db"))
	client, server := compactIOPair(t, ctx, accounts[0], r, compactOwner(t, ctx, accounts[0], r, false))
	wire, seq, e := client.channel.Send([]v160.Frame{{Kind: v160.Data, Stream: 1, Payload: []byte("payload")}})
	compactMust(t, e)
	started := time.Now()
	client.publishing = map[uint64]compactActiveAppend{seq: {}}
	_, e = server.channel.Receive(wire, func([]v160.Frame) error { return nil })
	compactMust(t, e)
	receipt, _, e := server.channel.Feedback([]uint64{seq})
	compactMust(t, e)
	result, e := client.channel.Receive(receipt, nil)
	compactMust(t, e)
	compactMust(t, client.acknowledge(result.Acknowledged))
	link := &compactApplicationLink{io: client}
	j := &compactPublishJob{lane: 1, active: []compactApplicationWork{{seq: seq, wire: wire, class: 2}}, started: started}
	compactMust(t, link.completePublication(j))
	if client.channel.HasPending(seq) || len(client.pending) != 0 || client.lanes[1].flight != 0 || client.lanes[1].sent != uint64(len(wire)) || client.lanes[1].delivered != uint64(len(wire)) || client.lanes[1].receiptRTT <= 0 || len(client.publishing) != 0 {
		t.Fatal("late APPEND result resurrected acknowledged record")
	}
}

func TestRC5CompactStartupFlightMatrix(t *testing.T) {
	for _, mode := range []string{"upload", "download", "duplex"} {
		for _, flight := range []int{512 << 10, 1 << 20, 2 << 20} {
			tune := compactPreviousTuning()
			tune.asyncRead = true
			tune.asyncWrite = true
			tune.warmSlots = true
			tune.initialFlight = flight
			t.Run(fmt.Sprintf("%s_%dKiB", mode, flight>>10), func(t *testing.T) { runCompactCarrier(t, tune, 16<<20, 3*time.Millisecond, true, 6, mode) })
		}
	}
}

func TestRC5CompactIndependentSustainedMatrix(t *testing.T) {
	for _, mode := range []string{"upload", "download", "duplex"} {
		for _, option := range []string{"rounds", "async_warm", "async_warm_2MiB"} {
			tune := compactPreviousTuning()
			tune.asyncRead = option != "rounds"
			tune.asyncWrite = tune.asyncRead
			tune.warmSlots = tune.asyncRead
			if option == "async_warm_2MiB" {
				tune.initialFlight = 2 << 20
			}
			t.Run(mode+"_"+option, func(t *testing.T) { runCompactCarrier(t, tune, 64<<20, 3*time.Millisecond, true, 6, mode) })
		}
	}
}

// Match the order of magnitude of the field APPEND service delay on both
// candidates. This is a controlled service-delay comparison, not the full
// asymmetric WAN fixture or a field qualification result.
func TestRC5CompactControlOwnerComparison(t *testing.T) {
	for _, async := range []bool{false, true} {
		t.Run(fmt.Sprintf("async_%t", async), func(t *testing.T) {
			tune := compactDefaultTuning()
			tune.asyncControl = async
			runCompactCarrier(t, tune, 4<<20, 25*time.Millisecond, true, 6, "duplex")
		})
	}
}

func TestRC5CompactAsyncRotationOwner(t *testing.T) {
	tune := compactDefaultTuning()
	tune.rotateBytes = 512 << 10
	runCompactCarrier(t, tune, 4<<20, 5*time.Millisecond, true, 3, "duplex")
}
