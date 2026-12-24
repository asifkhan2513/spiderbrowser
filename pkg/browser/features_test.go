package browser

import (
	"spiderbrowser/pkg/settings"
	"testing"
)

func TestPinRestoreIsLazy(t *testing.T) {
	dir := t.TempDir()
	a := &app{dir: dir, tabs: []*tab{
		{Pinned: true, URL: "https://example.org/docs", Title: "Docs"},
		{URL: "https://example.com/", Title: "Other"},
	}}
	a.savePins()
	b := &app{dir: dir}
	b.restorePins()
	if len(b.tabs) != 1 || !b.tabs[0].Pinned || b.tabs[0].URL != a.tabs[0].URL || b.tabs[0].web != nil {
		t.Fatal("unexpected pin restore")
	}
}

func TestNavigationPolicy(t *testing.T) {
	a := app{config: settings.Config{HTTPSOnly: true}}
	if a.upgrade("http://example.org/path?q=1") != "https://example.org/path?q=1" {
		t.Error("URL not upgraded")
	}
	if a.upgrade(settings.Start) != settings.Start || a.privacy.Upgrades != 1 {
		t.Error("unexpected upgrade count")
	}
	if validPairing("https://example.com/") || validPairing("wc:bad@2") {
		t.Error("invalid pairing accepted")
	}
}
