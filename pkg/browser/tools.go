package browser

import (
	"embed"
	"encoding/json"
	"errors"
	"unsafe"
)

// On-demand, version-pinned bundles. The browser never needs a CDN or
// a third-party upload to open, annotate or export local documents.
//
//go:embed assets/*.gz
var assets embed.FS

func (a *app) localTool(m command) {
	if m.Action != "toolAsset" {
		return
	}
	switch m.Value {
	case "qr", "render", "worker", "edit":
	default:
		return
	}
	data, err := assets.ReadFile("assets/" + m.Value + ".gz")
	if err != nil {
		a.report(err)
		return
	}
	b, err := json.Marshal(map[string]any{"asset": m.Value, "data": data})
	if err == nil {
		err = a.shell.web.text(postJSON, string(b))
	}
	a.report(err)
}

// Blob downloads from the trusted document use the same collision-safe
// destination picker as downloads in remote tabs.
func (a *app) enableExports() error {
	w := a.shell.web.query("{20d02d59-6df2-42dc-bd06-f98a694b1302}")
	if w == nil {
		return errors.New("WebView2 download support unavailable")
	}
	defer release(w)
	return on(w, downloadStarting, func(p unsafe.Pointer) { a.startDownload((*object)(p)) })
}
