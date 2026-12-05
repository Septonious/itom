package mailstream

import (
	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

type rc11CarrierConfig struct {
	wrap             func(imapserver.Session) imapserver.Session
	idle             bool
	verifyTrace      bool
	verifiedRecovery bool // exercise production fresh-socket retirement fallback
}

func rc11LogSamples(t *testing.T, name string, samples []time.Duration) {
	t.Helper()
	slices.Sort(samples)
	var sum time.Duration
	for _, s := range samples {
		sum += s
	}
	t.Logf("%s_ping_samples=%d mean_ms=%.3f p95_ms=%.3f max_ms=%.3f", name, len(samples), float64(sum)/float64(len(samples))/float64(time.Millisecond), float64(samples[(95*len(samples)+99)/100-1])/float64(time.Millisecond), float64(samples[len(samples)-1])/float64(time.Millisecond))
}

// RC10 field measurements motivate the costs, but this is a controlled
// synthetic provider, not a claim that the provider's visibility is known.
// The late fixture delays commit, the early fixture delays confirmation.
type rc11DelaySession struct {
	imapserver.Session
	early bool
}

func (s rc11DelaySession) Append(n string, r imap.LiteralReader, o *imap.AppendOptions) (*imap.AppendData, error) {
	if !s.early {
		time.Sleep(45 * time.Millisecond)
	}
	d, e := s.Session.Append(n, r, o)
	if s.early {
		time.Sleep(45 * time.Millisecond)
	}
	return d, e
}
func (s rc11DelaySession) Fetch(w *imapserver.FetchWriter, n imap.NumSet, o *imap.FetchOptions) error {
	time.Sleep(10 * time.Millisecond)
	return s.Session.Fetch(w, n, o)
}
func (s rc11DelaySession) Poll(w *imapserver.UpdateWriter, expunge bool) error {
	time.Sleep(5 * time.Millisecond)
	return s.Session.Poll(w, expunge)
}

func TestRC11CarrierExperiment(t *testing.T) {
	profile := os.Getenv("ITOM_RC11_PROFILE")
	mode := os.Getenv("ITOM_RC11_MODE")
	if mode == "" {
		mode = "upload"
	}
	size := 64 << 20
	accounts := 6
	delay := 3 * time.Millisecond
	config := rc11CarrierConfig{idle: true}
	if profile == "early" || profile == "late" {
		size = 24 << 20
		accounts = 8
		config.wrap = func(s imapserver.Session) imapserver.Session { return rc11DelaySession{s, profile == "early"} }
	}
	if n, err := strconv.Atoi(os.Getenv("ITOM_RC11_SIZE_MIB")); err == nil && n > 0 && n <= 128 {
		size = n << 20
	}
	variants := []string{"baseline", "backoff", "ledger", "reserve", "coalesce", "combined", "dataonly", "feedback2", "feedback_coalesce", "data_feedback_coalesce", "piggyback", "piggyback_coalesce", "mixed", "mixed_ledger"}
	for _, name := range variants {
		if v := os.Getenv("ITOM_RC11_VARIANT"); v != "" && name != v {
			continue
		}
		t.Run(name, func(t *testing.T) {
			tune := compactRC10Tuning()
			switch name {
			case "backoff":
				tune.pollDataBackoff = 16 * time.Millisecond
				tune.pollControlBackoff = 6 * time.Millisecond
			case "ledger":
				tune.batchLedger = true
			case "reserve":
				tune.reserveInteractive = true
			case "coalesce":
				tune.bulkCoalesce = 2 * time.Millisecond
			case "dataonly":
				tune.pollDataBackoff = 16 * time.Millisecond
			case "feedback2":
				tune.feedbackPaths = 2
			case "feedback_coalesce":
				tune.feedbackPaths = 2
				tune.bulkCoalesce = 2 * time.Millisecond
			case "data_feedback_coalesce":
				tune.pollDataBackoff = 16 * time.Millisecond
				tune.feedbackPaths = 2
				tune.bulkCoalesce = 2 * time.Millisecond
			case "piggyback":
				tune.feedbackPiggyback = true
				tune.feedbackCoalesce = 2 * time.Millisecond
			case "piggyback_coalesce":
				tune.feedbackPiggyback = true
				tune.feedbackCoalesce = 2 * time.Millisecond
				tune.bulkCoalesce = 2 * time.Millisecond
			case "mixed", "mixed_ledger":
				tune.feedbackPiggyback = true
				tune.feedbackCoalesce = 2 * time.Millisecond
				tune.bulkCoalesce = 2 * time.Millisecond
				tune.feedbackPaths = 2
				tune.pollDataBackoff = 16 * time.Millisecond
				tune.batchLedger = name == "mixed_ledger"
			case "combined":
				tune.pollDataBackoff = 16 * time.Millisecond
				tune.pollControlBackoff = 6 * time.Millisecond
				tune.batchLedger = true
				tune.bulkCoalesce = 2 * time.Millisecond
			}
			runCompactCarrierWithSkew(t, tune, size, delay, 0, true, accounts, mode, config)
		})
	}
}

func TestRC11FieldProbeTrace(t *testing.T) {
	for _, early := range []bool{true, false} {
		name := "late"
		if early {
			name = "early"
		}
		t.Run(name, func(t *testing.T) {
			config := rc11CarrierConfig{verifyTrace: true, wrap: func(s imapserver.Session) imapserver.Session { return rc11DelaySession{s, early} }}
			runCompactCarrierWithSkew(t, compactDefaultTuning(), 1<<20, 0, 0, false, 3, "duplex", config)
		})
	}
}

func verifyRC11ProbeTrace(t *testing.T, client, server *compactApplicationLink) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		valid := true
		for i, link := range []*compactApplicationLink{client, server} {
			snap := link.lastTrace.Load()
			if snap == nil || snap.Schema != 3 || snap.Tuning["feedback_piggyback"] != true {
				valid = false
				break
			}
			out, in := "ping", "pong"
			if i == 1 {
				out, in = in, out
			}
			for _, prefix := range []string{"account_", "session_"} {
				found := false
				for _, event := range snap.ProbeEvents {
					if event.ProbeKind != prefix+out || event.Stage != "tag_ok" || event.Record == 0 {
						continue
					}
					var literalEnd, received bool
					var visible, uid, decoded, fetchDone int64
					var visibilityOK bool
					for _, e := range snap.ProbeEvents {
						if e.ID != event.ID {
							continue
						}
						literalEnd = literalEnd || e.ProbeKind == event.ProbeKind && e.Record == event.Record && e.Stage == "literal_end" && e.MonoUS <= event.MonoUS
						received = received || e.ProbeKind == prefix+in && e.Stage == "authenticated_receive"
						if e.ProbeKind == prefix+in {
							switch e.Stage {
							case "reader_inventory_visible":
								visible = e.MonoUS
							case "reader_uid_observed":
								uid = e.MonoUS
							case "reader_mime_decoded":
								decoded = e.MonoUS
							case "reader_fetch_done":
								fetchDone = e.MonoUS
							}
						}
					}
					visibilityOK = visible > 0 && visible <= uid && uid <= decoded && decoded <= fetchDone
					found = found || literalEnd && received && visibilityOK
				}
				valid = valid && found
			}
		}
		if valid {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("missing paired session/account probe timing events")
}
