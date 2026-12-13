package relay

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"strings"
)

func validateIdentity(c Config) error {
	if c.DirectFallback != nil && *c.DirectFallback {
		return errors.New("a configured exit cannot enable direct fallback")
	}
	if c.Version == 0 && c.ExitSeed == "" && c.ExitPublic == "" {
		return nil
	}
	if c.Version != 2 {
		return errors.New("unknown exit pairing version")
	}
	pub, err := keyBytes(c.ExitPublic)
	if err != nil {
		return errors.New("invalid exit public key")
	}
	if c.ExitSeed != "" {
		seed, e := keyBytes(c.ExitSeed)
		if e != nil || !bytes.Equal(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey), pub) {
			return errors.New("inconsistent exit identity")
		}
	}
	return nil
}

// SetAddresses preserves the exit identity across a setup edit.
func SetAddresses(c Config, listen, address string) (Config, error) {
	if err := validTarget(listen); err != nil {
		return Config{}, err
	}
	if err := validTarget(address); err != nil {
		return Config{}, err
	}
	host, _, _ := net.SplitHostPort(address)
	if strings.TrimSpace(host) != host || host == "*" || net.ParseIP(host).IsUnspecified() {
		return Config{}, errors.New("enter an externally reachable exit address")
	}
	if c.ExitSeed == "" {
		pub, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return Config{}, err
		}
		var pairing [32]byte
		if _, err = rand.Read(pairing[:]); err != nil {
			return Config{}, err
		}
		c = Config{Version: 2, Key: hex.EncodeToString(pairing[:]), ExitSeed: hex.EncodeToString(private.Seed()), ExitPublic: hex.EncodeToString(pub)}
	}
	c.Listen, c.Address = listen, address
	return c, validateIdentity(c)
}

func Export(c Config) (Config, error) {
	if c.Version != 2 || c.ExitSeed == "" {
		return Config{}, errors.New("complete exit setup first")
	}
	if err := validateIdentity(c); err != nil {
		return Config{}, err
	}
	return Config{Version: 2, Address: c.Address, ExitPublic: c.ExitPublic, Key: c.Key}, nil
}
