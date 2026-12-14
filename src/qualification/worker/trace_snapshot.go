package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Both sides can rotate while the test runs. A missing optional rotation is
// normal. A whole missing side invalidates an observed-service comparison.
// Copy any surviving files even on failure to retain diagnostic evidence.
func snapshotTraces(state, output, label, frontend string) error {
	var problems []error
	for _, side := range []string{"server", "client"} {
		dir := filepath.Join(state, side)
		if side == "client" && frontend != "direct" {
			dir = filepath.Join(dir, "transport")
		}
		copied := false
		for _, suffix := range []string{"", ".1", ".2", ".3", ".4", ".5", ".6"} {
			file := "trace.jsonl" + suffix
			body, err := os.ReadFile(filepath.Join(dir, "transport-"+file))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				problems = append(problems, err)
				continue
			}
			if len(body) > 16<<20 {
				problems = append(problems, fmt.Errorf("%s %s exceeds trace file limit", side, file))
				continue
			}
			if len(body) == 0 {
				continue
			}
			if err = os.WriteFile(filepath.Join(output, label+"-"+side+"-"+file), body, 0600); err != nil {
				problems = append(problems, err)
				continue
			}
			copied = true
		}
		if !copied {
			problems = append(problems, fmt.Errorf("missing %s trace", side))
		}
	}
	return errors.Join(problems...)
}
