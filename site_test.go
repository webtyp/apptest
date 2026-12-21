package apptest_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"webtyp.com/apptest"
)

// siteModule writes a static site that exposes the window function echo and returns its root. It wires every sibling
// webtyp checkout with replace, as sitec's own fixtures do.
func siteModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	here, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	var replaces strings.Builder
	entries, _ := os.ReadDir(here)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(here, e.Name(), "go.mod"))
		if err != nil {
			continue
		}
		if first, _, _ := strings.Cut(string(data), "\n"); strings.HasPrefix(first, "module webtyp.com/") {
			fmt.Fprintf(&replaces, "replace %s => %s\n", strings.TrimPrefix(first, "module "), filepath.Join(here, e.Name()))
		}
	}
	if replaces.Len() == 0 {
		t.Skip("apptest: the sibling webtyp checkouts are not here; the site fixture needs them")
	}
	files := map[string]string{
		"go.mod": "module example.com/site\n\ngo 1.27\n\nrequire (\n\twebtyp.com/css v0.0.0\n\twebtyp.com/js v0.0.0\n)\n\n" + replaces.String(),
		"css.go": "//go:build !wasm\n\npackage site\n\nimport \"webtyp.com/css\"\n\ntype Styles struct{}\n\nfunc (s *Styles) RenderCSS() *css.Stylesheet {\n\treturn css.NewStylesheet(css.Raw(\"body { margin: 0; }\"))\n}\n",
		"web/browser/main.go": "package main\n\nimport \"webtyp.com/js\"\n\nfunc main() {\n" +
			"\tjs.Global().Set(\"echo\", js.FuncOf(func(this js.Value, args []js.Value) any { return \"echo:\" + args[0].String() }))\n\tselect {}\n}\n",
	}
	for name, src := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir = dir
	if out, err := tidy.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, out)
	}
	return dir
}

func TestRunStaticSite_ASessionCallsAFunctionThePageExposes(t *testing.T) {
	apptest.RunStaticSite(t, siteModule(t), apptest.SiteStory{
		ID:   "H-SITE-01",
		Says: "a visitor opens the site and the page answers a call to the function it exposes",
		Run: func(site *apptest.RunningSite) {
			visitor := site.NewSession().OpenHome()
			if got := visitor.CallPageFunction("echo", "hola"); got != "echo:hola" {
				t.Fatalf("echo = %q, want %q", got, "echo:hola")
			}
		},
	})
}
