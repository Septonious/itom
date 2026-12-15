// Command fieldcapture joins paired phone and primary archives without extracting
// any files or passing private metadata into the simulator.
package main

import (
	"archive/zip"
	"bufio"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"itom.local/mailstream"
)

type window = mailstream.FieldWindow
type probe = mailstream.FieldProbe
type stream []*window
type pair [2]stream
type record struct {
	Event, Revision string
	Server          bool
	Window          *window
}

const legacyFieldBuild = "itom-2-0-rc8"

func supportedBuild(revision string) bool {
	switch revision {
	case legacyFieldBuild, "itom-2-0-rc9", "itom-2-0-rc10", "itom-2-0-rc11", "itom-2-0-rc12", "itom-2-0-rc13", "itom-2-0-rc14", "itom-2-0-rc15", "itom-2-0-rc16", "itom-2-0-rc17", "itom-2-0-rc18", "itom-2-0-rc19", "itom-2-0-rc20":
		return true
	}
	return false
}

func readArchive(name string, server bool, groups map[string]stream) error {
	z, err := zip.OpenReader(name)
	if err != nil {
		return err
	}
	defer z.Close()
	count := 0
	for _, entry := range z.File {
		if !strings.Contains(entry.Name, "transport-trace.jsonl") {
			continue
		}
		count++
		if count > 14 || entry.UncompressedSize64 > 16<<20 {
			return errors.New("trace exceeds file budget")
		}
		f, err := entry.Open()
		if err != nil {
			return err
		}
		err = scan(f, server, groups)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
func scan(r io.Reader, server bool, groups map[string]stream) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 2<<20)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var e record
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return fmt.Errorf("incomplete JSONL: %w", err)
		}
		if e.Event != "field_window_v1" {
			continue
		}
		w := e.Window
		if e.Server != server || !supportedBuild(e.Revision) || w == nil || w.Sequence == 0 || w.ElapsedUS <= 0 || w.ElapsedUS > 1<<55 || len(w.Commands) > 512 || len(w.Probes) > 128 {
			return errors.New("wrong build, side or window")
		}
		if _, err := hex.DecodeString(w.Pair); len(w.Pair) != 24 || err != nil {
			return errors.New("invalid pairing label")
		}
		key := e.Revision + "/" + w.Pair
		if g := w.Grant; g != nil && (g.Ceiling < 2 || g.Ceiling > 20 || g.Committed < 2 || g.Committed > g.Ceiling ||
			g.Union < g.Committed || g.PeakUnion < g.Union || g.PeakUnion > 20) {
			return errors.New("invalid account evidence")
		}
		if len(groups[key]) >= 1202 {
			return errors.New("window limit")
		}
		for _, c := range w.Commands {
			if c[0] < 0 || c[0] > w.ElapsedUS+1000000 || c[1] < 0 || c[1] > 1<<50 || c[2] < 1 || c[2] > 20 || c[3] < 1 || c[3] > 7 {
				return errors.New("invalid command")
			}
		}
		for _, e := range w.Probes {
			if e.AtUS < 0 || e.AtUS > w.ElapsedUS+1000000 || e.Slot < 0 || e.Slot > 20 || e.ElapsedUS < 0 || e.ElapsedUS > 1<<50 {
				return errors.New("invalid probe")
			}
		}
		groups[key] = append(groups[key], w)
		if len(groups) > 2 {
			return errors.New("mixed generations")
		}
	}
	return sc.Err()
}

func match(phone, server map[string]stream) (pair, error) {
	if len(phone) != 1 {
		return pair{}, errors.New("expected one phone trace with diagnostics on")
	}
	var paired pair
	for k, rows := range phone {
		paired = pair{rows, server[k]}
		if !strings.HasPrefix(k, legacyFieldBuild+"/") {
			for _, side := range paired {
				if !slices.ContainsFunc(side, func(w *window) bool { return w.Grant != nil }) {
					return pair{}, errors.New("missing account grant evidence")
				}
			}
		}
	}
	for _, rows := range paired {
		if len(rows) < 2 {
			return pair{}, errors.New("matching primary trace unavailable")
		}
		slices.SortFunc(rows, func(a, b *window) int { return cmp.Compare(a.Sequence, b.Sequence) })
		for i, w := range rows {
			if i > 0 && (w.Sequence != rows[i-1].Sequence+1 || w.ElapsedUS <= rows[i-1].ElapsedUS) {
				return pair{}, errors.New("duplicate, gap or reset in trace sequence")
			}
		}
	}
	return paired, nil
}

func run() error {
	bounds := flag.String("windows", "", "eight comma-separated phone elapsed seconds, start and stop of idle, download, upload, recovery")
	out := flag.String("out", "", "new numeric provider CSV (requires -windows)")
	stress := flag.Bool("reader-stress", false, "diagnostic only: p95 of all successful CONTROL reads in each bin, including nonempty reads")
	stallStress := flag.Bool("stall-stress", false, "include DATA tag floors and one calendar interval per observed slow CONTROL or DATA first row")
	dataStress := flag.Bool("data-stress", false, "include large DATA APPEND median times as diagnostic tag occupancy floors")
	flag.Parse()
	if flag.NArg() != 2 || *stress && *stallStress || ((*stress || *dataStress || *stallStress) && *out == "") || (*out == "") != (*bounds == "") {
		return errors.New("usage: fieldcapture [-windows intervals -out new.csv [-reader-stress | -stall-stress] [-data-stress]] phone.zip server.zip")
	}
	phone, server := map[string]stream{}, map[string]stream{}
	if err := readArchive(flag.Arg(0), false, phone); err != nil {
		return err
	}
	if err := readArchive(flag.Arg(1), true, server); err != nil {
		return err
	}
	p, err := match(phone, server)
	if err != nil {
		return err
	}
	a := analyze(p)
	a.ReaderStress = *stress
	a.DataStress = *dataStress || *stallStress
	a.StallStress = *stallStress
	if *bounds != "" {
		times, err := parseWindows(*bounds)
		if err != nil {
			return err
		}
		a.Phases = a.phases(p[0], times)
		a.describeSenders(p)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err = enc.Encode(a); err != nil {
		return err
	}
	if *out == "" {
		return nil
	}
	m, err := a.profile(p, *bounds)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = errors.Join(m.Write(f), f.Close())
	if err != nil {
		os.Remove(*out)
	}
	return err
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
