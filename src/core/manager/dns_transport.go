package manager

import (
	"fmt"
	"itom.local/core/servercfg"
	"itom.local/mailstream"
	"strings"
)

func (u *UI) dnsTransport() error {
	if err := u.stopped(); err != nil {
		return err
	}
	c, err := servercfg.Load(u.db())
	if err != nil {
		return err
	}
	if c.DNS != nil {
		fmt.Fprintf(u.Out, "DNS: %s (%d resolvers), listen %s, parallel feedback: %t\n", c.DNS.Domain, len(c.DNS.Resolvers), c.DNS.Listen,c.DNS.ParallelFeedback)
	}
	domain, err := u.ask("DNS domain (empty disables DNS transport)")
	if err != nil {
		return err
	}
	var cfg *servercfg.DNSTransport
	if domain != "" {
		listen, err := u.ask("Local authoritative listen address (IP:port)")
		if err != nil {
			return err
		}
		raw, err := u.ask("Authorized resolver IP addresses (space or comma separated)")
		if err != nil {
			return err
		}
		resolvers := strings.Fields(strings.ReplaceAll(raw, ",", " "))
		mode,err:=u.ask("Parallel feedback [y/N]")
		if err!=nil {return err}
		mode=strings.ToLower(strings.TrimSpace(mode))
		if mode!="" && mode!="n" && mode!="no" && mode!="y" && mode!="yes" {
			return fmt.Errorf("enter y or n")
		}
		cfg = &servercfg.DNSTransport{DNSConfig: mailstream.DNSConfig{Domain: domain, Resolvers: resolvers, ParallelFeedback:mode=="y" || mode=="yes"}, Listen: listen}
		if err := cfg.Validate(); err != nil {
			return err
		}
	}
	if err := servercfg.Update(u.db(), func(c *servercfg.Config) error { c.DNS = cfg; return nil }); err != nil {
		return err
	}
	fmt.Fprintln(u.Out, "Saved. Start the service to apply changes. New invitations include the resolver list.")
	return nil
}
