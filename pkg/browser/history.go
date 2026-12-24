package browser

import (
	"spiderbrowser/pkg/settings"
	"time"
)

type Entry struct {
	URL   string    `json:"url"`
	Title string    `json:"title"`
	Date  time.Time `json:"date"`
}

// Keep the newest visit first and coalesce consecutive refreshes.
func (a *app) visit(t *tab) {
	if t.URL == "" || t.URL == settings.Start {
		return
	}
	e := Entry{t.URL, t.Title, time.Now()}
	previous := a.history
	if len(previous) > 0 && previous[0].URL == t.URL {
		previous = previous[1:]
	}
	a.history = append([]Entry{e}, previous[:min(len(previous), 4999)]...)
	a.historyDirty = true
}

// Batch history writes on the UI timer and flush again on shutdown.
func (a *app) flush() {
	if !a.historyDirty {
		return
	}
	if err := settings.Write(a.dir, "history.json", a.history); err != nil {
		a.report(err)
	}
	a.historyDirty = false
}
