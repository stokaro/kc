package ui

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// A cd that changes the namespace scope and fails puts back the scope and
// the navigator of the old one, so the panel stays on its list; the same
// scope change without the bad name works.
func TestFailedCdKeepsNamespace(t *testing.T) {
	app, nsA, nsB := newHiddenTypeApp(t)
	pods := schema.GroupVersionResource{Version: "v1", Resource: "pods"}
	shellCd(t, app, "cd pods")
	atList(t, app, pods, nsA)
	nav, path := app.leftNav, app.leftPanel.GetCurrentPath()

	cmd := cdOnShellLine(t, app, "cd -n "+nsB+" nope")
	if toast := findToast(cmd); toast == nil || toast.Text != `cd: unknown resource type "nope"` {
		t.Fatalf("toast = %+v, want the unknown type error", toast)
	}
	if app.leftNav != nav || app.panelScope[0] != nsA {
		t.Fatalf("after the failed cd: navigator replaced %v, scope %q; want the old navigator and %q", app.leftNav != nav, app.panelScope[0], nsA)
	}
	atList(t, app, pods, nsA)
	if got := app.leftPanel.GetCurrentPath(); got != path {
		t.Fatalf("panel path = %s, want %s", got, path)
	}

	shellCd(t, app, "cd -n "+nsB+" pods")
	atList(t, app, pods, nsB)
}
