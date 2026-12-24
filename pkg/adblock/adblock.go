// Package adblock implements a deliberately small network-rule subset of EasyList.
package adblock

import (
	"archive/zip"
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
)

//go:embed rules.txt
var defaults string

// HaGeZi Multi LIGHT is distributed as a separate data archive containing
// the unmodified list, attribution and GPL-3.0 license. Read it once.
// Source: https://github.com/hagezi/dns-blocklists
//
//go:embed hagezi-light.zip
var archive []byte

func loadDomains(f *Filter) error {
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	stream, err := z.Open("light.txt")
	if err != nil {
		return err
	}
	defer stream.Close()
	data, err := io.ReadAll(stream)
	if err != nil {
		return err
	}
	// One compact sorted backing buffer avoids a separate heap object per domain.
	list := strings.Split(string(data), "\n")
	f.bundled = list[:0]
	for _, s := range list {
		h := strings.TrimSpace(s)
		if h != "" && h[0] != '#' {
			f.bundled = append(f.bundled, h)
		}
	}
	sort.Strings(f.bundled)
	return nil
}

func (f *Filter) Size() int { return len(f.bundled) + len(f.domains) + len(f.patterns) }

type rule struct {
	allow bool
	re    *regexp.Regexp
}
type Filter struct {
	bundled  []string
	Enabled  atomic.Bool
	Count    atomic.Uint64
	domains  map[string]bool
	patterns []rule
}

// Load reads a user-editable copy on subsequent runs.
func Load(path string, enabled bool) (*Filter, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		data = []byte(defaults)
		err = os.WriteFile(path, data, 0600)
	}
	if err != nil {
		return nil, err
	}
	f := &Filter{domains: make(map[string]bool)}
	if err := loadDomains(f); err != nil {
		return nil, err
	}
	f.Enabled.Store(enabled)
	scan := bufio.NewScanner(strings.NewReader(string(data)))
	for scan.Scan() {
		s := strings.TrimSpace(scan.Text())
		if s == "" || strings.HasPrefix(s, "!") || strings.HasPrefix(s, "[") || strings.ContainsAny(s, "#$") {
			continue
		}
		allow := strings.HasPrefix(s, "@@")
		s = strings.TrimPrefix(s, "@@")
		left, right := "", ""
		if strings.HasPrefix(s, "||") {
			s = s[2:]
			host := strings.ToLower(strings.TrimSuffix(s, "^"))
			if host != "" && !strings.ContainsAny(host, "/*^:|?") {
				f.domains[host] = allow || f.domains[host]
				continue
			}
			left = `^https?://(?:[^/?#:.]+\.)*`
		} else if strings.HasPrefix(s, "|") {
			left = "^"
			s = s[1:]
		}
		if strings.HasSuffix(s, "|") {
			right = "$"
			s = strings.TrimSuffix(s, "|")
		}
		if s == "" {
			continue
		}
		pattern := strings.NewReplacer(`\*`, ".*", `\^`, `(?:[^a-zA-Z0-9_.%-]|$)`).Replace(regexp.QuoteMeta(s))
		re, err := regexp.Compile("(?i)" + left + pattern + right)
		if err != nil {
			return nil, fmt.Errorf("rule %q: %w", s, err)
		}
		f.patterns = append(f.patterns, rule{allow, re})
	}
	return f, scan.Err()
}

// Block checks a full URL, or just an authority at HTTPS CONNECT time.
// A path exception can only be evaluated once the webview sees the full URL.
func (f *Filter) Block(raw string, tunnel bool) bool {
	if !f.Enabled.Load() {
		return false
	}
	var host string
	if tunnel {
		host, _, _ = net.SplitHostPort(raw)
	} else {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return false
		}
		host = u.Hostname()
	}
	blocked := false
	// These first-party advertising endpoints share the site's main hostname.
	// Keep streaming, player configuration and signed media URLs untouched.
	if !tunnel && (host == "youtube.com" || strings.HasSuffix(host, ".youtube.com")) {
		u, _ := url.Parse(raw)
		blocked = strings.HasPrefix(u.Path, "/pagead/") || strings.HasPrefix(u.Path, "/api/stats/ads") || strings.HasPrefix(u.Path, "/get_midroll_info")
	}
	for h := strings.TrimSuffix(strings.ToLower(host), "."); h != ""; {
		if allow, ok := f.domains[h]; ok {
			if allow {
				return false
			}
			blocked = true
		}
		if !blocked {
			i := sort.SearchStrings(f.bundled, h)
			blocked = i < len(f.bundled) && f.bundled[i] == h
		}
		_, h, _ = strings.Cut(h, ".")
	}
	if !tunnel {
		for _, r := range f.patterns {
			if r.re.MatchString(raw) {
				if r.allow {
					return false
				}
				blocked = true
			}
		}
	}
	if blocked {
		f.Count.Add(1)
	}
	return blocked
}
