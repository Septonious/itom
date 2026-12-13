package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"itom.local/core/exitpolicy"
	"itom.local/core/routepolicy"
)

func (u *UI) exitPolicyStatus() error {
	c, err := exitpolicy.Read(u.State)
	if err != nil {
		return err
	}
	fmt.Fprintf(u.Out, "Forwarding %s · %d geo selectors · %d manual entries\n", c.Mode, len(c.Rulesets), len(c.Manual))
	if c.Mode == exitpolicy.Selective && len(c.Rulesets) > 0 {
		r, e := exitpolicy.Status(u.State)
		if e != nil {
			fmt.Fprintln(u.Out, "Waiting for verified GeoData. All traffic uses the exit until ready.")
		} else {
			fmt.Fprintf(u.Out, "GeoData %s · last check %s · refresh every 24 h\n", r.SHA[:12], r.Checked.Format(time.RFC3339))
		}
	}
	return nil
}

func (u *UI) readList(limit int) ([]string, error) {
	fmt.Fprintln(u.Out, "Enter one per line. Blank finishes, '-' alone clears the list.")
	list := []string{}
	for {
		line, err := u.ask("Rule")
		if err != nil {
			return nil, err
		}
		if line == "" {
			if len(list) == 0 {
				return nil, errors.New("no changes")
			}
			return list, nil
		}
		if line == "-" && len(list) == 0 {
			return list, nil
		}
		if len(list) >= limit || len(line) > 1024 || strings.HasPrefix(line, "#") {
			return nil, errors.New("invalid or excessive rules")
		}
		list = append(list, line)
	}
}

func (u *UI) manageExitPolicy(choice string) error {
	c, err := exitpolicy.Read(u.State)
	if err != nil {
		if choice != "6" {
			return err
		}
		c = exitpolicy.Default()
	}
	switch choice {
	case "3":
		fmt.Fprintf(u.Out, "Mode %s\nGeo selectors\n%s\nManual\n%s\n", c.Mode, strings.Join(c.Rulesets, "\n"), strings.Join(c.Manual, "\n"))
		return nil
	case "4":
		fmt.Fprintln(u.Out, "Examples  geoip:telegram   geosite:category-ai-!cn")
		c.Rulesets, err = u.readList(128)
		c.Mode = exitpolicy.Selective
	case "5":
		fmt.Fprintln(u.Out, "Use an IP, CIDR, domain suffix or full:exact.example")
		c.Manual, err = u.readList(256)
		c.Mode = exitpolicy.Selective
	case "6":
		c = exitpolicy.Default()
	case "7":
		c.Mode = exitpolicy.All
	case "8":
		c.Mode = exitpolicy.Direct
	case "9":
		c.Mode = exitpolicy.Selective
	case "10":
		if len(c.Rulesets) == 0 {
			return errors.New("no geo selectors configured")
		}
		c.Mode = exitpolicy.Selective
		if _, err = u.refreshExit(c); err != nil {
			return err
		}
		fmt.Fprintln(u.Out, "GeoData verified. Mode unchanged.")
		return nil
	case "11":
		return u.checkExitRoute(c)
	default:
		return errors.New("unknown policy action")
	}
	if err != nil {
		return err
	}
	answer, err := u.ask(fmt.Sprintf("Apply %s to new connections? [y/N]", c.Mode))
	if err != nil {
		return err
	}
	if !strings.EqualFold(answer, "y") {
		return nil
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if _, err = exitpolicy.Parse(b); err != nil {
		return err
	}
	if _, err = exitpolicy.Cached(u.State, c); errors.Is(err, os.ErrNotExist) {
		_, err = u.refreshExit(c)
	}
	if err != nil {
		return err
	}
	if err = writePrivate(filepath.Join(u.State, exitpolicy.File), c); err != nil {
		return err
	}
	fmt.Fprintln(u.Out, "Saved. New streams use the new policy after reload. Forwarding requires a verified pairing.")
	return nil
}

func (u *UI) refreshExit(c exitpolicy.Config) (*exitpolicy.Policy, error) {
	fmt.Fprintln(u.Out, "Checking the release and verifying both databases…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return exitpolicy.Update(ctx, u.State, c)
}

func (u *UI) checkExitRoute(c exitpolicy.Config) error {
	line, err := u.ask("Domain, IP, or domain and IP separated by a space")
	if err != nil {
		return err
	}
	fields := strings.Fields(line)
	if len(fields) < 1 || len(fields) > 2 {
		return errors.New("expected domain and/or IP")
	}
	var name string
	ip, err := netip.ParseAddr(fields[0])
	if err != nil {
		name = fields[0]
		if _, e := routepolicy.NamedHost("192.0.2.1", name); e != nil {
			return e
		}
		if len(fields) == 2 {
			ip, err = netip.ParseAddr(fields[1])
			if err != nil {
				return err
			}
		}
	} else if len(fields) > 1 {
		return errors.New("domain goes first")
	}
	if ip.Zone() != "" {
		return errors.New("scoped IP unsupported")
	}
	p, err := exitpolicy.Cached(u.State, c)
	if err != nil {
		return err
	}
	dest := "direct"
	if p.Forward(name, ip) {
		dest = "exit"
	}
	fmt.Fprintf(u.Out, "Policy decision  %s  (supplied inputs only, no DNS or connectivity check)\n", dest)
	return nil
}
