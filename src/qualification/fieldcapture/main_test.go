package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"itom.local/mailstream"
)

const sessionKey = "f3a5db45391111c044445487"

func archive(t *testing.T, server bool) map[string]stream {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trace.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	// Rotation order in the ZIP is irrelevant. Deliberately skew wall clocks.
	for i := 7; i >= 0; i-- {
		name := "transport-trace.jsonl"
		if i < 4 {
			name += ".1"
		}
		if i == 7 || i == 3 {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			enc := json.NewEncoder(w)
			for k := i; k > i-4; k-- {
				at := int64(k * 250000)
				row := &window{Pair: sessionKey, Sequence: uint64(k + 1), ElapsedUS: at + 250000, WallUS: at + 500_000_000}
				token := uint64(k + 1)
				if server {
					row.WallUS += 90_000_000
					row.Probes = []probe{{Kind: "received", Token: token, AtUS: at + 40000}, {Kind: "challenge", Token: token, AtUS: at + 41000}, {Kind: "reply", Token: token, AtUS: at + 50000}}
				} else {
					row.Probes = []probe{{Kind: "sweep", Eligible: 831, AtUS: at}, {Kind: "admitted", AtUS: at, Token: token}, {Kind: "returned", AtUS: at + 90000, ElapsedUS: 90000, Token: token}, {Kind: "declined", AtUS: at, Reason: "reserved_tag"}}
				}
				row.Commands = [][9]int64{{at, 9000, 9, 1}, {at, 19000, 9, 1}, {at, 400000, 9, 1, 1}, {at, 54000, 9, 3, 1}, {at, 750000, 9, 3, -1}}
				if err := enc.Encode(record{"field_window_v1", "itom-2-0-rc8", server, row}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	groups := map[string]stream{}
	if err = readArchive(path, server, groups); err != nil {
		t.Fatal(err)
	}
	return groups
}
func TestCausalPairAndServiceBins(t *testing.T) {
	p, err := match(archive(t, false), archive(t, true))
	if err != nil {
		t.Fatal(err)
	}
	a := analyze(p)
	if a.Matched != 8 || a.Timeouts != 0 || a.Declined["reserved_tag"] != 8 || a.ServerMinusPhoneLowerUS != -40000 || a.ServerMinusPhoneUpperUS != 40000 || a.RTT["relay_challenge"].MedianMS != 9 {
		t.Fatal(a)
	}
	const bounds = "0,0.5,0.5,1,1,1.5,1.5,2"
	m, err := a.profile(p, bounds)
	if err != nil {
		t.Fatal(err)
	}
	if b := m[1][1][0]; b.Append[6] != 54 || b.Fetch[6] != 14 || b.Append[7] != 0 {
		t.Fatal(b)
	}
	stress := a
	stress.ReaderStress = true
	tails, err := stress.profile(p, bounds)
	if err != nil {
		t.Fatal(err)
	}
	for phase, sides := range *tails {
		for side, bins := range sides {
			for k, b := range bins {
				base := m[phase][side][k]
				if b.Append != base.Append || b.Fetch[6] != 400 || b.Fetch[7] != 0 || base.Fetch[6] != 14 {
					t.Fatalf("reader stress changed unrelated timing or lost a nonempty read: %+v", b)
				}
			}
		}
	}
	for _, bad := range []string{"0,1", "0,0.5,0.25,1,1,1.5,1.5,2", "0,0.5,0.5,1,1,1.5,1.5,4"} {
		if _, err = a.profile(p, bad); err == nil {
			t.Fatal(bad)
		}
	}
	b := a
	b.Server.DroppedCommands++
	if _, err = b.profile(p, bounds); err == nil {
		t.Fatal("command overflow accepted")
	}
	b = a
	b.ServerMinusPhoneLowerUS = 42000
	if _, err = b.profile(p, bounds); err == nil {
		t.Fatal("contradictory causal clocks accepted")
	}
	p[0][0].Probes[0].Eligible = 255
	if _, err = analyze(p).profile(p, bounds); err == nil {
		t.Fatal("changing membership accepted")
	}
}
func TestRejectGapsAndCrossSession(t *testing.T) {
	p, s := archive(t, false), archive(t, true)
	if _, err := match(p, map[string]stream{"wrong": s["itom-2-0-rc8/"+sessionKey]}); err == nil {
		t.Fatal("unrelated server accepted")
	}
	s["itom-2-0-rc8/"+sessionKey][0].Sequence++
	if _, err := match(p, s); err == nil {
		t.Fatal("gap accepted")
	}
	if err := scan(strings.NewReader("{"), true, s); err == nil {
		t.Fatal("truncated capture accepted")
	}
}

func TestPhaseKeepsCrossBoundaryTimeoutAndDecline(t *testing.T) {
	rows := stream{&window{Probes: []probe{
		{Kind: "admitted", AtUS: 1000, Token: 1}, {Kind: "declined", AtUS: 1200, Reason: "feedback"},
		{Kind: "admitted", AtUS: 1400, Token: 2, Slot: 6}, {Kind: "admitted", AtUS: 1600, Token: 3},
		{Kind: "returned", AtUS: 5000, Token: 1, ElapsedUS: 4000}, {Kind: "timeout", AtUS: 2000000, Token: 2},
	}}}
	out := (report{}).phases(rows, [8]int64{0, 2000, 2000, 6000, 6000, 2e6, 2e6, 3e6})
	p := out["idle"]
	if p.Admitted != 3 || p.Timeouts != 1 || p.WithoutOutcome != 1 || p.Declined["feedback"] != 1 || p.RTT["adaptive"].MedianMS != 4 || out["download"].Admitted != 0 {
		t.Fatal(out)
	}
}

func TestFieldBuildAndTransientGrantEvidence(t *testing.T) {
	if supportedBuild("itom-2-0-rc100") || supportedBuild("") {
		t.Fatal("unknown revision accepted")
	}
	for _, revision := range []string{"itom-2-0-rc9", "itom-2-0-rc10", "itom-2-0-rc11", "itom-2-0-rc12", "itom-2-0-rc13", "itom-2-0-rc14", "itom-2-0-rc15", "itom-2-0-rc16", "itom-2-0-rc17", "itom-2-0-rc18", "itom-2-0-rc19", "itom-2-0-rc20"} {
		t.Run(revision, func(t *testing.T) {
			if !supportedBuild(revision) {
				t.Fatal("unsupported revision")
			}
			checkGrantEvidence(t, revision)
		})
	}
}

func checkGrantEvidence(t *testing.T, revision string) {
	t.Helper()
	phone, server := archive(t, false), archive(t, true)
	const oldKey = "itom-2-0-rc8/" + sessionKey
	key := revision + "/" + sessionKey
	upgrade := func(m map[string]stream) {
		m[key] = m[oldKey]
		delete(m, oldKey)
	}
	upgrade(phone)
	if _, err := match(phone, server); err == nil {
		t.Fatal("different revisions joined")
	}
	upgrade(server)
	if _, err := match(phone, server); err == nil {
		t.Fatal("missing account evidence")
	}
	for _, m := range []map[string]stream{phone, server} {
		for _, w := range m[key] {
			w.Grant = &mailstream.FieldGrant{Ceiling: 8, Committed: 8, Union: 8, PeakUnion: 8}
		}
	}
	p, err := match(phone, server)
	if err != nil {
		t.Fatal(err)
	}
	const bounds = "0,0.5,0.5,1,1,1.5,1.5,2"
	if _, err := analyze(p).profile(p, bounds); err != nil {
		t.Fatal(err)
	}
	p[1][0].Grant.PeakUnion = 9
	if _, err := analyze(p).profile(p, bounds); err == nil {
		t.Fatal("transient ninth lane accepted")
	}
}

func TestDataStressSelectsOnlyLargeSuccessfulAppends(t *testing.T) {
	p, err := match(archive(t, false), archive(t, true))
	if err != nil {
		t.Fatal(err)
	}
	const bounds = "0,0.5,0.5,1,1,1.5,1.5,2"
	a := analyze(p)
	a.DataStress = true
	for side := range p {
		if _, err := a.profile(p, bounds); err == nil {
			t.Fatal("missing paired DATA accepted")
		}
		w := p[side][0]
		for _, c := range [][9]int64{
			{0, 402000, 9, 4, 1, 262144}, {0, 432000, 9, 4, 1, 328950},
			{0, 900000, 9, 4, 1, 262143}, {0, 900000, 9, 4, -1, 328950},
			{0, 900000, 9, 2, 1, 328950}, {0, 900000, 11, 4, 1, 328950},
		} {
			w.Commands = append(w.Commands, c)
		}
	}
	m, err := a.profile(p, bounds)
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range m[0] {
		if side[0].Data != ([8]uint16{6: 417}) || side[0].Fetch[6] != 14 || side[0].Append[6] != 54 || side[1].Data != ([8]uint16{}) {
			t.Fatal(side)
		}
	}
	a.DataStress = false
	old, err := a.profile(p, bounds)
	if err != nil || old[0][0][0].Data != ([8]uint16{}) {
		t.Fatal("default profile changed", err)
	}
}

func TestReaderBlocksFromFieldWindows(t *testing.T) {
	p, err := match(archive(t, false), archive(t, true))
	if err != nil {
		t.Fatal(err)
	}
	const bounds = "0,0.5,0.5,1,1,1.5,1.5,2"
	a := analyze(p)
	a.StallStress = true
	if _, err := a.profile(p, bounds); err == nil {
		t.Fatal("missing stalls")
	}
	p[1][3].Commands = append(p[1][3].Commands,
		[9]int64{520000, 410000, 9, 2, 1, 300000, 340000},
		[9]int64{510000, 410000, 10, 1, 1, 200, 253000},
		[9]int64{525000, 430000, 1, 2, -1, 0, 410000},
		[9]int64{515000, 450000, 2, 2, 1, 600000, 16000})
	m, err := a.profile(p, bounds)
	if err != nil {
		t.Fatal(err)
	}
	first, second := m[1][1][0], m[1][1][1]
	if first.DataRead[6].Start != 20 || first.DataRead[6].Until != 360 || second.DataRead[6].Start != 0 || second.DataRead[6].Until != 110 || first.ControlRead[7].Until != 263 || second.ControlRead[7].Until != 13 {
		t.Fatal(first, second)
	}
	if first.DataRead[0].Until != 0 || first.DataRead[1].Until != 0 || m[1][0][0].DataRead[6].Until != 0 || first.Fetch[6] != 14 {
		t.Fatal("wrong role, side, transfer or command")
	}
	p[1][3].Commands = append(p[1][3].Commands, [9]int64{515000, 5000, 2, 2, 1, 10, 210000})
	if _, err := a.profile(p, bounds); err == nil {
		t.Fatal("bad first row time")
	}
}
