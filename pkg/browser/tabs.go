package browser

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unsafe"

	"spiderbrowser/pkg/settings"
)

type tab struct {
	started time.Time
	LoadMS  int64 `json:"loadMS"`
	Pinned  bool  `json:"pinned"`
	AI      bool  `json:"-"`

	view
	ID               int    `json:"id"`
	URL              string `json:"url"`
	Title            string `json:"title"`
	Loading          bool   `json:"loading"`
	Back             bool   `json:"back"`
	Forward          bool   `json:"forward"`
	creating, closed bool
}

func (a *app) current() *tab {
	for _, t := range a.tabs {
		if t.ID == a.active {
			return t
		}
	}
	return nil
}

// Blank tabs use only the embedded start page until their first web navigation.
func (a *app) newTab(raw string) {
	a.split = [2]int{}
	a.next++
	t := &tab{ID: a.next, URL: settings.Start, Title: "New tab"}
	a.tabs = append(a.tabs, t)
	a.active = t.ID
	a.open(t, raw)
}

func (a *app) open(t *tab, raw string) {
	raw = a.upgrade(raw)
	if raw == settings.Start {
		a.split = [2]int{}
	}
	a.panel = ""
	a.dirty = true
	t.URL = raw
	if raw == settings.Start {
		t.Title = "New tab"
	} else {
		t.Title = raw
	}
	if t.web != nil {
		if raw == settings.Start {
			raw = "about:blank"
		}
		a.report(t.web.text(navigate, raw))
	} else if raw != settings.Start && !t.creating {
		t.creating = true
		t.Loading = true
		a.createView(a.host, func(v view, err error) {
			t.creating = false
			if t.closed {
				v.close()
				return
			}
			t.view = v
			if err == nil {
				err = a.bindTab(t)
			}
			if err != nil {
				t.close()
				t.Loading = false
				t.URL = settings.Start
				t.Title = "New tab"
				a.report(err)
			} else if t.URL != settings.Start {
				a.report(t.web.text(navigate, t.URL))
			} else {
				t.Loading = false
			}
			a.layout()
			a.dirty = true
		})
	}
	a.layout()
}

func (a *app) closeTab(id int) {
	i := slices.IndexFunc(a.tabs, func(t *tab) bool { return t.ID == id })
	if i < 0 {
		return
	}
	t := a.tabs[i]
	if a.paired(t.ID) {
		a.split = [2]int{}
	}
	t.closed = true
	a.tabs = slices.Delete(a.tabs, i, i+1)
	t.close()
	if t.Pinned {
		a.savePins()
	}
	if len(a.tabs) == 0 {
		a.newTab(settings.Start)
		return
	}
	if a.active == id {
		a.activate(a.tabs[min(i, len(a.tabs)-1)])
	}
	a.layout()
	a.dirty = true
}

func (a *app) syncTab(t *tab) {
	if t.closed || t.web == nil {
		return
	}
	w := t.web
	raw := readString(w, source)
	if raw == "about:blank" {
		raw = settings.Start
	}
	if raw != "" {
		t.URL = raw
	}
	t.Title = readString(w, documentTitle)
	if t.Title == "" {
		t.Title = t.URL
	}
	if t.URL == settings.Start {
		t.Title = "New tab"
	}
	t.Back = w.number(canBack) != 0
	t.Forward = w.number(canForward) != 0
	a.dirty = true
}

// Network events arrive before the request leaves the browser, so even URL
// paths on TLS sites can be filtered without intercepting certificates.
func (a *app) intercept(t *tab, arg unsafe.Pointer) {
	if !a.filter.Enabled.Load() && !a.config.HTTPSOnly && !a.config.Lite {
		return
	}
	e := (*object)(arg)
	req, err := e.child(getRequest)
	if err != nil {
		return
	}
	defer release(req)
	raw := readString(req, getURI)
	reason := a.classify(t, raw, e)
	if reason == "" {
		return
	}
	var response *object
	err = a.env.call(createResponse, 0, 403, uintptr(unsafe.Pointer(wide(reason))), uintptr(unsafe.Pointer(wide("Cache-Control: no-store\r\nContent-Length: 0"))), uintptr(unsafe.Pointer(&response)))
	if err != nil {
		a.report(err)
		return
	}
	defer release(response)
	a.report(e.call(setResponse, uintptr(unsafe.Pointer(response))))
}

func (a *app) bindTab(t *tab) error {
	w := t.web
	s, err := w.child(getSettings)
	if err != nil {
		return err
	}
	put(s, setMessages, 0)
	put(s, setHostObjects, 0)
	release(s)
	if err = a.watchWallet(t); err != nil {
		return err
	}
	advanced := w.query("{20d02d59-6df2-42dc-bd06-f98a694b1302}")
	if advanced == nil {
		return errors.New("update the Microsoft WebView2 runtime to enable downloads")
	}
	defer release(advanced)
	// DOMContentLoaded is inherited from ICoreWebView2_2. Install CSS before
	// slow images and video resources finish. It also matches future SPA nodes.
	if err = on(advanced, 64, func(_ unsafe.Pointer) { a.applyCosmetics(t) }); err != nil {
		return err
	}
	if err = on(advanced, downloadStarting, func(p unsafe.Pointer) { a.startDownload((*object)(p)) }); err != nil {
		return err
	}
	if err = w.text(addFilter, "*", 0); err != nil {
		return err
	}
	events := []struct {
		method slot
		fn     func(unsafe.Pointer)
	}{
		{resourceRequested, func(p unsafe.Pointer) { a.intercept(t, p) }},
		{52, func(_ unsafe.Pointer) { // ContainsFullScreenElementChanged
			if t.closed || t != a.current() {
				return
			}
			a.videoFull = t.web.number(54) != 0
			if a.videoFull {
				a.panel = ""
				a.popup = rectBounds{}
			}
			a.fullscreen(a.videoFull || a.manualFull)
		}},
		{navigationStarting, func(p unsafe.Pointer) {
			e := (*object)(p)
			uri := readString(e, getURI)
			if strings.HasPrefix(uri, "wc:") {
				put(e, cancelNavigation, 1)
				if e.number(4) != 0 {
					a.walletPrompt(t, readString(w, source), uri)
				}
				return
			}
			if a.guardNavigation(t, e, uri) {
				return
			}
			if !strings.HasPrefix(uri, "https://") && !strings.HasPrefix(uri, "http://") && uri != "about:blank" && !strings.HasPrefix(uri, "blob:") {
				put(e, cancelNavigation, 1)
				a.report(errors.New("unsupported navigation scheme"))
				return
			}
			t.started = time.Now()
			t.Loading = true
			a.dirty = true
		}},
		{sourceChanged, func(p unsafe.Pointer) { a.syncTab(t); a.layout() }},
		{historyChanged, func(p unsafe.Pointer) { a.syncTab(t) }},
		{titleChanged, func(p unsafe.Pointer) { a.syncTab(t) }},
		{navigationCompleted, func(p unsafe.Pointer) {
			if t.closed {
				return
			}
			e := (*object)(p)
			t.Loading = false
			a.syncTab(t)
			a.layout()
			ok := e.number(success) != 0
			if ok && !t.started.IsZero() {
				t.LoadMS = time.Since(t.started).Milliseconds()
			}
			if !ok || t.URL == settings.Start {
				return
			}
			if t.AI {
				return
			}
			a.visit(t)
			if t.Pinned {
				a.savePins()
			}
			for _, ext := range a.extensions {
				if ext.Disabled {
					continue
				}
				code, err := ext.Scripts(t.URL, t.Title)
				if err != nil {
					a.report(err)
				} else if code != "" {
					a.report(w.ExecuteScript(code))
				}
			}
		}},
		{newWindow, func(p unsafe.Pointer) {
			e := (*object)(p)
			put(e, popupHandled, 1)
			if e.number(userInitiated) != 0 {
				if raw, valid := settings.Address(readString(e, getURI)); valid {
					a.queue = append(a.queue, func() { a.newTab(raw) })
				}
			}
		}},
		{windowClose, func(_ unsafe.Pointer) {
			a.queue = append(a.queue, func() {
				if t.AI {
					a.shutdownAI()
					a.layout()
				} else {
					a.closeTab(t.ID)
				}
			})
		}},
	}
	if err := on(t.controller, 15, func(_ unsafe.Pointer) {
		if a.paired(t.ID) && a.active != t.ID {
			a.active = t.ID
			a.dirty = true
			win("PostMessageW", a.hwnd, 0x8001, 0, 0)
		}
		if a.popup.Right > 0 {
			a.shell.web.ExecuteScript("dismiss()")
		}
	}); err != nil {
		return err
	}
	for _, e := range events {
		if err := on(w, e.method, e.fn); err != nil {
			return err
		}
	}
	return nil
}

type command struct {
	Rect   rectBounds      `json:"rect"`
	Action string          `json:"action"`
	Value  string          `json:"value"`
	ID     int             `json:"id"`
	Config settings.Config `json:"config"`
}

func (a *app) save(c settings.Config) error {
	c.Version = 3
	if err := c.Validate(); err != nil {
		return err
	}
	if err := settings.Write(a.dir, "settings.json", c); err != nil {
		return err
	}
	changed := a.config.Block != c.Block || a.config.YouTubeCompat != c.YouTubeCompat
	a.config = c
	a.configureProfile()
	a.titleTheme()
	a.filter.Enabled.Store(c.Block)
	if changed {
		for _, tab := range a.tabs {
			a.applyCosmetics(tab)
		}
	}
	return nil
}

func (a *app) command(m command) {
	if a.closing {
		return
	}
	if m.Action == "toolAsset" {
		a.localTool(m)
		return
	}
	if m.Action == "scale" {
		if m.ID >= 480 && m.ID <= 7680 {
			a.uiScale = int32(m.ID)
			a.layout()
		}
		return
	}
	if m.Action == "popup" {
		a.popup = m.Rect
		a.layout()
		a.applyRegion()
		return
	}
	if m.Action == "ready" {
		if !a.ready {
			a.ready = true
			a.newTab(a.config.Home)
		}
		return
	}
	t := a.current()
	if t == nil {
		return
	}
	a.dirty = true
	if a.full && m.Action != "fullscreen" && m.Action != "escape" && m.Action != "reload" {
		a.leaveFullscreen()
	}
	if a.handleFeature(t, m) {
		a.layout()
		return
	}
	switch m.Action {
	case "fullscreen":
		if a.full {
			a.leaveFullscreen()
		} else if t.web != nil && t.URL != settings.Start {
			a.panel = ""
			a.manualFull = true
			a.fullscreen(true)
		} else {
			a.notice = "Open a webpage to enter fullscreen."
		}
	case "escape":
		a.leaveFullscreen()
	case "sidebar", "bar", "youtube":
		c := a.config
		switch m.Action {
		case "sidebar":
			a.shutdownAI()
			c.Sidebar = !c.Sidebar
		case "bar":
			c.BookmarksBar = !c.BookmarksBar
		case "youtube":
			c.YouTubeCompat = !c.YouTubeCompat
		}
		if err := a.save(c); err != nil {
			a.report(err)
		} else if m.Action == "youtube" && isYouTube(t.URL) && t.web != nil {
			a.report(t.web.call(reload))
		}
	case "manager":
		a.panel = "manager"
	case "fetch", "upload", "install", "reject", "toggleExtension", "removeExtension":
		a.manageExtension(m)
	case "exit":
		win("PostMessageW", a.hwnd, 0x10, 0, 0)
	case "zoomIn", "zoomOut", "zoomReset":
		if t.web != nil {
			a.zoom(t, m.Action)
		}

	case "new":
		a.newTab(settings.Start)
		put(a.shell.controller, moveFocus, 0)
	case "close":
		if m.ID == 0 {
			m.ID = t.ID
		}
		a.closeTab(m.ID)
	case "switch":
		for _, item := range a.tabs {
			if item.ID == m.ID {
				a.activate(item)
			}
		}
	case "next":
		i := slices.Index(a.tabs, t)
		a.activate(a.tabs[(i+1)%len(a.tabs)])
	case "navigate":
		a.open(t, a.config.Resolve(m.Value))
	case "home":
		a.open(t, a.config.Home)
	case "back", "forward", "reload", "stop":
		a.panel = ""
		if t.web != nil {
			switch m.Action {
			case "back":
				if t.Back {
					a.report(t.web.call(goBack))
				}
			case "forward":
				if t.Forward {
					a.report(t.web.call(goForward))
				}
			case "reload":
				a.report(t.web.call(reload))
			case "stop":
				a.report(t.web.call(stopNavigation))
			}
		}
	case "focus":
		put(a.shell.controller, moveFocus, 0)
		a.report(a.shell.web.ExecuteScript("focusAddress()"))
	case "bookmark":
		a.bookmark(m.Value)
	case "shield":
		c := a.config
		c.Block = !c.Block
		a.report(a.save(c))
	case "panel":
		a.panel = ""
	case "settings", "bookmarks", "history", "downloads":
		a.panel = m.Action
	case "save":
		if err := a.save(m.Config); err != nil {
			a.report(err)
		} else {
			a.notice = "Settings saved"
		}
	case "clearHistory", "clearCache":
		a.report(a.clear(m.Action))
	case "extensions":
		if err := a.reloadExtensions(); err != nil {
			a.report(err)
		} else {
			a.notice = fmt.Sprintf("Loaded %d extensions. Refresh pages to apply.", len(a.extensions))
		}
	case "cancel":
		for _, d := range a.downloads {
			if d.ID == m.ID && d.op != nil {
				a.report(d.op.call(cancelDownload))
			}
		}
	}
	a.layout()
}

// Defer accelerators until the synchronous WebView2 event returns.
func (a *app) shortcut(p unsafe.Pointer) {
	e := (*object)(p)
	kind := e.number(keyKind)
	if kind != 0 && kind != 2 {
		return
	}
	key := uint(e.number(keyCode))
	var action string
	if win("GetKeyState", 17)&0x8000 != 0 {
		action = map[uint]string{'L': "focus", 'T': "new", 'W': "close", 'R': "reload", 'D': "bookmark", 'H': "history", 'J': "downloads", 9: "next"}[key]
	} else if win("GetKeyState", 18)&0x8000 != 0 {
		action = map[uint]string{37: "back", 39: "forward", 36: "home"}[key]
	} else if key == 122 {
		action = "fullscreen"
	} else if key == 27 && a.full {
		action = "escape"
	} else if key == 116 {
		action = "reload"
	}
	if action != "" {
		put(e, keyHandled, 1)
		a.queue = append(a.queue, func() { a.command(command{Action: action}) })
		win("PostMessageW", a.hwnd, 0x8001, 0, 0)
	}
}

// The profile is shared, so clearing it from the shell also clears tab caches.
// Keep cookies, saved logins, preferences and bookmarks intact.
func (a *app) clear(action string) error {
	history := action == "clearHistory"
	web := a.shell.web.query("{f75f09a8-667e-4983-88d6-c8773f315e84}")
	if web == nil {
		return errors.New("WebView2 profile API unavailable")
	}
	defer release(web)
	profile, err := web.child(getProfile)
	if err != nil {
		return err
	}
	defer release(profile)
	advanced := profile.query("{fa740d4b-5eae-4344-a8ad-74be31925397}")
	if advanced == nil {
		return errors.New("WebView2 profile cleanup unavailable")
	}
	defer release(advanced)
	flags := uintptr(0x100 | 0x10) // Disk cache and Cache Storage.
	if action == "clearLogins" {
		flags = 0x800
	}
	if action == "clearForms" {
		flags = 0x400
	}
	if history {
		flags = 0x1000
		if err := settings.Write(a.dir, "history.json", []Entry{}); err != nil {
			return err
		}
		a.history = nil
		a.historyDirty = false
	}
	h := callback(func(result uintptr, _ unsafe.Pointer) {
		if err := check(result); err != nil {
			a.report(err)
			return
		}
		a.notice = "Cache cleared"
		if action == "clearLogins" {
			a.notice = "Saved passwords cleared"
		}
		if action == "clearForms" {
			a.notice = "Saved forms cleared"
		}
		if history {
			a.notice = "History cleared"
		}
		a.dirty = true
	})
	h.table = &completionTable
	defer drop(h)
	return advanced.call(clearBrowsingData, flags, uintptr(unsafe.Pointer(h)))
}
