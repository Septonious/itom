package tunnel

import (
	"context"
	"itom.local/core/servercfg"
	mailstream "itom.local/mailstream"
	"time"
)

func startDNSOnly(life context.Context, cancel context.CancelFunc, p servercfg.Profile, key []byte, identity string, trace *traceWriter, o ClientOptions) (*Client, error) {
	carrier, err := mailstream.NewDNSCarrier(life, *p.DNS, p.User.ID, key, o.DNSProtector, false)
	if err != nil {
		cancel()
		return nil, err
	}
	owned := false
	defer func() {
		if !owned {
			cancel()
			carrier.Close()
		}
	}()
	startup, stop := context.WithTimeout(life, 45*time.Second)
	defer stop()
	if err = carrier.WaitReady(startup); err != nil {
		return nil, err
	}
	session, err := mailstream.Connect(startup, &mailstream.AuxiliaryLink{Carrier: carrier}, identity, key)
	if err != nil {
		return nil, err
	}
	if err = verifyDataPath(startup, session); err != nil {
		session.Close()
		return nil, err
	}
	c := &Client{session: session, dnsOnly: carrier, profile: p, cancel: cancel, trace: trace, traceProbes: o.Diagnostics}
	owned = true
	c.workers.Go(func(){c.runExitProbe(life)})
	c.workers.Go(func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-life.Done():
				session.Close()
				return
			case <-session.Done():
				cancel()
				return
			case <-ticker.C:
				if carrier.Status().State == "failed" {
					session.Close()
					cancel()
					return
				}
				probe, finish := context.WithTimeout(life, 5*time.Second)
				_, _ = c.samplePing(probe)
				finish()
			}
		}
	})
	return c, nil
}
