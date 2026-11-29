package tui_test

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

const (
	tuiModule = "github.com/stokaro/kc/tui"
	kcModule  = "github.com/stokaro/kc"
)

// TestImportBoundary keeps kc, Kubernetes and controller-runtime out of the
// module, whether a package or a test imports them directly or through a
// dependency (docs/adr/0431-tui-module.md in the repository).
//
// In the repository's workspace such an import compiles: the kc module
// provides the package, and Go's internal rule does not stop it because
// tui's import paths lie under kc's. Without the workspace it does not
// build, and go list fails here.
func TestImportBoundary(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-test",
		"-f", "{{.ImportPath}} {{with .Module}}{{.Path}}{{end}}", "./...")
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			t.Fatalf("go list: %v\n%s", err, exit.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	listed := false
	reported := make(map[string]bool)
	for line := range strings.Lines(string(out)) {
		pkg, mod, _ := strings.Cut(strings.TrimSpace(line), " ")
		listed = listed || mod == tuiModule
		if outside(mod) && !reported[mod] {
			reported[mod] = true
			t.Errorf("tui depends on %s from the module %s", pkg, mod)
		}
	}
	if !listed {
		t.Fatalf("go list named no package of %s, so nothing was checked:\n%s", tuiModule, out)
	}
}

// outside reports whether tui must not depend on the module mod. The
// standard library has no module and passes.
func outside(mod string) bool {
	switch {
	case mod == tuiModule || strings.HasPrefix(mod, tuiModule+"/"):
		return false
	case mod == kcModule || strings.HasPrefix(mod, kcModule+"/"):
		return true
	}
	return strings.HasPrefix(mod, "k8s.io/") || strings.HasPrefix(mod, "sigs.k8s.io/")
}

func TestOutside(t *testing.T) {
	for mod, want := range map[string]bool{
		"":                               false,
		"github.com/stokaro/kc/tui":      false,
		"github.com/stokaro/kc/tui/v2":   false,
		"charm.land/bubbletea/v2":        false,
		"github.com/stokaro/kcx":         false,
		"github.com/stokaro/kc":          true,
		"github.com/stokaro/kc/v2":       true,
		"k8s.io/apimachinery":            true,
		"k8s.io/klog/v2":                 true,
		"sigs.k8s.io/controller-runtime": true,
		"sigs.k8s.io/yaml":               true,
	} {
		if got := outside(mod); got != want {
			t.Errorf("outside(%q) = %v, want %v", mod, got, want)
		}
	}
}
