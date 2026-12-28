// Package plugin discovers operator-configured services. No plugin code is
// linked into the host. A seat keeps its immutable endpoint across reloads.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/model"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

type Service struct {
	ID       string `json:"id"`
	Endpoint string `json:"endpoint"`
	TokenEnv string `json:"token_env,omitempty"`
	Version  string `json:"version,omitempty"`
	token    string
}
type Config struct {
	Plugins []Service `json:"plugins"`
}
type Capability struct {
	Type     string
	Version  int
	Balances []string `json:"balance_versions"`
}
type Manifest struct {
	ID, Version  string
	Protocol     int
	Capabilities []Capability
}
type Listing struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Hero         string `json:"heroNumber"`
	Description  string `json:"description"`
	Enhancement  string `json:"enhancement,omitempty"`
	Recipe       string `json:"recipe,omitempty"`
	Title        string `json:"title,omitempty"`
	SupportsBase bool   `json:"supportsBase"`
}
type Profile struct {
	Listing
	DeckCode, DeckRevision string
	service                Service
	localID                string
}

func (p Profile) Plugin() (string, string) { return p.service.ID, p.service.Version }

var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)
var release = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var current atomic.Pointer[[]Profile]

func Profiles() []Listing {
	out := []Listing{}
	if ps := current.Load(); ps != nil {
		for _, p := range *ps {
			out = append(out, p.Listing)
		}
	}
	return out
}
func Lookup(id string) (Profile, error) {
	if ps := current.Load(); ps != nil {
		for _, p := range *ps {
			if id == "" || p.ID == id {
				return p, nil
			}
		}
	}
	return Profile{}, errors.New("AI 对手未启用或暂不可用")
}

var client = &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s Service) call(ctx context.Context, path string, in, out any) error {
	method := http.MethodGet
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		method = http.MethodPost
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.Endpoint+"/v1/"+path, body)
	if err != nil {
		return err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("plugin unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("plugin HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (512<<10)+1))
	if err != nil || len(raw) > 512<<10 || json.Unmarshal(raw, out) != nil {
		return errors.New("invalid plugin response")
	}
	return nil
}
func discover(ctx context.Context, s Service, balance string) ([]Profile, error) {
	s.Endpoint = strings.TrimRight(s.Endpoint, "/")
	u, err := url.Parse(s.Endpoint)
	if !slug.MatchString(s.ID) || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("invalid plugin configuration")
	}
	if s.TokenEnv != "" {
		s.token = os.Getenv(s.TokenEnv)
		if s.token == "" {
			return nil, errors.New("missing token")
		}
	}
	var health struct{ OK bool }
	if err = s.call(ctx, "health", nil, &health); err != nil || !health.OK {
		return nil, errors.New("health check failed")
	}
	var m Manifest
	if err = s.call(ctx, "manifest", nil, &m); err != nil {
		return nil, err
	}
	if m.ID != s.ID || m.Protocol != 1 || !release.MatchString(m.Version) || s.Version != "" && m.Version != s.Version {
		return nil, errors.New("incompatible identity or version")
	}
	s.Version = m.Version
	if !slices.ContainsFunc(m.Capabilities, func(c Capability) bool {
		return c.Type == "ai-opponent" && c.Version == 1 && slices.Contains(c.Balances, balance)
	}) {
		return nil, errors.New("no compatible capability")
	}
	var rows []struct {
		Listing
		Code     string `json:"deck_code"`
		Revision string `json:"deck_revision"`
	}
	if err = s.call(ctx, "ai/opponents", nil, &rows); err != nil {
		return nil, err
	}
	if len(rows) > 128 {
		return nil, errors.New("too many opponents")
	}
	var out []Profile
	seen := map[string]bool{}
	for _, o := range rows {
		if !slug.MatchString(o.ID) || seen[o.ID] || strings.TrimSpace(o.Name) == "" || len(o.Name) > 120 || len(o.Description)+len(o.Enhancement) > 2048 || len(o.Code) > 4096 || len(o.Revision) > 128 || len(o.Recipe) > 256 || len(o.Title) > 192 {
			continue
		}
		d, e := model.ParseDeckCode(o.Code)
		if e != nil || d.Validate(cards.PlayableCardDB) != nil || d.HeroID != o.Hero {
			continue
		}
		seen[o.ID] = true
		// The host checks every zone, including extra cards. Plugins cannot
		// declare a Royal Conflict deck eligible for base-only rooms.
		o.SupportsBase = d.Validate(cards.BaseCardDB) == nil
		p := Profile{o.Listing, o.Code, o.Revision, s, o.ID}
		if s.ID != "official-ai" {
			p.ID = s.ID + "/" + o.ID
		}
		out = append(out, p)
	}
	return out, nil
}

// Reload atomically replaces the active catalog. A malformed file preserves
// the last good snapshot. Unreachable services stop taking new seats.
func Reload(ctx context.Context, c Config, balance string) error {
	seen := map[string]bool{}
	for _, s := range c.Plugins {
		if seen[s.ID] {
			return fmt.Errorf("duplicate plugin id %q", s.ID)
		}
		seen[s.ID] = true
	}
	var next []Profile
	for _, s := range c.Plugins {
		profiles, err := discover(ctx, s, balance)
		if err != nil {
			log.Printf("plugin %q: %v", s.ID, err)
			continue
		}
		next = append(next, profiles...)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	current.Store(&next)
	return nil
}
func Watch(ctx context.Context, path string) {
	if path == "" {
		return
	}
	balance := os.Getenv("ARCANE_BALANCE_VERSION")
	if balance == "" {
		balance = "1.0"
	}
	refresh := func() {
		raw, err := os.ReadFile(path)
		var cfg Config
		if err != nil || json.Unmarshal(raw, &cfg) != nil || cfg.Plugins == nil {
			log.Print("cannot read plugins configuration")
			return
		}
		if err = Reload(ctx, cfg, balance); err != nil {
			log.Print(err)
		}
	}
	// A slow provider must never delay the game listener or human matches.
	go func() {
		refresh()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				refresh()
			}
		}
	}()
}

func ValidID(id string) bool {
	provider, local, ok := strings.Cut(id, "/")
	if ok {
		return slug.MatchString(provider) && slug.MatchString(local)
	}
	return slug.MatchString(id)
}
