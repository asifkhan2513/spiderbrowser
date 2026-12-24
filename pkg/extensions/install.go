// Installation is a two-step operation. Parse in memory first and never
// extract arbitrary paths or execute unconfirmed downloads.
package extensions

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxPackage = 4 << 20

type Package struct {
	Name   string   `json:"name"`
	Scope  []string `json:"scope"`
	Source string   `json:"source"`
	files  map[string][]byte
}

func readBounded(r io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if len(data) > limit {
		return nil, errors.New("extension exceeds the 4 MB limit")
	}
	return data, err
}

func Fetch(link string) (*Package, error) {
	valid := func(u *url.URL) bool { return u.Scheme == "https" && u.Hostname() != "" && u.User == nil }
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !valid(u) {
		return nil, errors.New("enter a direct HTTPS package URL")
	}
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, previous []*http.Request) error {
		if len(previous) > 5 || !valid(req.URL) {
			return errors.New("invalid download redirect")
		}
		return nil
	}}
	resp, err := client.Get(u.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("extension download returned HTTP %d", resp.StatusCode)
	}
	data, err := readBounded(resp.Body, MaxPackage)
	if err != nil {
		return nil, err
	}
	return Inspect(data, resp.Request.URL.Redacted())
}

// A user script must explicitly declare domains. Unsupported privileges
// and exclusion syntax are rejected instead of silently widening access.
func userScript(data []byte) (manifest, error) {
	m := manifest{JS: []string{"page.js"}}
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if !strings.HasPrefix(text, "// ==UserScript==") {
		return m, errors.New("expected a SpiderBrowser ZIP or a .user.js file with metadata")
	}
	header, _, ok := strings.Cut(text, "// ==/UserScript==")
	if !ok {
		return m, errors.New("missing end of user script metadata")
	}
	for _, line := range strings.Split(header, "\n") {
		parts := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "//"))
		if len(parts) < 2 {
			continue
		}
		switch parts[0] {
		case "@name":
			m.Name = strings.Join(parts[1:], " ")
		case "@match":
			m.Matches = append(m.Matches, parts[1])
		case "@grant":
			if parts[1] != "none" {
				return m, errors.New("privileged userscript APIs are unsupported")
			}
		case "@run-at":
			if parts[1] != "document-end" && parts[1] != "document-idle" {
				return m, errors.New("only document-end and document-idle are supported")
			}
		case "@require", "@exclude", "@include", "@exclude-match", "@resource", "@connect":
			return m, fmt.Errorf("unsupported directive %s", parts[0])
		}
	}
	return m, nil
}

func Inspect(data []byte, source string) (*Package, error) {
	if len(data) > MaxPackage {
		return nil, errors.New("package exceeds 4 MB")
	}
	files := map[string][]byte{}
	var m manifest
	if bytes.HasPrefix(data, []byte("PK")) {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		if len(z.File) > 100 {
			return nil, errors.New("too many archive entries")
		}
		budget := MaxPackage
		for _, file := range z.File {
			if file.FileInfo().IsDir() {
				continue
			}
			name := file.Name
			if !file.Mode().IsRegular() || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") || path.Clean(name) != name || files[name] != nil {
				return nil, errors.New("invalid ZIP entry")
			}
			if !strings.HasSuffix(name, ".js") && name != "manifest.json" {
				continue
			}
			r, err := file.Open()
			if err != nil {
				return nil, err
			}
			content, err := readBounded(r, budget)
			r.Close()
			if err != nil {
				return nil, err
			}
			budget -= len(content)
			files[name] = content
		}
		if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
			return nil, errors.New("a SpiderBrowser manifest.json is required at the ZIP root")
		}
	} else {
		var err error
		m, err = userScript(data)
		if err != nil {
			return nil, err
		}
		files["page.js"] = data
	}
	if strings.TrimSpace(m.Name) == "" || len(m.Name) > 160 || len(m.Matches) == 0 || len(m.Matches) > 100 || len(m.JS) > 50 || (m.Background == "" && len(m.JS) == 0) {
		return nil, errors.New("expected a name, URL matches and background or js scripts")
	}
	// Flatten only referenced JavaScript files under generated names. ZIP names
	// never become filesystem paths. Preserve the original injection order.
	result := &Package{Name: m.Name, Scope: m.Matches, Source: source, files: map[string][]byte{}}
	add := func(name, target string) error {
		code := files[name]
		if !strings.HasSuffix(name, ".js") || len(code) == 0 || !utf8.Valid(code) || bytes.IndexByte(code, 0) >= 0 {
			return fmt.Errorf("invalid or missing script %q", name)
		}
		if len(code) > MaxPackage {
			return errors.New("script too large")
		}
		result.files[target] = code
		return nil
	}
	total := 0
	for i, file := range m.JS {
		target := fmt.Sprintf("script-%d.js", i)
		if err := add(file, target); err != nil {
			return nil, err
		}
		total += len(files[file])
		m.JS[i] = target
	}
	if m.Background != "" {
		if err := add(m.Background, "background.js"); err != nil {
			return nil, err
		}
		total += len(files[m.Background])
		m.Background = "background.js"
	}
	if total > MaxPackage {
		return nil, errors.New("expanded scripts exceed 4 MB")
	}
	result.files["manifest.json"], _ = json.Marshal(m)
	return result, nil
}

// Install commits a validated directory atomically on the same filesystem.
func (p *Package) Install(root string) error {
	tmp, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for name, b := range p.files {
		if err := os.WriteFile(filepath.Join(tmp, name), b, 0600); err != nil {
			return err
		}
	}
	if _, err = loadOne(tmp); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(root, "addon-"+rand.Text()))
}

func (e Extension) Change(root string, remove bool) error {
	dir := filepath.Join(root, e.ID)
	if remove {
		// Keep an inactive copy so removing a manually installed folder is reversible.
		return os.Rename(dir, filepath.Join(root, ".removed-"+rand.Text()))
	}
	flag := filepath.Join(dir, ".disabled")
	if e.Disabled {
		return os.Remove(flag)
	}
	f, err := os.OpenFile(flag, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}
