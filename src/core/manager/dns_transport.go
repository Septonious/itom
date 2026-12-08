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
		fmt.Fprintf(u.Out, "DNS: %s (%d resolvers), listen %s\n", c.DNS.Domain, len(c.DNS.Resolvers), c.DNS.Listen)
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
		cfg = &servercfg.DNSTransport{DNSConfig: mailstream.DNSConfig{Domain: domain, Resolvers: resolvers}, Listen: listen}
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
