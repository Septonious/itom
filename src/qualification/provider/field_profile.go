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

func loadFieldProfile(path string) (*fieldprofile.Matrix, error) {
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
	return fieldprofile.Read(file)
}

// Frozen two-class fixtures have no observations for DATA tags.
func (c *serviceCapture) matrix() *fieldprofile.Matrix {
	if c == nil {
		return nil
	}
	out := new(fieldprofile.Matrix)
	for p, sides := range c {
		for side, bins := range sides {
			for _, b := range bins {
				out[p][side] = append(out[p][side], fieldprofile.Bin{Fetch: b.fetch, Append: b.append})
			}
		}
	}
	return out
}
