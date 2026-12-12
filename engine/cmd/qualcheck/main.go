// qualcheck validates recorded local qualification evidence. It has no network
// access, launches no processes, and never collects observations itself.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"itom.local/engine/internal/reportio"
	"itom.local/engine/internal/strictjson"
	"itom.local/engine/qualification"
)

const maxInput = 128 << 20

type request struct {
	Version             int
	Campaigns           []qualification.Campaign
	Baseline, Candidate []qualification.ObservedRun
	Gate                qualification.CampaignPolicy
	Comparison          qualification.ComparisonPolicy
	RequiredRepeats     int
}

type response struct {
	Version       int                                `json:"version"`
	Passed        bool                               `json:"passed"`
	Error         string                             `json:"error,omitempty"`
	ReportedPairs int                                `json:"reported_pairs"`
	Results       []qualification.ObservedComparison `json:"results,omitempty"`
}

func check(in io.Reader, out io.Writer) int {
	report := response{Version: 1}
	fail := func(err error) int {
		report.Error = err.Error()
		if reportio.Encode(out, report) != nil {
			return 2
		}
		return 1
	}
	var r request
	if err := strictjson.Decode(in, maxInput, &r); err != nil {
		return fail(fmt.Errorf("invalid request: %w", err))
	}
	if r.Version != 1 {
		return fail(errors.New("unsupported request version"))
	}
	// This tool is the full cohort gate, not a way to relax the minimum to one.
	if r.RequiredRepeats < 3 || r.RequiredRepeats > 20 {
		return fail(errors.New("required repeats must be between 3 and 20"))
	}
	results, err := qualification.CompareObservedRepeats(r.Campaigns, r.Baseline, r.Candidate, r.Gate, r.Comparison, r.RequiredRepeats)
	report.Results = results
	report.ReportedPairs = len(results)
	if err != nil {
		// CompareObservedRepeats includes a partial failed pair on errors from
		// that pair. Passed is the only verdict.
		return fail(err)
	}
	report.Passed = true
	if err := reportio.Encode(out, report); err != nil {
		return 2
	}
	return 0
}

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: qualcheck < evidence.json > verdict.json")
		os.Exit(2)
	}
	os.Exit(check(os.Stdin, os.Stdout))
}
