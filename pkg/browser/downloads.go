package browser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

// ICoreWebView2DownloadStartingEventArgs and ICoreWebView2DownloadOperation.
const (
	getOperation    slot = 3
	cancelStart     slot = 5
	resultPath      slot = 6
	setResultPath   slot = 7
	handledDownload slot = 9
	totalBytes      slot = 12
	receivedBytes   slot = 13
	downloadState   slot = 16
	cancelDownload  slot = 18
)

type download struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	State    string `json:"state"`
	Total    int64  `json:"total"`
	Received int64  `json:"received"`
	op       *object
}

// WebView2 handles cookies, POST bodies, blob URLs and native safety checks.
// Only redirect the destination, retaining the runtime's suggested base name.
func (a *app) startDownload(event *object) {
	cancel := func(err error) { put(event, cancelStart, 1); a.report(err) }
	name := filepath.Base(readString(event, resultPath))
	if !filepath.IsLocal(name) || name == "." || strings.ContainsAny(name, ":/\\") {
		cancel(errors.New("unsafe download name"))
		return
	}
	if err := os.MkdirAll(a.config.Downloads, 0700); err != nil {
		cancel(err)
		return
	}
	ext := filepath.Ext(name)
	path := filepath.Join(a.config.Downloads, name)
	for i := 1; ; i++ {
		busy := false
		for _, d := range a.downloads {
			if d.op != nil && strings.EqualFold(path, d.Path) {
				busy = true
				break
			}
		}
		_, err := os.Lstat(path)
		if !busy && os.IsNotExist(err) {
			break
		}
		if err != nil && !os.IsNotExist(err) {
			cancel(err)
			return
		}
		path = filepath.Join(a.config.Downloads, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
	}
	if err := event.text(setResultPath, path); err != nil {
		cancel(err)
		return
	}
	op, err := event.child(getOperation)
	if err != nil {
		cancel(err)
		return
	}
	put(event, handledDownload, 1)
	d := &download{ID: len(a.downloads) + 1, Path: path, State: "Downloading", op: op}
	a.downloads = append([]*download{d}, a.downloads...)
	a.notice = "Downloading " + filepath.Base(path)
	a.dirty = true
}

// Poll operations on the COM apartment thread. Unknown totals stay indeterminate.
func (a *app) pollDownloads() {
	for _, d := range a.downloads {
		op := d.op
		if op == nil {
			continue
		}
		var state int32
		before := d.Received
		op.call(totalBytes, uintptr(unsafe.Pointer(&d.Total)))
		op.call(receivedBytes, uintptr(unsafe.Pointer(&d.Received)))
		err := op.call(downloadState, uintptr(unsafe.Pointer(&state)))
		if err != nil || state != 0 {
			if err == nil && state == 2 {
				d.State = "Complete"
			} else {
				d.State = "Interrupted"
			}
			release(op)
			d.op = nil
			a.dirty = true
		}
		if before != d.Received {
			a.dirty = true
		}
	}
}
