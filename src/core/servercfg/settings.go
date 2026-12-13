package servercfg

import (
	"net/netip"

	"itom.local/core/wire"
)

// FutureResolvers are reserved server metadata. Never use them for application
// DNS, transport bootstrap, or as an instruction to enable another carrier.
type FutureResolvers struct {
	Primary string `json:"primary"`
	Backup  string `json:"backup"`
}

func (r FutureResolvers) Valid() bool {
	var prev netip.Addr
	for _, s := range []string{r.Primary, r.Backup} {
		if s == "" {
			continue
		}
		ip, err := netip.ParseAddr(s)
		if err != nil || ip.Zone() != "" {
			return false
		}
		ip = ip.Unmap()
		if ip.IsUnspecified() || ip.IsMulticast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) || ip == prev {
			return false
		}
		prev = ip
	}
	return r.Backup == "" || r.Primary != ""
}

// Only these public values are available through a session's local endpoint.
// The server selects the notice from the authenticated profile, never a request.
type ClientSettings struct {
	Version         int             `json:"version"`
	FutureResolvers FutureResolvers `json:"future_resolvers"`
	Notice          wire.Notice     `json:"notice"`
}

func (c Config) SettingsForClient(uid string) ClientSettings {
	return ClientSettings{Version: 1, FutureResolvers: c.FutureResolvers, Notice: c.NoticeForClient(uid)}
}

func (s ClientSettings) Valid() bool {
	return s.Version == 1 && s.FutureResolvers.Valid() && s.Notice.Revision <= wire.MaxOffset && wire.ValidNoticeText(s.Notice.Text) && (s.Notice.Revision != 0 || s.Notice.Text == "")
}

const MinimumProfileAccounts = 2
const MaximumProfileAccounts = 20

func ValidProfileSize(n int) bool { return n >= MinimumProfileAccounts && n <= MaximumProfileAccounts }
