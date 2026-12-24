package browser

import (
	"errors"
	"net/url"
	"slices"
	"spiderbrowser/pkg/settings"
	"strings"
)

// Only two page controllers are visible during Split View. A restored pin
// uses no WebView2 resources until the user selects it.
type features struct {
	ram          int
	split        [2]int
	ai           *tab
	aiOpen       bool
	profileReady bool
	privacy      struct {
		Upgrades int `json:"upgrades"`
		Insecure int `json:"insecure"`
		Skipped  int `json:"skipped"`
	}
}

func (a *app) addState(state map[string]any) {
	state["ram"] = a.ram
	state["split"] = a.split
	state["aiOpen"] = a.aiOpen
	state["aiLoaded"] = a.ai != nil
	state["profileReady"] = a.profileReady
	state["privacy"] = a.privacy
}
func (a *app) paired(id int) bool { return id > 0 && (a.split[0] == id || a.split[1] == id) }

func (a *app) restorePins() {
	var pins []Entry
	if err := settings.Read(a.dir, "pins.json", &pins); err != nil {
		a.report(err)
		return
	}
	for _, p := range pins {
		raw, ok := settings.Address(p.URL)
		if !ok {
			continue
		}
		a.next++
		a.tabs = append(a.tabs, &tab{ID: a.next, Pinned: true, URL: raw, Title: p.Title})
	}
}

func (a *app) savePins() {
	pins := []Entry{}
	for _, item := range a.tabs {
		if item.Pinned && item.URL != settings.Start {
			pins = append(pins, Entry{URL: item.URL, Title: item.Title})
		}
	}
	a.report(settings.Write(a.dir, "pins.json", pins))
}

func (a *app) activate(t *tab) {
	if !a.paired(t.ID) {
		a.split = [2]int{}
	}
	a.active = t.ID
	a.panel = ""
	if t.web == nil && t.URL != settings.Start && !t.creating {
		a.open(t, t.URL)
	}
}

func (a *app) pair(t *tab, id int) {
	if a.split[0] != 0 && id == 0 {
		a.split = [2]int{}
		return
	}
	if t.web == nil || t.URL == settings.Start {
		a.notice = "Open a webpage first."
		return
	}
	var target *tab
	for _, item := range a.tabs {
		if item != t && item.URL != settings.Start && (id == 0 || id == item.ID) {
			target = item
			break
		}
	}
	if target == nil {
		a.notice = "Open another webpage in a second tab."
		return
	}
	a.shutdownAI()
	a.panel = ""
	a.split = [2]int{t.ID, target.ID}
	if target.web == nil && !target.creating {
		a.open(target, target.URL)
	}
}

// ICoreWebView2_19 exposes a working-set target. A hidden tab remains live
// so playing audio, uploads and unsaved forms are not discarded.
func (v *view) memoryTarget(low bool) {
	if v.web == nil {
		return
	}
	ext := v.web.query("{6921f954-79b0-437f-a997-c85811897c68}")
	if ext == nil {
		return
	}
	defer release(ext)
	var level uintptr
	if low {
		level = 1
	}
	ext.call(120, level)
}

// Use the shared native password store. No login form data or saved passwords
// are copied into Go, posted to the shell, or persisted in settings.json.
func (a *app) configureProfile() {
	w := a.shell.web.query("{f75f09a8-667e-4983-88d6-c8773f315e84}")
	if w == nil {
		return
	}
	defer release(w)
	p, err := w.child(getProfile)
	if err != nil {
		a.report(err)
		return
	}
	defer release(p)
	profile := p.query("{BD82FA6A-1D65-4C33-B2B4-0393020CC61B}")
	if profile == nil {
		return
	}
	defer release(profile)
	a.profileReady = false
	for method, enabled := range map[slot]bool{19: a.config.Passwords, 21: a.config.Autofill} {
		var flag uintptr
		if enabled {
			flag = 1
		}
		if err = profile.call(method, flag); err != nil {
			a.report(err)
			return
		}
		if profile.number(method-1) != uint32(flag) {
			a.report(errors.New("native autofill setting unavailable"))
			return
		}
	}
	a.profileReady = true
}

func (a *app) upgrade(raw string) string {
	if a.config.HTTPSOnly && strings.HasPrefix(raw, "http://") {
		a.privacy.Upgrades++
		return "https://" + strings.TrimPrefix(raw, "http://")
	}
	return raw
}

// Never replay an HTTP form submission or redirect as a GET. Only explicit
// address-bar navigations are upgraded. Other insecure navigation is rejected.
func (a *app) guardNavigation(t *tab, e *object, raw string) bool {
	if a.config.HTTPSOnly && strings.HasPrefix(raw, "http://") {
		put(e, cancelNavigation, 1)
		a.privacy.Insecure++
		a.dirty = true
		a.notice = "HTTP blocked by HTTPS-only mode."
		return true
	}
	if t.AI {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || !within(strings.ToLower(u.Hostname()), "google.com") {
			put(e, cancelNavigation, 1)
			if err == nil && u.Scheme == "https" {
				a.queue = append(a.queue, func() { a.newTab(raw) })
			}
			return true
		}
	}
	return false
}

func (a *app) classify(t *tab, raw string, e *object) string {
	if a.config.HTTPSOnly && strings.HasPrefix(raw, "http://") {
		a.privacy.Insecure++
		a.dirty = true
		return "HTTPS required"
	}
	if !allowVideo(t.URL, raw, a.config.YouTubeCompat) && a.filter.Block(raw, false) {
		return "Blocked by shield"
	}
	if a.config.Lite && !t.AI && !isYouTube(t.URL) {
		switch e.number(7) { // ICoreWebView2WebResourceRequestedEventArgs.ResourceContext
		case 3, 4, 5, 14:
			a.privacy.Skipped++
			a.dirty = true
			return "Skipped by Lite mode"
		}
	}
	return ""
}

func (a *app) shutdownAI() {
	a.aiOpen = false
	if a.ai != nil {
		a.ai.closed = true
		a.ai.close()
		a.ai = nil
	}
	a.dirty = true
}

// AI Mode runs as an isolated Google page. No page contents, history or
// open-tab URLs are added to a search. Closing the panel releases its renderer.
func (a *app) aiSearch(query string, direct bool) {
	endpoint := "https://www.google.com/search?udm=50&q=" + url.QueryEscape(strings.TrimSpace(query))
	if direct {
		endpoint = "https://gemini.google.com/app"
	}
	if a.ai == nil {
		a.ai = &tab{AI: true, Title: "AI Search"}
	}
	a.aiOpen = true
	a.split = [2]int{}
	a.open(a.ai, endpoint)
}

func (a *app) handleFeature(t *tab, m command) bool {
	switch m.Action {
	case "memory":
		a.ram = memoryMiB()
	case "privacy", "passwords", "studio", "wallet":
		a.panel = m.Action
		if m.Action == "privacy" {
			a.ram = memoryMiB()
		}
	case "clearLogins", "clearForms":
		a.report(a.clear(m.Action))
	case "engine":
		c := a.config
		c.Engine = m.Value
		a.report(a.save(c))
	case "pin":
		if t.URL == settings.Start && !t.Pinned {
			a.notice = "Open a webpage to pin it."
			break
		}
		t.Pinned = !t.Pinned
		slices.SortStableFunc(a.tabs, func(x, y *tab) int {
			if x.Pinned == y.Pinned {
				return 0
			}
			if x.Pinned {
				return -1
			}
			return 1
		})
		a.savePins()
	case "split":
		a.pair(t, m.ID)
	case "lite", "https", "passwordsToggle", "autofillToggle":
		c := a.config
		switch m.Action {
		case "lite":
			c.Lite = !c.Lite
		case "https":
			c.HTTPSOnly = !c.HTTPSOnly
		case "passwordsToggle":
			c.Passwords = !c.Passwords
		case "autofillToggle":
			c.Autofill = !c.Autofill
		}
		if err := a.save(c); err != nil {
			a.report(err)
			break
		}
		if m.Action == "lite" && t.web != nil && t.URL != settings.Start {
			a.report(t.web.call(reload))
		}
	case "ai":
		if a.aiOpen {
			a.shutdownAI()
		} else {
			a.panel = ""
			a.split = [2]int{}
			a.aiOpen = true
		}
	case "aiSearch":
		if strings.TrimSpace(m.Value) != "" {
			a.aiSearch(m.Value, false)
		}
	case "gemini":
		a.aiSearch("", true)
	default:
		return false
	}
	return true
}
