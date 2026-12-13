// Package exitpolicy owns server-only exit selection. It never dials a
// destination, resolves client names, or changes the application split policy.
package exitpolicy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"

	"itom.local/core/routepolicy"
)

const (
	File      = "exit-routing.json"
	Selective = "selective"
	All       = "all"
	Direct    = "direct"
)

type Config struct {
	Mode     string   `json:"mode"`
	Rulesets []string `json:"rulesets"`
	Manual   []string `json:"manual"`
}

func Default() Config {
	return Config{Mode: Selective, Rulesets: []string{
		"geoip:telegram", "geoip:facebook", "geoip:ru-blocked", "geoip:ru-blocked-community",
		"geosite:telegram", "geosite:meta", "geosite:facebook", "geosite:instagram", "geosite:whatsapp",
		"geosite:category-ai-!cn", "geosite:category-ai-chat-!cn", "geosite:category-ai-cn", "geosite:category-ai-ru",
		"geosite:openai", "geosite:anthropic", "geosite:google-gemini", "geosite:ru-blocked",
	}, Manual: []string{}}
}

func Parse(raw []byte) (Config, error) {
	var cfg Config
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > 128<<10 || d.Decode(&cfg) != nil || d.Decode(new(any)) != io.EOF {
		return cfg, errors.New("invalid exit-routing.json")
	}
	switch cfg.Mode {
	case Selective, All, Direct:
	default:
		return cfg, errors.New("invalid exit routing mode")
	}
	return cfg, nil
}

func Read(root string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(root, File))
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	return Parse(b)
}

type Policy struct {
	Mode  string
	rules *routepolicy.Exit
}

func (cfg Config) compile(dir string) (*Policy, error) {
	switch cfg.Mode {
	case Direct, All:
		return &Policy{Mode: cfg.Mode}, nil
	case Selective:
		if len(cfg.Rulesets) == 0 && len(cfg.Manual) == 0 {
			return nil, errors.New("empty selection, use direct to disable forwarding")
		}
		rules, err := routepolicy.LoadExit(dir, cfg.Rulesets, cfg.Manual)
		if err != nil {
			return nil, err
		}
		return &Policy{Mode: Selective, rules: rules}, nil
	default:
		return nil, errors.New("invalid exit routing mode")
	}
}

func (p *Policy) Forward(host string, ip netip.Addr) bool {
	return p.Mode == All || p.Mode == Selective && p.rules.Match(host, ip)
}
