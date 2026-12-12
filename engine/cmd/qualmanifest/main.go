// qualmanifest emits deterministic local test inputs. It does not start a
// network, run a benchmark, or emit a qualification result.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"itom.local/engine/qualification"
)

type manifest struct {
	SHA256 string                 `json:"sha256"`
	Campaign qualification.Campaign `json:"campaign"`
}

func run(args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("qualmanifest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	profile := flags.String("profile", "home15", "home15, home60 or mobile")
	seed := flags.Int64("seed", 1, "fixture seed")
	mode := flags.String("literal", "minus", "sync, minus or plus")
	delay := flags.Duration("store-delay", 0, "home fixture service delay")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}

	var c qualification.Campaign
	var err error
	switch *profile {
	case "home15":
		c, err = qualification.HomeCampaign(*mode, *seed, 15*time.Second, *delay)
	case "home60":
		c, err = qualification.HomeCampaign(*mode, *seed, 60*time.Second, *delay)
	case "mobile":
		if *delay != 0 {
			err = errors.New("mobile profile has declared service delays")
		} else {
			c, err = qualification.VariableCellularCampaign(*mode, *seed)
		}
	default:
		err = errors.New("unknown profile")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	hash, err := c.SHA256()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := json.MarshalIndent(manifest{SHA256: hash, Campaign: c}, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	raw = append(raw, '\n')
	n, err := out.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
