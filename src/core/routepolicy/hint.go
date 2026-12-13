package routepolicy

import (
	"errors"
	"net/netip"
	"strings"

	"itom.local/core/datagram"
)

// A hint travels once, inside the authenticated stream OPEN. It must
// never change the address family, destination or choice of TCP/UDP.
func NamedHost(host, name string) (string, error) {
	if name == "" && !strings.Contains(host, "~") {
		return host, nil
	}
	h := canonicalHost(name)
	if !validHint(host, h) || strings.HasPrefix(name, ".") {
		return "", errors.New("invalid domain routing hint")
	}
	return host + "~" + h, nil
}

func validHint(host, name string) bool {
	ip, err := netip.ParseAddr(host)
	_, udp := datagram.Address(host)
	return (udp || (err == nil && ip.Is4())) && validDomain(name) && strings.Trim(name, "0123456789.") != ""
}

// SplitHost accepts legacy unannotated targets. Annotated OPENs may
// contain only a literal IPv4 destination or the internal UDP marker.
func SplitHost(host string) (string, string, error) {
	dest, name, ok := strings.Cut(host, "~")
	if !ok {
		return host, "", nil
	}
	if !validHint(dest, name) || canonicalHost(name) != name {
		return "", "", errors.New("invalid domain routing hint")
	}
	return dest, name, nil
}
