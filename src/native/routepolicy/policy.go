// Package routepolicy keeps the native routing API backed by the same
// domain, address and GeoData parser as the server.
package routepolicy

import "itom.local/core/routepolicy"

type Action = routepolicy.Action
type Decision = routepolicy.Decision
type Policy = routepolicy.Policy

const (
	Block  = routepolicy.Block
	VPN    = routepolicy.VPN
	Direct = routepolicy.Direct
)

func Load(raw, dir string) (*Policy, error) { return routepolicy.Load(raw, dir) }
