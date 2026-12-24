package browser

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"unsafe"
)

// A site that initiates a standard WalletConnect v2 pairing stays the dapp.
// The browser renders the pairing QR locally. The phone owns the wallet and
// the decision to approve. Never persist the pairing URI in history or logs.
var pairingTopic = regexp.MustCompile("^[0-9a-fA-F]{64}@2$")
var pairingKey = regexp.MustCompile("^[0-9a-fA-F]{64}$")

func validPairing(raw string) bool {
	if len(raw) > 1800 || !strings.HasPrefix(raw, "wc:") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Fragment != "" || !pairingTopic.MatchString(u.Opaque) {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	return err == nil && len(q["symKey"]) == 1 && pairingKey.MatchString(q.Get("symKey")) && q.Get("relay-protocol") == "irn"
}

func (a *app) walletPrompt(t *tab, origin, raw string) {
	if t != a.current() || t.closed || t.AI || t.web == nil || !validPairing(raw) {
		return
	}
	sourceURL, err := url.Parse(readString(t.web, source))
	if err != nil || sourceURL.Scheme != "https" || sourceURL.User != nil {
		return
	}
	initiator, err := url.Parse(origin)
	if err != nil || initiator.Scheme != "https" || !strings.EqualFold(initiator.Host, sourceURL.Host) {
		return
	}
	id := t.ID
	site := "https://" + sourceURL.Host
	a.queue = append(a.queue, func() {
		if t.closed || a.active != id || t.web == nil {
			return
		}
		current, err := url.Parse(readString(t.web, source))
		if err != nil || current.Scheme != "https" || current.Host != sourceURL.Host {
			return
		}
		if a.full {
			a.leaveFullscreen()
		}
		a.panel = "wallet"
		a.layout()
		a.dirty = true
		// Use a one-shot message rather than adding sensitive pairing data to snapshots.
		b, _ := json.Marshal(map[string]string{"pairing": raw, "origin": site})
		a.report(a.shell.web.text(postJSON, string(b)))
	})
	win("PostMessageW", a.hwnd, 0x8001, 0, 0)
}

func (a *app) watchWallet(t *tab) error {
	v := t.web.query("{7a626017-28be-49b2-b865-3ba2b3522d90}")
	if v == nil {
		return nil
	}
	defer release(v)
	return on(v, 117, func(p unsafe.Pointer) {
		e := (*object)(p)
		raw := readString(e, 3)
		if !strings.HasPrefix(raw, "wc:") {
			return
		}
		put(e, 7, 1)
		if e.number(5) != 0 {
			a.walletPrompt(t, readString(e, 4), raw)
		}
	})
}
