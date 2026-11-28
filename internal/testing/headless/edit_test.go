package headless_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// editorScript is the KUBE_EDITOR of TestHeadlessEdit. It refuses to run
// without a terminal, as a real editor would fail, and changes the file
// as the mode file says: "add" adds a key, "rename" changes the name,
// which kubectl refuses after the editor closes.
const editorScript = `#!/bin/sh
[ -t 0 ] && [ -t 1 ] || { echo "editor: no terminal" >&2; exit 9; }
case "$(cat "$KC_EDIT_MODE_FILE")" in
rename) sed 's/^  name: headless-probe$/  name: renamed/' "$1" > "$1.kc" && mv "$1.kc" "$1" ;;
*) printf 'data:\n  edited: "yes"\n' >> "$1" ;;
esac
`

// TestHeadlessEdit runs F4 in the real kc binary on the driver's terminal,
// with the real kubectl of the envtest assets. kubectl and its editor get
// a terminal, and kc shows what kubectl said: the edited line after a
// change, and after a refused change a dialog with kubectl's error and
// the copy it saved (#383).
func TestHeadlessEdit(t *testing.T) {
	if os.Getenv("KC_HEADLESS") != "1" {
		t.Skip("run make test-headless for the binary smoke test")
	}
	kubectl := envtestKubectl(t)
	client, home, kubeconfig := smokeCluster(t)
	mode := filepath.Join(home, "edit-mode")
	setMode := func(m string) {
		t.Helper()
		if err := os.WriteFile(mode, []byte(m), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setMode("add")
	editor := filepath.Join(home, "editor.sh")
	// #nosec G306 -- kubectl runs the editor.
	if err := os.WriteFile(editor, []byte(editorScript), 0o700); err != nil {
		t.Fatal(err)
	}

	// kubectl saves a refused edit in TMPDIR. A short directory keeps the
	// path on one line of the dialog.
	tmp, err := os.MkdirTemp("/tmp", "kc-edit-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	t.Cleanup(cancel)
	s := startKC(t, ctx, home, kubeconfig,
		"PATH="+filepath.Dir(kubectl)+string(os.PathListSeparator)+os.Getenv("PATH"),
		"KUBE_EDITOR="+editor, "KC_EDIT_MODE_FILE="+mode, "TMPDIR="+tmp,
		"KC_HEADLESS_WRITABLE=1")
	s.until(ctx, "initial panels", smokeReady)

	// Quick search puts the cursor on the probe; F4 ends it and edits.
	s.send("key ctrl+s\ntext headless\nkey f4")
	// kubectl's own output lands on the released primary screen too; the
	// function bar says kc drew its screen again.
	s.until(ctx, "the edited line", func(screen string) bool {
		return smokeReady(screen) && strings.Contains(screen, "configmap/headless-probe edited")
	})
	cm, err := client.CoreV1().ConfigMaps("kc-smoke").Get(ctx, "headless-probe", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cm.Data["edited"] != "yes" {
		t.Fatalf("the edit did not reach the server: data %v", cm.Data)
	}

	setMode("rename")
	s.send("key f4")
	screen := s.until(ctx, "the dialog of the refused edit", func(screen string) bool {
		return strings.Contains(screen, "kubectl edit configmaps/headless-probe failed") && strings.Contains(screen, "Copy path")
	})
	for _, want := range []string{
		"error: At least one of apiVersion, kind and name was changed",
		"A copy of your changes has been stored to",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the dialog does not show %q:\n%s", want, screen)
		}
	}
	saved, err := filepath.Glob(filepath.Join(tmp, "kubectl-edit-*.yaml"))
	if err != nil || len(saved) != 1 {
		t.Fatalf("saved copies in %s: %v (%v)", tmp, saved, err)
	}
	if !strings.Contains(screen, `"`+saved[0]+`"`) {
		t.Errorf("the dialog does not name the saved copy %s:\n%s", saved[0], screen)
	}
	s.send("key enter")
	s.until(ctx, "panels after the dialog", func(screen string) bool {
		return smokeReady(screen) && !strings.Contains(screen, "failed")
	})
	s.quit(ctx)
}

// envtestKubectl is the kubectl of the envtest assets, which match the
// control plane.
func envtestKubectl(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("KUBEBUILDER_ASSETS")
	if dir == "" {
		dir = "/usr/local/kubebuilder/bin"
	}
	path := filepath.Join(dir, "kubectl")
	// #nosec G703 -- the envtest assets directory of this test run; this only inspects it.
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("no kubectl in the envtest assets %s: %v", dir, err)
	}
	return path
}
