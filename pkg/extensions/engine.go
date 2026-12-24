package extensions

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// Scripts runs background logic once per matching top-level load. goja has no
// DOM or filesystem bridge. DOM code is executed separately by the tab's JS engine.
func (e Extension) Scripts(raw, title string) (string, error) {
	if !e.matchesURL(raw) {
		return "", nil
	}
	var scripts []string
	if e.background != nil {
		vm := goja.New()
		vm.SetMaxCallStackSize(512)
		api := vm.NewObject()
		api.Set("url", raw)
		api.Set("title", title)
		api.Set("inject", func(s string) {
			if len(scripts) >= 32 || len(s) > 1<<20 {
				panic(vm.NewTypeError("script limit reached"))
			}
			scripts = append(scripts, s)
		})
		vm.Set("spider", api)
		timer := time.AfterFunc(150*time.Millisecond, func() { vm.Interrupt("extension timed out") })
		_, err := vm.RunProgram(e.background)
		timer.Stop()
		if err != nil {
			return "", fmt.Errorf("%s: %w", e.Name, err)
		}
	}
	// Guard against navigation between the event and asynchronous ExecuteScript.
	quoted, _ := json.Marshal(raw)
	var code strings.Builder
	fmt.Fprintf(&code, "if (location.href === %s) {\n", quoted)
	for _, s := range append(scripts, e.scripts...) {
		fmt.Fprintf(&code, "try { (() => {\n%s\n})(); } catch (error) { console.error(error); }\n", s)
	}
	code.WriteString("}")
	return code.String(), nil
}
