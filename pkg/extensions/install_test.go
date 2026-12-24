package extensions

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestReviewInstallAndDisable(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"manifest.json": `{"name":"Test package","matches":["https://example.com/*"],"js":["src/page.js"]}`,
		"src/page.js":   "document.title='Test extension'",
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := Inspect(buf.Bytes(), "Local file")
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := Load(dir); len(list) != 0 {
		t.Fatal("package installed without confirmation")
	}
	if err = p.Install(dir); err != nil {
		t.Fatal(err)
	}
	list, err := Load(dir)
	if err != nil || len(list) != 1 {
		t.Fatal("load", err)
	}
	e := list[0]
	js, err := e.Scripts("https://example.com/", "")
	if err != nil || !strings.Contains(js, "Test extension") {
		t.Error("missing page code")
	}
	if js, _ := e.Scripts("https://unrelated.example/", ""); js != "" {
		t.Error("match scope")
	}
	if err = e.Change(dir, false); err != nil {
		t.Fatal(err)
	}
	list, err = Load(dir)
	if err != nil || !list[0].Disabled {
		t.Fatal("disable failed")
	}
	if err = e.Change(dir, true); err != nil {
		t.Fatal(err)
	}
	if list, _ = Load(dir); len(list) != 0 {
		t.Error("remove failed")
	}
}

func TestUnsupportedScript(t *testing.T) {
	code := "// ==UserScript==\n// @name Test\n// @match https://example.com/*\n// @grant GM_xmlhttpRequest\n// ==/UserScript=="
	if _, err := Inspect([]byte(code), "Local file"); err == nil {
		t.Fatal("unsupported privileges accepted")
	}
}
