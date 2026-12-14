package tunnel

import "strings"

// Distribution belongs to the package, never to an imported profile. Android
// shares one AAR between the side-by-side RC and the standard ITOM package.
type Distribution uint8

const (
	EngineBuild Distribution = iota // CLI and Go tools follow the compiled revision
	FieldBuild
	StandardBuild
)

func (d Distribution) accountLimit(revision string) int {
	if d == FieldBuild || d == EngineBuild && strings.Contains(revision, "-rc") {
		return 8
	}
	return 0
}

// Apply after profile validation. Leave the authenticated inventory and the
// stored profile intact so spare accounts remain available for replacement.
func (d Distribution) requestedAccounts(configured, requested int) int {
	if requested == 0 {
		requested = configured
	}
	if limit := d.accountLimit(TransportRevision); limit > 0 {
		return min(requested, limit)
	}
	return requested
}
