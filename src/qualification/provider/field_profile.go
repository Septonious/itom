package main

import (
	"errors"
	"os"
	"time"

	"itom.local/qualification/internal/fieldprofile"
)

// Historical snapshots have a two-second cadence. Only an explicit RC8
// profile selects the finer clock. Keep it separate from baseline policies.
func (f *fieldTail) interval() time.Duration {
	if f.route == "rc8-home" || f.route == "rc8-cell" {
		return fieldprofile.Interval
	}
	return 2 * time.Second
}

func loadFieldProfile(path string) (*serviceCapture, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, errors.New("invalid timing profile")
	}
	m, err := fieldprofile.Read(file)
	if err != nil {
		return nil, err
	}
	out := new(serviceCapture)
	for p, sides := range m {
		for side, bins := range sides {
			for _, bin := range bins {
				out[p][side] = append(out[p][side], serviceBin{bin.Fetch, bin.Append})
			}
		}
	}
	return out, nil
}
