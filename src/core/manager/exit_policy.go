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
	"itom.local/core/relay"
	"itom.local/core/routepolicy"
)

func (u *UI) exitPolicyStatus() error {
	c, err := exitpolicy.Read(u.State)
	if err != nil {
		return err
	}
	fmt.Fprintf(u.Out, "Forwarding mode: %s · %d geo selectors · %d manual entries\n", modeName(c.Mode), len(c.Rulesets), len(c.Manual))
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

// Keep "all" on disk for existing servers. Only the manager calls it Full.
func modeName(mode string) string {
	switch mode {
	case exitpolicy.Direct:
		return "Direct"
	case exitpolicy.Selective:
		return "Selective"
	case exitpolicy.All:
		return "Full"
	default:
		return "Unknown"
	}
}

func (u *UI) pairedExit() (bool, error) {
	path := filepath.Join(u.State, "egress.json")
	cfg, err := relay.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, marker := os.Lstat(path + ".required"); errors.Is(marker, os.ErrNotExist) {
			return false, nil
		}
		return false, errors.New("required exit pairing missing")
	}
	if err != nil {
		return false, err
	}
	if cfg.DirectFallback != nil && *cfg.DirectFallback {
		return false, errors.New("managed exit cannot use direct fallback")
	}
	_, err = relay.New(cfg)
	return err == nil, err
}

func (u *UI) exitRouting() error {
	paired, pairErr := u.pairedExit()
	c, configErr := exitpolicy.Read(u.State)
	label := modeName(c.Mode)
	switch {
	case pairErr != nil:
		label = "Blocked (check exit pairing)"
	case !paired:
		label = "Direct (no exit paired)"
	case configErr != nil:
		label = "Invalid policy (check routing status)"
	}
	fmt.Fprintln(u.Out, "Forwarding mode:", label)
	fmt.Fprintln(u.Out, `0. Direct
1. Selective
2. Full

3. Import exit JSON and verify route
4. Show routing status
5. Selective rules
6. Check a route`)
	choice, err := u.ask("Selection (Enter to go back)")
	if err != nil {
		return err
	}
	switch choice {
	case "", "b", "B":
		return nil
	case "3":
		fmt.Fprintln(u.Out, "Paste the exported JSON and press Enter.")
		err = u.importExit(verifyExit)
		return errors.Join(err, u.routeStatus())
	case "4":
		return u.routeStatus()
	case "5":
		return u.editExitRules()
	}
	if configErr != nil {
		return configErr
	}
	switch choice {
	case "6":
		return u.checkExitRoute(c)
	case "0":
		c.Mode = exitpolicy.Direct
	case "1":
		c.Mode = exitpolicy.Selective
	case "2":
		c.Mode = exitpolicy.All
	default:
		return errors.New("enter a menu number")
	}
	if pairErr != nil {
		return pairErr
	}
	if !paired && c.Mode != exitpolicy.Direct {
		return errors.New("import and verify an exit with option 3 first")
	}
	return u.saveExitPolicy(c, false)
}

func (u *UI) editExitRules() error {
	fmt.Fprintln(u.Out, `1. Show rules
2. Replace GeoIP and GeoSite selectors
3. Replace manual list
4. Restore default preset
5. Refresh GeoData now
0. Back`)
	choice, err := u.ask("Selection")
	if err != nil || choice == "" || choice == "0" {
		return err
	}
	c, err := exitpolicy.Read(u.State)
	if err != nil {
		if choice != "4" {
			return err
		}
		// The live policy requires the exit when the stored rules cannot be read.
		c = exitpolicy.Config{Mode: exitpolicy.All}
	}
	switch choice {
	case "1":
		fmt.Fprintf(u.Out, "Geo selectors\n%s\nManual\n%s\n", strings.Join(c.Rulesets, "\n"), strings.Join(c.Manual, "\n"))
		return nil
	case "2":
		fmt.Fprintln(u.Out, "Examples  geoip:telegram   geosite:category-ai-!cn")
		c.Rulesets, err = u.readList(128)
	case "3":
		fmt.Fprintln(u.Out, "Use an IP, CIDR, domain suffix or full:exact.example")
		c.Manual, err = u.readList(256)
	case "4":
		preset := exitpolicy.Default()
		c.Rulesets, c.Manual = preset.Rulesets, preset.Manual
	case "5":
		if len(c.Rulesets) == 0 {
			return errors.New("no geo selectors configured")
		}
		c.Mode = exitpolicy.Selective
		if _, err = u.refreshExit(c); err != nil {
			return err
		}
		fmt.Fprintln(u.Out, "GeoData verified. Mode unchanged.")
		return nil
	default:
		return errors.New("enter a menu number")
	}
	if err != nil {
		return err
	}
	return u.saveExitPolicy(c, true)
}

// A rule edit validates the selective matcher, even when it is inactive.
// Switching modes never changes saved rules or the verified exit pairing.
func (u *UI) saveExitPolicy(c exitpolicy.Config, rulesOnly bool) error {
	prompt := fmt.Sprintf("Apply %s to new connections? [y/N]", modeName(c.Mode))
	validate := c
	if rulesOnly {
		prompt = "Save selective rules without changing mode? [y/N]"
		validate.Mode = exitpolicy.Selective
	}
	answer, err := u.ask(prompt)
	if err != nil || !strings.EqualFold(answer, "y") {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if _, err = exitpolicy.Parse(b); err != nil {
		return err
	}
	if _, err = exitpolicy.Cached(u.State, validate); errors.Is(err, os.ErrNotExist) {
		_, err = u.refreshExit(validate)
	}
	if err != nil {
		return err
	}
	if err = writePrivate(filepath.Join(u.State, exitpolicy.File), c); err != nil {
		return err
	}
	if rulesOnly {
		fmt.Fprintln(u.Out, "Selective rules saved.")
	} else {
		fmt.Fprintf(u.Out, "Forwarding mode: %s. New connections use this mode after reload.\n", modeName(c.Mode))
	}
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
