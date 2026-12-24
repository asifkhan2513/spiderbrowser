package adblock

import (
	"os"
	"path/filepath"
	"testing"
)

// The added list applies even when an older profile already has local rules.
func TestBundledAndLocalRules(t *testing.T) {
	file := filepath.Join(t.TempDir(), "rules.txt")
	if err := os.WriteFile(file, []byte("||ads.example.org^\n@@||safe.ads.example.org^\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := Load(file, true)
	if err != nil {
		t.Fatal(err)
	}
	if f.Size() < 100000 {
		t.Fatal("missing bundled list")
	}
	for raw, want := range map[string]bool{
		"https://googleads.g.doubleclick.net/a":      true,
		"https://ads.example.org/":                   true,
		"https://safe.ads.example.org/":              false,
		"https://www.youtube.com/pagead/adview":      true,
		"https://www.youtube.com/watch?v=abc":        false,
		"https://www.youtube.com/youtubei/v1/player": false,
	} {
		if f.Block(raw, false) != want {
			t.Error(raw)
		}
	}
	if !f.Block("ads.example.org:443", true) {
		t.Error("CONNECT rule")
	}
	n := f.Count.Load()
	f.Enabled.Store(false)
	if f.Block("https://ads.example.org/", false) || f.Count.Load() != n {
		t.Error("shield did not turn off")
	}
}
