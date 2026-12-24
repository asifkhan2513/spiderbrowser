// SpiderBrowser targets 64-bit Windows with the Evergreen WebView2 runtime.
package main

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"spiderbrowser/pkg/browser"
	"strings"
)

// Embed the trusted UI so launching the exe never loads code from the current folder.
//
//go:embed frontend/index.html
var html string

//go:embed frontend/style.css
var css string

//go:embed frontend/app.js
var js string

//go:embed frontend/icon.png
var logo []byte

func main() {
	root, err := os.UserCacheDir()
	if err == nil {
		ui := strings.NewReplacer("icon.png", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(logo), `<link rel="stylesheet" href="style.css">`, "<style>"+css+"</style>", `<script src="app.js"></script>`, "<script>"+js+"</script>").Replace(html)
		err = browser.Run(filepath.Join(root, "SpiderBrowser"), ui)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		browser.ShowError(err)
		os.Exit(1)
	}
}
