package browser

import (
	"slices"
	"spiderbrowser/pkg/settings"
	"time"
)

// Toggle by canonical URL. The library can also remove a bookmark in another tab.
func (a *app) bookmark(raw string) {
	t := a.current()
	if t == nil {
		return
	}
	if raw == "" {
		raw = t.URL
	}
	if raw == settings.Start || raw == "" {
		return
	}
	list := slices.Clone(a.bookmarks)
	i := slices.IndexFunc(list, func(b Entry) bool { return b.URL == raw })
	if i >= 0 {
		list = slices.Delete(list, i, i+1)
	} else if raw == t.URL {
		list = append([]Entry{{raw, t.Title, time.Now()}}, list...)
	} else {
		return
	}
	if err := settings.Write(a.dir, "bookmarks.json", list); err != nil {
		a.report(err)
		return
	}
	a.bookmarks = list
	a.dirty = true
}
