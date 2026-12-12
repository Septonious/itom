// qualmanifest emits deterministic local test inputs. It does not start a
// network, run a benchmark, or emit a qualification result.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"itom.local/engine/qualification"
	"os"
	"time"
)

func main() {
	profile := flag.String("profile", "home15", "home15, home60 or mobile")
	seed := flag.Int64("seed", 1, "fixture seed")
	mode := flag.String("literal", "minus", "sync, minus or plus")
	delay := flag.Duration("store-delay", 0, "home fixture service delay")
	flag.Parse()
	var c qualification.Campaign
	var e error
	switch *profile {
	case "home15":
		c, e = qualification.HomeCampaign(*mode, *seed, 15*time.Second, *delay)
	case "home60":
		c, e = qualification.HomeCampaign(*mode, *seed, 60*time.Second, *delay)
	case "mobile":
		if *delay != 0 {
			e = fmt.Errorf("mobile profile has declared service delays")
		} else {
			c, e = qualification.VariableCellularCampaign(*mode, *seed)
		}
	default:
		e = fmt.Errorf("unknown profile")
	}
	if e == nil {
		var h string
		h, e = c.SHA256()
		if e == nil {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			e = enc.Encode(struct {
				SHA256   string                 `json:"sha256"`
				Campaign qualification.Campaign `json:"campaign"`
			}{h, c})
		}
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
