package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	navui "github.com/stokaro/kc/internal/navigation"
	"github.com/stokaro/kc/pkg/appconfig"
)

// followerKeyApp returns an App whose right panel, active, is in mode and
// follows a pod under the left cursor that kc could view, edit and
// delete. writable gives the right panel an environment that permits
// both; otherwise every context is read-only.
func followerKeyApp(t *testing.T, mode PanelViewMode, writable bool) *App {
	t.Helper()
	ctx := t.Context()
	row := followObjectRow("shop", "web-0")
	row.SetResourceVerbs([]string{"get", "update", "delete"})
	row.WithViewContent(func() (string, string, string, string, string, error) {
		return "web-0", "kind: Pod", "yaml", "", "", nil
	})
	root := newLateFolder()
	root.add(row)
	app := NewApp()
	t.Cleanup(app.cancel)
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	app.leftNav = navui.NewNavigator(root)
	app.rightNav = navui.NewNavigator(newLateFolder())
	app.leftPanel.UseFolder(ctx, true)
	app.syncPanelWithNavigator(0)
	app.leftPanel.SelectByRowID(ctx, "web-0")
	app.setPanelMode(ctx, app.rightPanel, mode, "test")
	app.Update(followNoopMsg{})
	app.setActivePanel(1, "test")
	if writable {
		app.rightPanel.SetEnvironmentSupplier(func() PanelEnvironment {
			return PanelEnvironment{AllowEditObjects: true, AllowDeleteObjects: true, AllowCreateNamespaces: true}
		})
	} else {
		app.readOnlyOverride = ReadOnlyForced
	}
	return app
}

// Describe, Manifest, Logs and Info show the object under the other
// panel's cursor and act on none of it: the function key bar draws F3
// (but in Logs), F4, F5, F7 and F8 disabled, and help says they do
// nothing. The keys used to reach the followed object all the same: F4
// started kubectl edit, F8 a delete, F5 the copy dialog, F3 a viewer,
// and in read-only mode F4, F8, M-4 and M-8 said "Read-only mode" about
// a key that does nothing there.
func TestFollowerPanelsLeaveTheRowKeysAlone(t *testing.T) {
	type key struct {
		name string
		msg  tea.KeyPressMsg
		esc  bool
	}
	keys := []key{
		{"F4", tea.KeyPressMsg{Code: tea.KeyF4}, false},
		{"F5", tea.KeyPressMsg{Code: tea.KeyF5}, false},
		{"F8", tea.KeyPressMsg{Code: tea.KeyF8}, false},
		{"M-4", tea.KeyPressMsg{Code: '4', Mod: tea.ModAlt}, false},
		{"M-5", tea.KeyPressMsg{Code: '5', Mod: tea.ModAlt}, false},
		{"M-8", tea.KeyPressMsg{Code: '8', Mod: tea.ModAlt}, false},
		{"Esc 4", tea.KeyPressMsg{Code: '4', Text: "4"}, true},
		{"Esc 8", tea.KeyPressMsg{Code: '8', Text: "8"}, true},
	}
	viewKeys := []key{
		{"F3", tea.KeyPressMsg{Code: tea.KeyF3}, false},
		{"M-3", tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}, false},
	}
	for _, writable := range []bool{true, false} {
		for _, mode := range []PanelViewMode{PanelModeDescribe, PanelModeManifest, PanelModeLogs, PanelModeInfo} {
			all := keys
			if mode != PanelModeLogs {
				// F3 in a Logs panel shows its own session.
				all = append(append([]key(nil), keys...), viewKeys...)
			}
			for _, k := range all {
				name := modeLabel(mode) + "/" + k.name
				if !writable {
					name += "/read-only"
				}
				t.Run(name, func(t *testing.T) {
					app := followerKeyApp(t, mode, writable)
					if writable && !app.rightPanel.Capabilities(t.Context()).CanEdit {
						t.Fatal("the followed row cannot be edited; the test checks nothing")
					}
					app.escPressed = k.esc
					_, cmd := app.Update(k.msg)
					if toast := findToast(cmd); toast != nil {
						t.Fatalf("%s showed %q", k.name, toast.text)
					}
					if app.modalManager.IsModalVisible() {
						t.Fatalf("%s opened %q", k.name, app.modalManager.TopName())
					}
					if app.pendingDelete != nil {
						t.Fatalf("%s started a delete", k.name)
					}
				})
			}
		}
	}
}

// F7 creates a namespace only in /namespaces. Elsewhere its slot in the
// function key bar is empty, as F6's is, and F7, M-7 and Esc 7 do
// nothing, also in read-only mode, where they used to say "Read-only
// mode: Create namespace is disabled" in every list.
func TestF7IsLabeledAndRefusedOnlyInNamespaces(t *testing.T) {
	slot7 := func(app *App) functionKey {
		for _, k := range panelFunctionKeys(app.functionBarState()) {
			if k.ID == functionKeyNamespace {
				return k
			}
		}
		t.Fatal("no F7 in the function key bar")
		return functionKey{}
	}
	keys := map[string]tea.KeyPressMsg{
		"F7":  {Code: tea.KeyF7},
		"M-7": {Code: '7', Mod: tea.ModAlt},
	}
	for _, writable := range []bool{true, false} {
		for name, msg := range keys {
			t.Run(name+" outside /namespaces", func(t *testing.T) {
				app, panel := readOnlyTestApp(t, writable)
				panel.SetCurrentPath("/deployments")
				if k := slot7(app); k.Label != "" || k.Enabled {
					t.Fatalf("F7 slot in /deployments = %+v, want an empty disabled slot", k)
				}
				_, cmd := app.Update(msg)
				if toast := findToast(cmd); toast != nil {
					t.Fatalf("%s in /deployments showed %q", name, toast.text)
				}
				if app.modalManager.IsModalVisible() {
					t.Fatalf("%s in /deployments opened %q", name, app.modalManager.TopName())
				}
			})
		}
	}
	t.Run("Esc 7 outside /namespaces, read-only", func(t *testing.T) {
		app, panel := readOnlyTestApp(t, false)
		panel.SetCurrentPath("/deployments")
		app.escPressed = true
		if _, cmd := app.handleKeyMsg(tea.KeyPressMsg{Code: '7', Text: "7"}, nil); findToast(cmd) != nil {
			t.Fatalf("Esc 7 in /deployments showed %q", findToast(cmd).text)
		}
	})
	t.Run("in /namespaces", func(t *testing.T) {
		app, _ := readOnlyTestApp(t, true)
		if k := slot7(app); k.Label != "Namespace" || !k.Enabled {
			t.Fatalf("F7 slot in /namespaces = %+v, want Namespace, enabled", k)
		}
		app, _ = readOnlyTestApp(t, false)
		if k := slot7(app); k.Label != "Namespace" || k.Enabled {
			t.Fatalf("read-only F7 slot in /namespaces = %+v, want Namespace, disabled", k)
		}
		_, cmd := app.Update(tea.KeyPressMsg{Code: '7', Mod: tea.ModAlt})
		if toast := findToast(cmd); toast == nil || toast.text != "Read-only mode: Create namespace is disabled" {
			t.Fatalf("read-only M-7 in /namespaces: toast %+v, want the refusal", toast)
		}
	})
}

// F2 with no user menu entry for the row says so instead of doing
// nothing; the function key bar draws it disabled then.
func TestF2SaysWhyTheUserMenuIsEmpty(t *testing.T) {
	t.Run("no custom commands", func(t *testing.T) {
		app, _ := readOnlyTestApp(t, true)
		app.cfg.Commands = nil
		_, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyF2})
		toast := findToast(cmd)
		if toast == nil || !toast.info || toast.text != "No user menu entries; see Custom commands in help (F1)" {
			t.Fatalf("F2 with no custom commands: toast %+v", toast)
		}
		if app.modalManager.IsModalVisible() {
			t.Fatalf("F2 opened %q", app.modalManager.TopName())
		}
	})
	t.Run("no command applies", func(t *testing.T) {
		// Read-only mode hides a dangerous command.
		app, _ := readOnlyTestApp(t, false)
		app.cfg.Commands = []appconfig.CommandConfig{{Name: "Restart", Command: "kubectl rollout restart", Dangerous: true}}
		app.escPressed = true
		_, cmd := app.handleKeyMsg(tea.KeyPressMsg{Code: '2', Text: "2"}, nil)
		toast := findToast(cmd)
		if toast == nil || !strings.HasPrefix(toast.text, "No user menu entry applies here") {
			t.Fatalf("Esc 2 with no applicable command: toast %+v", toast)
		}
	})
}

// In a Logs panel the keys of the logs viewer say that they work there,
// which F3 opens on the panel's session. M-d and M-s used to be Requires
// and quick search there, and M-g, M-v and M-m went to the shell line.
func TestLogsPanelPointsViewerKeysToTheViewer(t *testing.T) {
	for _, k := range []struct {
		code rune
		want string
	}{
		{'g', "Filter (M-g)"},
		{'v', "Raw (M-v)"},
		{'d', "Fields (M-d)"},
		{'s', "Sources (M-s)"},
		{'m', "Solo (M-m)"},
	} {
		t.Run(k.want, func(t *testing.T) {
			app := followerKeyApp(t, PanelModeLogs, true)
			_, cmd := app.Update(tea.KeyPressMsg{Code: k.code, Mod: tea.ModAlt})
			toast := findToast(cmd)
			if toast == nil || !strings.HasPrefix(toast.text, k.want+" is in the logs viewer") {
				t.Fatalf("M-%c in a Logs panel: toast %+v", k.code, toast)
			}
			if app.rightPanel.Mode() != PanelModeLogs {
				t.Fatalf("M-%c moved the panel to %s", k.code, modeLabel(app.rightPanel.Mode()))
			}
		})
	}
}
