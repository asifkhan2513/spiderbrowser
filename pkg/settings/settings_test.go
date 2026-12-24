package settings

import "testing"

func TestProfileDefaultsAndPreferences(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Block || !c.Autofill || !c.Passwords || c.Engine != "Google" || c.Sidebar || c.Lite {
		t.Fatalf("defaults %+v", c)
	}
	if c.Resolve("light browser") != "https://www.google.com/search?q=light+browser" {
		t.Error("Google search")
	}
	c.Block = false
	c.Engine = "DuckDuckGo"
	c.Lite = true
	if err := Write(dir, "settings.json", c); err != nil {
		t.Fatal(err)
	}
	saved, err := Load(dir)
	if err != nil || saved != c {
		t.Fatal("preferences overwritten", err)
	}
}
