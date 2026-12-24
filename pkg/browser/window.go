// Package browser hosts a trusted toolbar and one independent WebView2 controller
// per tab. All controllers share a profile and run on the Win32 UI thread.
package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	loader "github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"spiderbrowser/pkg/adblock"
	"spiderbrowser/pkg/extensions"
	"spiderbrowser/pkg/proxy"
	"spiderbrowser/pkg/settings"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var procedures sync.Map

func win(name string, args ...uintptr) uintptr {
	p, ok := procedures.Load(name)
	if !ok {
		p, _ = procedures.LoadOrStore(name, user32.NewProc(name))
	}
	r, _, _ := p.(*windows.LazyProc).Call(args...)
	return r
}
func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func ShowError(err error) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(err.Error()))), uintptr(unsafe.Pointer(wide("SpiderBrowser"))), 16)
}

// Wails loads WebView2 and supplies ICoreWebView2Environment. The small
// adapter below uses the Win64 COM ABI. Slot numbers include the inherited
// IUnknown methods and follow the WebView2 SDK's WebView2.h declaration order.
// Only the methods used by this host are bound.
type rectBounds struct{ Left, Top, Right, Bottom int32 }
type object struct{ methods *[121]uintptr }
type slot int

const (
	// ICoreWebView2 and its versioned interfaces
	getSettings         slot = 3
	source              slot = 4
	navigate            slot = 5
	navigateHTML        slot = 6
	navigationStarting  slot = 7
	sourceChanged       slot = 11
	historyChanged      slot = 13
	navigationCompleted slot = 15
	executeScript       slot = 29
	reload              slot = 31
	postJSON            slot = 32
	webMessage          slot = 34
	canBack             slot = 38
	canForward          slot = 39
	goBack              slot = 40
	goForward           slot = 41
	stopNavigation      slot = 43
	newWindow           slot = 44
	titleChanged        slot = 46
	documentTitle       slot = 48
	resourceRequested   slot = 55
	addFilter           slot = 57
	windowClose         slot = 59
	downloadStarting    slot = 75  // _4
	getProfile          slot = 105 // _13
	clearBrowsingData   slot = 10  // ICoreWebView2Profile2

	// Environment and controller
	createController slot = 3
	createResponse   slot = 4
	visible          slot = 4
	setBounds        slot = 6
	moveFocus        slot = 12
	accelerator      slot = 19
	parentMoved      slot = 23
	closeController  slot = 24
	getWebView       slot = 25

	// Settings
	setMessages     slot = 6
	setStatusBar    slot = 10
	setDevTools     slot = 12
	setContextMenus slot = 14
	setHostObjects  slot = 16
	setZoomControl  slot = 18

	// Event arguments, including navigation, new windows and messages
	getURI           slot = 3
	cancelNavigation slot = 8
	success          slot = 3
	popupHandled     slot = 6
	userInitiated    slot = 8
	messageSource    slot = 3
	messageJSON      slot = 4
	getRequest       slot = 3
	setResponse      slot = 5
	keyKind          slot = 3
	keyCode          slot = 4
	keyHandled       slot = 8
)

//go:uintptrescapes
func (o *object) call(method slot, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return check(hr)
}
func (o *object) text(method slot, s string, extra ...uintptr) error {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return err
	}
	defer runtime.KeepAlive(p)
	return o.call(method, append([]uintptr{uintptr(unsafe.Pointer(p))}, extra...)...)
}
func (o *object) number(method slot) uint32 {
	var result uint32
	o.call(method, uintptr(unsafe.Pointer(&result)))
	return result
}
func (o *object) child(method slot) (*object, error) {
	var result *object
	err := o.call(method, uintptr(unsafe.Pointer(&result)))
	if result == nil && err == nil {
		err = errors.New("WebView2 returned an empty interface")
	}
	return result, err
}
func (o *object) query(id string) *object {
	guid, err := windows.GUIDFromString(id)
	if err != nil {
		return nil
	}
	var result *object
	if o.call(0, uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&result))) != nil {
		return nil
	}
	return result
}
func (o *object) ExecuteScript(script string) error { return o.text(executeScript, script, 0) }
func readString(obj *object, method slot) string {
	var p *uint16
	if obj.call(method, uintptr(unsafe.Pointer(&p))) != nil || p == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p)
}
func put(obj *object, method slot, value uintptr) { obj.call(method, value) }
func release(obj *object) {
	if obj != nil {
		obj.call(2)
	}
}
func check(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("WebView2 HRESULT 0x%08X", uint32(hr))
	}
	return nil
}

// Use one callback table for all two-argument COM events. The registry keeps
// each handler reachable exactly while the runtime holds references to it.
type handler struct {
	table  *[4]uintptr
	refs   atomic.Int32
	invoke func(uintptr, unsafe.Pointer)
}

var live sync.Map

func retain(h *handler) uintptr { return uintptr(h.refs.Add(1)) }
func drop(h *handler) uintptr {
	n := h.refs.Add(-1)
	if n == 0 {
		live.Delete(h)
	}
	return uintptr(n)
}
func queryHandler(h *handler, iid *windows.GUID, out **handler) uintptr {
	*out = nil
	if *iid != (windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}) {
		return 0x80004002
	}
	*out = h
	retain(h)
	return 0
}
func invokeHandler(h *handler, x uintptr, y unsafe.Pointer) uintptr { h.invoke(x, y); return 0 }

var completionTable = [4]uintptr{windows.NewCallback(queryHandler), windows.NewCallback(retain), windows.NewCallback(drop), windows.NewCallback(func(h *handler, hr uintptr) uintptr { h.invoke(hr, nil); return 0 })}
var table = [4]uintptr{windows.NewCallback(queryHandler), windows.NewCallback(retain), windows.NewCallback(drop), windows.NewCallback(invokeHandler)}

func callback(f func(uintptr, unsafe.Pointer)) *handler {
	h := &handler{table: &table, invoke: f}
	retain(h)
	live.Store(h, true)
	return h
}

func on(obj *object, method slot, fn func(unsafe.Pointer)) error {
	h := callback(func(_ uintptr, arg unsafe.Pointer) { fn(arg) })
	defer drop(h)
	var token int64
	return obj.call(method, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token)))
}

type view struct {
	bounds     rectBounds
	shown      bool
	controller *object
	web        *object
}

func (v *view) close() {
	if v.controller != nil {
		v.controller.call(closeController)
		release(v.web)
		release(v.controller)
		*v = view{}
	}
}
func (v *view) show(bounds rectBounds, showView bool) {
	if v.controller == nil {
		return
	}
	if v.shown == showView && (!showView || bounds == v.bounds) {
		return
	}
	if v.shown != showView {
		v.memoryTarget(!showView)
	}
	v.shown = showView
	v.bounds = bounds
	var b uintptr
	if showView {
		v.controller.call(setBounds, uintptr(unsafe.Pointer(&bounds)))
		b = 1
	}
	put(v.controller, visible, b)
}

type app struct {
	features
	displayState
	installState
	hwnd                                uintptr
	env                                 *object
	shell                               view
	dir, ui, notice, panel              string
	config                              settings.Config
	filter                              *adblock.Filter
	extensions                          []extensions.Extension
	history, bookmarks                  []Entry
	downloads                           []*download
	tabs                                []*tab
	active, next                        int
	dirty, historyDirty, ready, closing bool
	blocked                             uint64
	fatal                               error
	queue                               []func()
}

func (a *app) report(err error) {
	if err != nil {
		a.notice = err.Error()
		a.dirty = true
		log.Print(err)
	}
}
func (a *app) fail(err error) {
	a.fatal = err
	win("PostMessageW", a.hwnd, 0x10, 0, 0)
}

// EnvironmentCompleted is called by the Wails loader on the STA.
func (a *app) EnvironmentCompleted(code loader.HRESULT, env *loader.ICoreWebView2Environment) loader.HRESULT {
	if a.closing {
		return 0
	}
	if code < 0 || env == nil {
		a.fail(fmt.Errorf("WebView2 environment: 0x%X", uint32(code)))
		return 0
	}
	env.AddRef()
	a.env = (*object)(unsafe.Pointer(env))
	a.createView(a.hwnd, func(v view, err error) {
		if err != nil {
			a.fail(err)
			return
		}
		a.shell = v
		a.configureProfile()
		a.layout()
		if err = a.initShell(); err != nil {
			a.fail(err)
		}
	})
	return 0
}

func (a *app) createView(parent uintptr, done func(view, error)) {
	h := callback(func(result uintptr, p unsafe.Pointer) {
		if a.closing {
			return
		}
		if int32(uintptr(result)) < 0 || p == nil {
			done(view{}, fmt.Errorf("create controller: 0x%X", uint32(uintptr(result))))
			return
		}
		c := (*object)(p)
		c.call(1)
		put(c, visible, 0)
		web, err := c.child(getWebView)
		if err != nil {
			c.call(closeController)
			release(c)
			done(view{}, err)
			return
		}
		v := view{controller: c, web: web}
		err = on(c, accelerator, a.shortcut)
		if err != nil {
			v.close()
		}
		done(v, err)
	})
	defer drop(h)
	if err := a.env.call(createController, parent, uintptr(unsafe.Pointer(h))); err != nil {
		done(view{}, err)
	}
}

// Never expose the UI command channel to a remote document.
func (a *app) initShell() error {
	if err := a.enableExports(); err != nil {
		return err
	}
	w := a.shell.web
	s, err := w.child(getSettings)
	if err != nil {
		return err
	}
	defer release(s)
	put(s, setContextMenus, 0)
	put(s, setZoomControl, 0)
	put(s, setDevTools, 0)
	put(s, setStatusBar, 0)
	// NavigateToString starts as a data URI but commits as about:blank.
	// Allow precisely one initial document on this controller.
	initial := true
	if err = on(w, navigationStarting, func(arg unsafe.Pointer) {
		e := (*object)(arg)
		uri := readString(e, getURI)
		if !initial || (uri != "about:blank" && !strings.HasPrefix(uri, "data:text/html;")) {
			put(e, cancelNavigation, 1)
		}
		initial = false
	}); err != nil {
		return err
	}
	if err = on(w, newWindow, func(arg unsafe.Pointer) {
		e := (*object)(arg)
		put(e, popupHandled, 1)
	}); err != nil {
		return err
	}
	if err = on(w, webMessage, func(arg unsafe.Pointer) {
		e := (*object)(arg)
		if readString(e, messageSource) != "about:blank" {
			return
		}
		var msg command
		if json.Unmarshal([]byte(readString(e, messageJSON)), &msg) == nil {
			a.command(msg)
			if a.dirty {
				win("PostMessageW", a.hwnd, 0x8001, 0, 0)
			}
		}
	}); err != nil {
		return err
	}
	return w.text(navigateHTML, a.ui)
}

func (a *app) layout() {
	if a.hwnd == 0 || a.closing {
		return
	}
	var rect rectBounds
	user32.NewProc("GetClientRect").Call(a.hwnd, uintptr(unsafe.Pointer(&rect)))
	if rect.Right < 1 || rect.Bottom < 1 {
		return
	}
	a.layoutViews(rect)
}

func (a *app) tick() {
	q := a.queue
	a.queue = nil
	for _, f := range q {
		f()
	}
	a.pollInstall()
	a.pollDownloads()
	a.flush()
	n := a.filter.Count.Load()
	if !a.ready || (!a.dirty && a.blocked == n) {
		return
	}
	a.blocked = n
	state := map[string]any{
		"tabs": a.tabs, "active": a.active, "config": a.config,
		"blocked": n, "panel": a.panel, "bookmarks": a.bookmarks,
		"ruleCount": a.filter.Size(),
		"notice":    a.notice, "extensions": a.extensions, "pending": a.pending, "installing": a.fetching, "recent": a.history[:min(25, len(a.history))], "dir": a.dir,
	}
	a.addState(state)
	if a.panel == "downloads" {
		state["downloads"] = a.downloads
	}
	if a.panel == "history" {
		state["history"] = a.history
	}
	b, err := json.Marshal(state)
	if err == nil {
		err = a.shell.web.text(postJSON, string(b))
	}
	if err != nil {
		a.report(err)
		return
	}
	a.dirty = false
	a.notice = ""
}

// A regular overlapped window owns the WebView2 children and pumps COM messages.
type message struct {
	hwnd    uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

func (a *app) windowProc(hwnd, id, w, l uintptr) uintptr {
	switch id {
	case 5: // WM_SIZE
		a.layout()
	case 3: // WM_MOVE
		if a.shell.controller != nil {
			a.shell.controller.call(parentMoved)
		}
		if t := a.current(); t != nil && t.controller != nil {
			t.controller.call(parentMoved)
		}
	case 0x8001: // Commands deferred from WebView2 input callbacks.
		if !a.closing {
			a.tick()
		}
		return 0
	case 0x113: // WM_TIMER
		if !a.closing {
			a.tick()
		}
		return 0
	case 0x10: // WM_CLOSE
		if !a.closing {
			a.closing = true
			win("KillTimer", hwnd, 1)
			a.flush()
			for _, d := range a.downloads {
				release(d.op)
			}
			for _, t := range a.tabs {
				t.close()
			}
			a.shutdownAI()
			a.shell.close()
			release(a.env)
			win("DestroyWindow", hwnd)
		}
		return 0
	case 2: // WM_DESTROY
		win("PostQuitMessage", 0)
		return 0
	}
	return win("DefWindowProcW", hwnd, id, w, l)
}

func (a *app) reloadExtensions() error {
	list, err := extensions.Load(filepath.Join(a.dir, "extensions"))
	if err == nil {
		a.extensions = list
	}
	return err
}

func Run(dir, ui string) error {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return errors.New("SpiderBrowser needs 64-bit Windows")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		return err
	}
	defer windows.CoUninitialize()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	a := &app{dir: dir, ui: ui}
	var err error
	if a.config, err = settings.Load(dir); err != nil {
		return err
	}
	if err = settings.Read(dir, "bookmarks.json", &a.bookmarks); err != nil {
		return err
	}
	if err = settings.Read(dir, "history.json", &a.history); err != nil {
		return err
	}
	if a.filter, err = adblock.Load(filepath.Join(dir, "rules.txt"), a.config.Block); err != nil {
		return err
	}
	a.report(a.reloadExtensions())
	a.restorePins()
	p, err := proxy.Start(a.filter)
	if err != nil {
		return err
	}
	defer p.Close()
	// Use physical monitor pixels for the Win32 frame and the WebView2 surface.
	win("SetThreadDpiAwarenessContext", ^uintptr(3))
	width := min(1250, win("GetSystemMetrics", 0)*9/10)
	height := min(850, win("GetSystemMetrics", 1)*9/10)
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), uintptr(unsafe.Pointer(wide("SpiderBrowser"))), 0x02cf0000, 0x80000000, 0x80000000, width, height, 0, 0, 0, 0)
	if hwnd == 0 {
		return err
	}
	a.hwnd = hwnd
	if err := a.initDisplay(); err != nil {
		return err
	}
	if win("SetWindowLongPtrW", hwnd, ^uintptr(3), windows.NewCallback(a.windowProc)) == 0 {
		return errors.New("window setup failed")
	}
	win("ShowWindow", hwnd, 3)
	win("SetTimer", hwnd, 1, 200, 0)
	err = loader.CreateCoreWebView2EnvironmentWithOptions(a, loader.WithUserDataFolder(filepath.Join(dir, "WebView2")), loader.WithAdditionalBrowserArguments(proxyFlags(p.Address)), loader.WithExclusiveUserDataFolderAccess(true))
	if err != nil {
		win("SendMessageW", hwnd, 0x10, 0, 0)
		return err
	}
	var m message
	getMessage := user32.NewProc("GetMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	for {
		r, _, err := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) < 0 {
			return err
		}
		if r == 0 {
			break
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	return a.fatal
}
