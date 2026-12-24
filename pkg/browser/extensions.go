package browser

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"spiderbrowser/pkg/extensions"
)

type result struct {
	pkg *extensions.Package
	err error
}
type installState struct {
	pending  *extensions.Package
	incoming chan result
	fetching bool
}

func (a *app) pollInstall() {
	select {
	case r := <-a.incoming:
		a.pending = r.pkg
		a.fetching = false
		a.incoming = nil
		a.dirty = true
		if r.err != nil {
			a.report(r.err)
		} else if a.panel != "manager" {
			a.notice = "Review the downloaded package in Extensions"
		}
	default:
	}
}

// Downloads and decompression stay off the UI thread. Only the trusted shell
// can request installation after displaying the package's declared site access.
func (a *app) manageExtension(m command) {
	dir := filepath.Join(a.dir, "extensions")
	switch m.Action {
	case "fetch", "upload":
		if a.fetching {
			return
		}
		a.pending = nil
		a.fetching = true
		ch := make(chan result, 1)
		a.incoming = ch
		go func() {
			var r result
			if m.Action == "fetch" {
				r.pkg, r.err = extensions.Fetch(m.Value)
			} else {
				var data []byte
				if len(m.Value) > 6<<20 {
					r.err = errors.New("choose an extension smaller than 4 MB")
				} else {
					data, r.err = base64.StdEncoding.DecodeString(m.Value)
					if r.err == nil {
						r.pkg, r.err = extensions.Inspect(data, "Local file")
					}
				}
			}
			ch <- r
		}()
		return
	case "install":
		if a.pending == nil {
			return
		}
		if err := a.pending.Install(dir); err != nil {
			a.report(err)
			return
		}
		a.notice = "Installed " + a.pending.Name + ". Reload a matching tab to use it."
		a.pending = nil
	case "reject":
		a.pending = nil
		return
	case "toggleExtension", "removeExtension":
		for _, e := range a.extensions {
			if e.ID == m.Value {
				if err := e.Change(dir, m.Action == "removeExtension"); err != nil {
					a.report(err)
					return
				}
				a.notice = "Extension updated. Reload matching pages to apply changes."
				break
			}
		}
	}
	a.report(a.reloadExtensions())
}
