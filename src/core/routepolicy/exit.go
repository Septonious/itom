package routepolicy

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

// Exit is an immutable union of the two sources. No app defaults (ads,
// country overrides, update domains, etc.) implicitly apply on the server.
type Exit struct {
	manual   []rule
	sites    []*domains
	prefixes map[netip.Prefix]struct{}
	bits     []int
}

func (e *Exit) Match(host string, ip netip.Addr) bool {
	h := canonicalHost(host)
	ip = ip.Unmap()
	for _, r := range e.manual {
		switch r.kind {
		case "ip":
			if ip.IsValid() && r.prefix.Contains(ip) {
				return true
			}
		case "full":
			if h == r.value {
				return true
			}
		case "domain":
			if suffixMatch(h, r.value) {
				return true
			}
		}
	}
	for _, b := range e.bits {
		if b <= ip.BitLen() && ip.IsValid() {
			if _, ok := e.prefixes[netip.PrefixFrom(ip, b).Masked()]; ok {
				return true
			}
		}
	}
	for _, s := range e.sites {
		if s.match(h) {
			return true
		}
	}
	return false
}

func tags(lines []string) (map[string]bool, map[string]bool, error) {
	sites, ips := make(map[string]bool), make(map[string]bool)
	if len(lines) > 128 {
		return nil, nil, errors.New("at most 128 geo selectors")
	}
	for _, line := range lines {
		kind, key, ok := strings.Cut(strings.ToLower(strings.TrimSpace(line)), ":")
		if !ok || len(key) == 0 || len(key) > 128 || strings.HasSuffix(key, ".") || strings.ContainsAny(key, ":/ \t\r\n") {
			return nil, nil, fmt.Errorf("invalid selector %q", line)
		}
		switch kind {
		case "geoip":
			ips[key] = true
		case "geosite":
			sites[key] = true
		default:
			return nil, nil, fmt.Errorf("expected geoip: or geosite: in %q", line)
		}
	}
	return sites, ips, nil
}

// Select categories from V2Ray's repeated field 1. The release's GeoSite
// file exceeds the Android 64 MiB limit. Skip unselected categories directly
// from the reader and bound both the input and the selected subset.
func selectData(path string, wanted map[string]bool) ([]byte, error) {
	if len(wanted) == 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 160<<20 {
		return nil, errors.New("invalid geo file size")
	}
	reader := bufio.NewReaderSize(f, 64<<10)
	var out []byte
	for {
		tag, err := binary.ReadUvarint(reader)
		if err == io.EOF {
			return out, nil
		}
		if err != nil || tag != 10 {
			return nil, errors.New("invalid geodata record")
		}
		size, err := binary.ReadUvarint(reader)
		if err != nil || size < 3 || size > 160<<20 {
			return nil, errors.New("invalid geodata record length")
		}
		head, err := reader.Peek(int(min(size, 266)))
		if err != nil || head[0] != 10 {
			return nil, errors.New("missing geo category")
		}
		n, k := binary.Uvarint(head[1:])
		if k <= 0 || n == 0 || n > 250 || int(n)+k+1 > len(head) {
			return nil, errors.New("invalid geo category")
		}
		name := normalize(string(head[1+k : 1+k+int(n)]))
		if !wanted[name] {
			if _, err = io.CopyN(io.Discard, reader, int64(size)); err != nil {
				return nil, err
			}
			continue
		}
		if uint64(len(out))+size+11 > maxData {
			return nil, errors.New("selected geodata exceeds 64 MiB")
		}
		out = binary.AppendUvarint(append(out, 10), size)
		start := len(out)
		out = append(out, make([]byte, int(size))...)
		if _, err = io.ReadFull(reader, out[start:]); err != nil {
			return nil, err
		}
	}
}

// LoadExit accepts one manual list of individual addresses, CIDRs,
// exact names or domain suffixes and a separate list of dataset selectors.
func LoadExit(dir string, sets, manual []string) (*Exit, error) {
	names, ipNames, err := tags(sets)
	if err != nil {
		return nil, err
	}
	rules, err := parseRules(manual)
	if err != nil {
		return nil, err
	}
	if len(names)+len(ipNames)+len(rules) == 0 {
		return nil, errors.New("empty selection")
	}
	for _, r := range rules {
		if r.kind != "ip" && strings.Trim(r.value, "0123456789.") == "" {
			return nil, errors.New("invalid manual address")
		}
		if r.kind != "domain" && r.kind != "full" && r.kind != "ip" {
			return nil, errors.New("place geo selectors in rulesets")
		}
		if r.kind == "ip" && strings.Contains(r.value, "%") {
			return nil, errors.New("scoped IP in manual list")
		}
	}
	raw, err := selectData(filepath.Join(dir, "geosite.dat"), names)
	if err != nil {
		return nil, err
	}
	groups, err := loadSites(raw, names, names)
	if err != nil {
		return nil, err
	}
	e := &Exit{manual: rules}
	for key, d := range groups {
		if len(d.full)+len(d.suffix)+len(d.keywords)+len(d.regexps) == 0 {
			return nil, fmt.Errorf("empty geosite:%s", key)
		}
		e.sites = append(e.sites, d)
	}
	raw, err = selectData(filepath.Join(dir, "geoip.dat"), ipNames)
	if err != nil {
		return nil, err
	}
	e.prefixes, e.bits, err = loadPrefixes(raw, ipNames)
	if err != nil {
		return nil, err
	}
	return e, nil
}
