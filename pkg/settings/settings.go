// Package settings keeps user data outside the executable directory.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

const Start = "spider:start"

type Config struct {
	Version       int    `json:"version"`
	HTTPSOnly     bool   `json:"httpsOnly"`
	Lite          bool   `json:"lite"`
	Passwords     bool   `json:"passwords"`
	Autofill      bool   `json:"autofill"`
	Engine        string `json:"engine"`
	Home          string `json:"home"`
	Theme         string `json:"theme"`
	Downloads     string `json:"downloads"`
	Sidebar       bool   `json:"sidebar"`
	BookmarksBar  bool   `json:"bookmarksBar"`
	YouTubeCompat bool   `json:"youtubeCompat"`
	Block         bool   `json:"block"`
}

var engines = map[string]string{
	"DuckDuckGo":   "https://duckduckgo.com/?q=",
	"Google":       "https://www.google.com/search?q=",
	"Brave Search": "https://search.brave.com/search?q=",
}

// Load also initializes a new profile. Corrupted files aren't silently replaced.
func Load(dir string) (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	c := Config{Engine: "Google", Passwords: true, Autofill: true, Home: Start, Theme: "dark", Downloads: filepath.Join(home, "Downloads"), Block: true}
	if err := Read(dir, "settings.json", &c); err != nil {
		return c, err
	}
	// Apply new defaults to older profiles once. Later user changes are retained.
	if c.Version < 3 {
		c.Engine = "Google"
		c.Block = true
		c.Version = 3
		if err := c.Validate(); err != nil {
			return c, err
		}
		return c, Write(dir, "settings.json", c)
	}
	return c, c.Validate()
}

func (c *Config) Validate() error {
	if engines[c.Engine] == "" || (c.Theme != "dark" && c.Theme != "light") {
		return errors.New("unknown search engine or theme")
	}
	if c.Home != Start {
		u, ok := Address(c.Home)
		if !ok {
			return errors.New("enter a web address or spider:start for Home")
		}
		c.Home = u
	}
	if !filepath.IsAbs(c.Downloads) || strings.HasPrefix(c.Downloads, `\\`) {
		return errors.New("choose an absolute local download directory")
	}
	c.Downloads = filepath.Clean(c.Downloads)
	return os.MkdirAll(c.Downloads, 0700)
}

// Address recognizes web URLs, including local development hosts and IPv6.
func Address(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if s == "" || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", false
	}
	explicit := strings.HasPrefix(strings.ToLower(s), "https://") || strings.HasPrefix(strings.ToLower(s), "http://")
	if !explicit {
		if strings.IndexFunc(s, unicode.IsSpace) >= 0 || strings.Contains(s, "://") {
			return "", false
		}
		if ip := net.ParseIP(s); ip != nil && strings.Contains(s, ":") {
			s = "[" + s + "]"
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return "", false
	}
	h := strings.ToLower(u.Hostname())
	local := h == "localhost" || strings.HasSuffix(h, ".localhost")
	ip := net.ParseIP(h)
	if ip == nil {
		if !explicit && !local && !strings.Contains(h, ".") && u.Port() == "" {
			return "", false
		}
		for _, label := range strings.Split(strings.TrimSuffix(h, "."), ".") {
			if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
				return "", false
			}
			for _, r := range label {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' {
					return "", false
				}
			}
		}
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 {
			return "", false
		}
	}
	if !explicit && (local || (ip != nil && (ip.IsLoopback() || ip.IsPrivate()))) {
		u.Scheme = "http"
	}
	return u.String(), true
}

func (c Config) Resolve(input string) string {
	s := strings.TrimSpace(input)
	if s == "" || s == Start {
		return Start
	}
	if u, ok := Address(s); ok {
		return u
	}
	return engines[c.Engine] + url.QueryEscape(s)
}

func Read(dir, name string, out any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Write replaces a complete JSON snapshot via a sibling temporary file.
func Write(dir, name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".spider-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
