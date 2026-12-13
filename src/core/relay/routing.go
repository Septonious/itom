package relay

import (
	"context"
	"net"
	"net/netip"
	"path/filepath"
	"strings"

	"itom.local/core/datagram"
	"itom.local/core/exitpolicy"
	"itom.local/mailstream"
)

// Attach the live server policy only to the manager-owned production route.
// Explicit Dialer and verification calls always test the actual paired exit.
func OpenManagedRoutes(ctx context.Context, path string, log func(string)) (*Routes, error) {
	r, err := OpenRoutesWithLog(path, log)
	if err != nil {
		return nil, err
	}
	r.policy = exitpolicy.Watch(ctx, filepath.Dir(path), log)
	return r, nil
}

// DialNamed uses the original phone hostname solely for selection. Both
// egress choices still receive the same validated numeric endpoint.
func (r *Routes) DialNamed(ctx context.Context, target, name string, direct func(context.Context, string) (net.Conn, error)) (net.Conn, error) {
	d, err := r.current()
	if err != nil {
		return nil, err
	}
	if d == nil {
		return direct(ctx, target)
	}
	if r.policy != nil {
		p := r.policy.Current()
		if p.Mode == exitpolicy.Direct {
			return direct(ctx, target)
		}
		if p.Mode == exitpolicy.Selective && !strings.EqualFold(target, RTTTarget) {
			host, _, err := net.SplitHostPort(target)
			if err != nil {
				return nil, mailstream.ErrProtocol
			}
			ip, ok := datagram.Address(host)
			if !ok {
				ip, _ = netip.ParseAddr(host)
				if !ip.IsValid() {
					name = host
				}
			}
			if !p.Forward(name, ip) {
				r.selectedDirect.Add(1)
				return direct(ctx, target)
			}
		}
	}
	if !strings.EqualFold(target, RTTTarget) {
		r.selectedExit.Add(1)
	}
	return d.Dial(ctx, target, direct)
}
