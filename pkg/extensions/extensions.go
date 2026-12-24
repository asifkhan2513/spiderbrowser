// Package extensions loads trusted, local scripts from one subdirectory per extension.
package extensions

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dop251/goja"
)

type manifest struct {
	Name       string   `json:"name"`
	Matches    []string `json:"matches"`
	Background string   `json:"background"`
	JS         []string `json:"js"`
}
type Extension struct {
	Name       string   `json:"name"`
	ID         string   `json:"id"`
	Scope      []string `json:"scope"`
	Disabled   bool     `json:"disabled"`
	matches    []*regexp.Regexp
	background *goja.Program
	scripts    []string
}

// Load builds a new set first so a failed reload leaves the running set intact.
func Load(dir string) ([]Extension, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var all []Extension
	for _, d := range entries {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		e, err := loadOne(filepath.Join(dir, d.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d.Name(), err)
		}
		all = append(all, e)
	}
	return all, nil
}

func loadOne(dir string) (Extension, error) {
	var e Extension
	root, err := os.OpenRoot(dir)
	if err != nil {
		return e, err
	}
	defer root.Close()
	data, err := root.ReadFile("manifest.json")
	if err != nil {
		return e, err
	}
	var m manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return e, err
	}
	if m.Name == "" || len(m.Matches) == 0 || (m.Background == "" && len(m.JS) == 0) {
		return e, fmt.Errorf("manifest requires name, matches and background or js")
	}
	e.Name = m.Name
	e.Scope = m.Matches
	e.ID = filepath.Base(dir)
	_, err = root.Stat(".disabled")
	e.Disabled = err == nil
	if err != nil && !os.IsNotExist(err) {
		return e, err
	}
	for _, pattern := range m.Matches {
		if pattern == "<all_urls>" {
			pattern = "*://*/*"
		}
		if !strings.Contains(pattern, "://") || len(pattern) > 1024 {
			return e, fmt.Errorf("invalid match %q", pattern)
		}
		// Host wildcards stop at the path boundary. *.example.org includes the apex.
		scheme, rest, _ := strings.Cut(pattern, "://")
		host, path, _ := strings.Cut(rest, "/")
		if (scheme != "*" && scheme != "http" && scheme != "https") || host == "" {
			return e, fmt.Errorf("unsupported URL match %q", pattern)
		}
		proto := regexp.QuoteMeta(scheme)
		if scheme == "*" {
			proto = "https?"
		}
		h := regexp.QuoteMeta(host)
		if host == "*" {
			h = "[^/]+"
		} else if strings.HasPrefix(host, "*.") {
			h = `(?:[^/]+\.)?` + regexp.QuoteMeta(host[2:])
		}
		re, err := regexp.Compile("^(?i:" + proto + "://" + h + ")/" + strings.ReplaceAll(regexp.QuoteMeta(path), `\*`, ".*") + "$")
		if err != nil {
			return e, err
		}
		e.matches = append(e.matches, re)
	}
	if m.Background != "" {
		code, err := root.ReadFile(m.Background)
		if err != nil {
			return e, err
		}
		e.background, err = goja.Compile(m.Background, string(code), false)
		if err != nil {
			return e, err
		}
	}
	for _, file := range m.JS {
		code, err := root.ReadFile(file)
		if err != nil {
			return e, err
		}
		e.scripts = append(e.scripts, string(code))
	}
	return e, nil
}

func (e Extension) matchesURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	for _, re := range e.matches {
		if re.MatchString(raw) {
			return true
		}
	}
	return false
}
