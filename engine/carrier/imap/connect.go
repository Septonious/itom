package imap

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
)

// TLSConfig contains an explicit verified server identity and optional trust
// roots. The caller must own or be authorized to access this mailbox.
// A nil RootCAs uses the operating-system trust store. No insecure mode exists.
type TLSConfig struct {
	Address, ServerName string
	RootCAs             *x509.CertPool
	Timeout             time.Duration
	MaxMessageBytes     int64
}

// ConnectTLS returns an authenticated mailbox only after verified TLS and
// successful login. One bounded context covers TCP, TLS and authentication.
func ConnectTLS(ctx context.Context, cfg TLSConfig, username, password string) (*Mailbox, error) {
	if cfg.Address == "" || cfg.ServerName == "" || cfg.Timeout <= 0 || cfg.MaxMessageBytes <= 0 || cfg.MaxMessageBytes > 64<<20 || username == "" || password == "" {
		return nil, errors.New("invalid TLS mailbox configuration")
	}
	bounded, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(bounded, "tcp", cfg.Address)
	if err != nil {
		return nil, connectionContextError(bounded, err)
	}
	success := false
	var client *imapclient.Client
	defer func() {
		if !success {
			_ = conn.Close()
			if client != nil {
				_ = client.Close()
			}
		}
	}()
	deadline, _ := bounded.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(bounded, func() { _ = conn.Close(); close(done) })
	armed := true
	disarm := func() {
		if armed {
			armed = false
			if !stop() {
				<-done
			}
		}
	}
	defer disarm()
	secure := tls.Client(conn, &tls.Config{ServerName: cfg.ServerName, RootCAs: cfg.RootCAs, MinVersion: tls.VersionTLS12})
	if err := secure.HandshakeContext(bounded); err != nil {
		return nil, connectionContextError(bounded, err)
	}
	// One coalescing hint. Never block the decoder and never use an
	// unsolicited count as receipt evidence.
	changed := make(chan struct{}, 1)
	client = imapclient.New(secure, &imapclient.Options{
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{
			Mailbox: func(data *imapclient.UnilateralDataMailbox) {
				if data.NumMessages != nil {
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			},
		},
	})
	// The connection's closure unblocks the decoder and login on all errors.
	if err := client.WaitGreeting(); err != nil {
		return nil, connectionContextError(bounded, err)
	}
	if err := client.Login(username, password).Wait(); err != nil {
		// Never expose a server-supplied authentication response as a
		// credential diagnostic. Cancellation is a separate local outcome.
		return nil, connectionContextError(bounded, errors.New("IMAP authentication failed"))
	}
	disarm()
	if err := bounded.Err(); err != nil {
		return nil, err
	}
	if err := secure.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}
	mailbox, err := New(conn, client, cfg.MaxMessageBytes, cfg.Timeout)
	if err != nil {
		return nil, err
	}
	mailbox.changed = changed
	success = true
	return mailbox, nil
}

func connectionContextError(ctx context.Context, fallback error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fallback
}
