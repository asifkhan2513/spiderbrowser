// Native page sizing, popup clipping and fullscreen transitions for Windows.
package browser

import (
	"errors"
	"math"
	"net/url"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"spiderbrowser/pkg/settings"
)

type placement struct {
	Length, Flags, Show    uint32
	MinX, MinY, MaxX, MaxY int32
	Normal                 rectBounds
}
type monitorInfo struct {
	Size         uint32
	Bounds, Work rectBounds
	Flags        uint32
}
type displayState struct {
	uiScale                     int32
	host, oldStyle              uintptr
	oldPlacement                placement
	full, manualFull, videoFull bool
	popup, content              rectBounds
	notch                       rectBounds
}

var gdi = windows.NewLazySystemDLL("gdi32.dll")

func (a *app) initDisplay() error {
	// A separate clipping parent lets the toolbar show a menu above a live
	// site without hiding the tab, changing its viewport or pausing video.
	a.host, _, _ = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x46000000, 0, 0, 1, 1, a.hwnd, 0, 0, 0)
	if a.host == 0 {
		return errors.New("could not create the page host")
	}
	a.titleTheme()
	// Resource 1 is the group icon in icon_windows_amd64.syso.
	instance, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	for i, size := range []uintptr{16, 32} {
		if h := win("LoadImageW", instance, 1, 1, size, size, 0x8000); h != 0 {
			win("SendMessageW", a.hwnd, 0x80, uintptr(i), h)
		}
	}
	return nil
}
func (a *app) titleTheme() {
	var dark uint32
	if a.config.Theme == "dark" {
		dark = 1
	}
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(a.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
}

func (a *app) layoutViews(rect rectBounds) {
	t := a.current()
	page := t != nil && t.web != nil && t.URL != settings.Start && a.panel == ""
	ai := a.aiOpen && a.panel == "" && !a.full
	dpi := a.uiScale
	if dpi == 0 {
		dpi = int32(win("GetDpiForWindow", a.hwnd)) * 10
	}
	px := func(css int32) int32 { return (css*dpi + 480) / 960 }
	leftWidth := min(px(400), rect.Right/2)
	if rect.Right < px(720) {
		leftWidth = rect.Right
	}
	// For normal browsing keep a toolbar-sized UI surface. A full-screen
	// backing surface is only useful for a menu, sidebar or built-in panel.
	shell := rect
	if page && !a.full && !a.config.Sidebar && !ai && a.popup.Right == 0 {
		height := int32(86)
		if a.config.BookmarksBar {
			height += 30
		}
		shell.Bottom = min(shell.Bottom, px(height))
	}
	a.shell.show(shell, !a.full || !page)
	if !page && !(ai && a.ai != nil) {
		win("ShowWindow", a.host, 0)
		a.content = rectBounds{}
	}
	if page || (ai && a.ai != nil) {
		// Match the CSS header and sidebar sizes, including fractional Windows scaling.
		if !a.full {
			h := int32(86)
			if a.config.BookmarksBar {
				h += 30
			}
			rect.Top = min(rect.Bottom-1, (h*dpi+480)/960)
			if ai {
				// Leave the search form in the shell above the AI results.
				if a.ai == nil {
					rect.Left = leftWidth
				}
				if !page || leftWidth == rect.Right {
					rect.Right = leftWidth
					rect.Top = min(rect.Bottom-1, rect.Top+px(102))
					page = false
				}
			} else if a.config.Sidebar && rect.Right*960 >= 640*dpi {
				rect.Left = (228*dpi + 480) / 960
			}
		}
		cut := rectBounds{}
		if ai && a.ai != nil && page {
			cut = rectBounds{Right: leftWidth + 1, Bottom: px(102)}
		}
		if a.content != rect || a.notch != cut {
			a.notch = cut
			a.content = rect
			win("SetWindowPos", a.host, 0, uintptr(rect.Left), uintptr(rect.Top), uintptr(rect.Right-rect.Left), uintptr(rect.Bottom-rect.Top), 0x50)
			a.applyRegion()
		}
	}
	bounds := rectBounds{Right: rect.Right - rect.Left, Bottom: rect.Bottom - rect.Top}
	if a.ai != nil {
		results := bounds
		results.Right = leftWidth
		if page {
			results.Top = min(results.Bottom-1, px(102))
			bounds.Left = leftWidth + 1
		}
		a.ai.show(results, ai)
	}
	if ai && bounds.Right <= bounds.Left {
		page = false
	}
	split := !a.full && page && a.split[0] != 0 && a.split[1] != 0 && bounds.Right >= px(480)
	for _, item := range a.tabs {
		area := bounds
		if split && a.paired(item.ID) {
			if item.ID == a.split[0] {
				area.Right = bounds.Right/2 - 1
			} else {
				area.Left = bounds.Right/2 + 1
			}
			item.show(area, true)
		} else {
			item.show(area, page && t == item)
		}
	}
}

// The shell reports popup edges in physical client pixels. Give Windows
// ownership of the resulting clipping region only after SetWindowRgn succeeds.
func (a *app) applyRegion() {
	b, r := a.content, a.popup
	if b.Right == 0 {
		return
	}
	menu := r.Right > r.Left && r.Bottom > b.Top
	if a.full || (!menu && a.notch.Right == 0) {
		win("SetWindowRgn", a.host, 0, 1)
		return
	}
	region, _, _ := gdi.NewProc("CreateRectRgn").Call(0, 0, uintptr(b.Right-b.Left), uintptr(b.Bottom-b.Top))
	if a.notch.Right > 0 {
		mask, _, _ := gdi.NewProc("CreateRectRgn").Call(0, 0, uintptr(a.notch.Right), uintptr(a.notch.Bottom))
		gdi.NewProc("CombineRgn").Call(region, region, mask, 4)
		gdi.NewProc("DeleteObject").Call(mask)
	}
	if menu {
		cut, _, _ := gdi.NewProc("CreateRoundRectRgn").Call(uintptr(r.Left-b.Left), uintptr(r.Top-b.Top), uintptr(r.Right-b.Left+1), uintptr(r.Bottom-b.Top+1), 22, 22)
		gdi.NewProc("CombineRgn").Call(region, region, cut, 4)
		gdi.NewProc("DeleteObject").Call(cut)
	}
	if win("SetWindowRgn", a.host, region, 1) == 0 {
		gdi.NewProc("DeleteObject").Call(region)
	}
}

func (a *app) fullscreen(enter bool) {
	if enter == a.full {
		return
	}
	const frame = 0x00cf0000
	styleIndex := ^uintptr(15)
	if enter {
		m := monitorInfo{}
		m.Size = uint32(unsafe.Sizeof(m))
		monitor := win("MonitorFromWindow", a.hwnd, 2)
		if ok, _, _ := user32.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&m))); ok == 0 {
			return
		}
		a.oldPlacement.Length = uint32(unsafe.Sizeof(a.oldPlacement))
		user32.NewProc("GetWindowPlacement").Call(a.hwnd, uintptr(unsafe.Pointer(&a.oldPlacement)))
		a.oldStyle = win("GetWindowLongPtrW", a.hwnd, styleIndex)
		a.full = true
		b := m.Bounds
		win("SetWindowLongPtrW", a.hwnd, styleIndex, a.oldStyle&^(frame|0x01000000))
		win("SetWindowPos", a.hwnd, 0, uintptr(b.Left), uintptr(b.Top), uintptr(b.Right-b.Left), uintptr(b.Bottom-b.Top), 0x60)
	} else {
		a.full = false
		win("SetWindowLongPtrW", a.hwnd, styleIndex, a.oldStyle)
		user32.NewProc("SetWindowPlacement").Call(a.hwnd, uintptr(unsafe.Pointer(&a.oldPlacement)))
		win("SetWindowPos", a.hwnd, 0, 0, 0, 0, 0, 0x37)
	}
	a.layout()
	if t := a.current(); t != nil && t.controller != nil {
		put(t.controller, moveFocus, 0)
	}
}
func (a *app) leaveFullscreen() {
	if t := a.current(); a.videoFull && t != nil && t.web != nil {
		t.web.ExecuteScript("if(document.fullscreenElement) document.exitFullscreen()")
	}
	a.videoFull = false
	a.manualFull = false
	a.fullscreen(false)
}
func (a *app) zoom(t *tab, action string) {
	var z float64
	if err := t.controller.call(7, uintptr(unsafe.Pointer(&z))); err != nil {
		a.report(err)
		return
	}
	switch action {
	case "zoomIn":
		z += 0.1
	case "zoomOut":
		z -= 0.1
	default:
		z = 1
	}
	z = max(0.5, min(3.0, z))
	a.report(t.controller.call(8, uintptr(math.Float64bits(z))))
}

// YouTube media uses direct connections. The WebView2 request callback
// still applies per-tab filtering to advertising and analytics requests.
func proxyFlags(address string) string {
	return "--disk-cache-size=67108864 --proxy-server=http://" + address + " --proxy-bypass-list=*.googlevideo.com;*.ytimg.com;*.youtube.com;youtube.com;*.youtube-nocookie.com;youtubei.googleapis.com;*.doubleclick.net;doubleclick.net;*.googlesyndication.com;googlesyndication.com;*.googleadservices.com;googleadservices.com;adservice.google.com"
}
func within(host, domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }
func isYouTube(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return within(h, "youtube.com") || within(h, "youtube-nocookie.com") || h == "youtu.be"
}
func allowVideo(page, raw string, compat bool) bool {
	if !isYouTube(page) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if within(h, "googlevideo.com") || within(h, "ytimg.com") || h == "youtubei.googleapis.com" {
		return true
	}
	return compat && (isYouTube(raw) || within(h, "doubleclick.net") || within(h, "googlesyndication.com") || within(h, "googleadservices.com") || h == "adservice.google.com")
}
