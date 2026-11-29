package ui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/stokaro/kc/internal/filexfer"
	"github.com/stokaro/kc/internal/help"
	"github.com/stokaro/kc/pkg/appconfig"
	"github.com/stokaro/kc/pkg/kubeconfig"
)

// resizeTestApp is an App with two fake panels at width x height.
func resizeTestApp(t *testing.T, width, height int) *App {
	t.Helper()
	a := newTransferApp(t)
	a.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return a
}

// emptyStyles are style sequences right before a reset, with no text
// between them: they draw nothing.
var emptyStyles = regexp.MustCompile(`(\x1b\[[0-9;]+m)+\x1b\[m`)

// drawnFrame is the rendered screen without empty style sequences, so two
// frames that draw the same cells in the same colors compare equal. The
// dashboard leaves such sequences at other places after a resize.
func drawnFrame(a *App) string {
	return emptyStyles.ReplaceAllString(viewString(a.View()), "")
}

// topContent is the content of the dialog on top.
func topContent(t *testing.T, a *App) tea.Model {
	t.Helper()
	m := a.screen.Modals().Active()
	if m == nil {
		t.Fatal("no dialog open")
	}
	return m.Content()
}

// openScaleConfirmation opens the Scale confirmation of shop/web and
// moves the focus to the Scale button.
func openScaleConfirmation(t *testing.T, a *App) {
	t.Helper()
	deliver(t, a, []tea.Msg{workloadStepMsg{change: scaleChangeFor(t, 2), ask: true, kubeContext: "kind-dev"}})
	deliver(t, a, pressDialog(t, a, keyText("3"), keyEnter))
	deliver(t, a, pressDialog(t, a, tea.KeyPressMsg{Code: tea.KeyLeft}))
}

// openNamedDelete opens the delete dialog that asks for the name web and
// types its first letter.
func openNamedDelete(a *App) {
	a.showDeleteDialog(func(m *DeleteConfirmModel) {
		m.Configure("deployment shop/web", "kind-dev")
		m.RequireName("web", 0, "")
	}, nil)
	a.Update(keyText("w"))
}

// keptTypedName checks the name typed into the delete dialog.
func keptTypedName(t *testing.T, a *App) {
	t.Helper()
	if v := a.deleteConfirm.input.Value(); v != "w" {
		t.Errorf("typed name = %q, want w", v)
	}
}

// A dialog kept the size and the place it got when it opened: after a
// resize from 120x40 to 80x24 it ran off the screen, and back at 120x40
// it stayed small and off center (follow-up to #411). Each case opens a
// dialog at 120x40, puts it in a state, and resizes the screen. The
// screen must then be the one the same dialog in the same state shows
// when opened at the new size, and the state must survive.
func TestOpenDialogsFollowAResize(t *testing.T) {
	t.Parallel()
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	longDest := "/srv/backups/" + strings.Repeat("deeper/", 12) + "copy"
	longCommand := "echo " + strings.TrimSpace(strings.Repeat("sweep the namespace ", 8))
	names := make([]string, 40)
	for i := range names {
		names[i] = fmt.Sprintf("ns-%02d", i)
	}
	cases := []struct {
		name string
		// app makes the App at a size; nil for resizeTestApp.
		app func(t *testing.T, width, height int) *App
		// open opens the dialog and puts it in the state a resize keeps.
		open func(t *testing.T, a *App)
		// kept checks that state on the resized App.
		kept func(t *testing.T, a *App)
		// overHelp is set when open ends with the help window over the
		// dialog. The help window is then closed at 80x24, and the
		// dialog under it must be the one opened at 80x24.
		overHelp bool
	}{
		{
			name: "input dialog",
			open: func(t *testing.T, a *App) {
				deliver(t, a, []tea.Msg{workloadStepMsg{change: scaleChangeFor(t, 2), ask: true, kubeContext: "kind-dev"}})
				deliver(t, a, pressDialog(t, a, keyText("1"), keyText("2"), tea.KeyPressMsg{Code: tea.KeyLeft}))
			},
			kept: func(t *testing.T, a *App) {
				in := topContent(t, a).(*TextInputModal)
				if v, pos := in.Value(), in.Position(); v != "12" || pos != 1 {
					t.Errorf("input = %q with the cursor at %d, want 12 at 1", v, pos)
				}
			},
		},
		{
			name: "confirmation",
			open: openScaleConfirmation,
			kept: func(t *testing.T, a *App) {
				c := topContent(t, a).(*workloadConfirmModel)
				if c.Focus() != 0 {
					t.Errorf("focus on button %d, want 0 (Scale)", c.Focus())
				}
				if text := words(windowText(t, a)); !strings.Contains(text, "kubectl --context kind-dev scale deployments.apps/web --replicas=3 -n shop") {
					t.Errorf("the confirmation lost its command:\n%s", text)
				}
			},
		},
		{
			// The command was wrapped at the width of the screen the
			// dialog opened on, so the dialog could not follow.
			name: "user command confirmation",
			open: func(t *testing.T, a *App) {
				cmd := appconfig.CommandConfig{
					Name: "Sweep", Command: longCommand, Type: appconfig.CommandTypeGlobal,
					Confirm: appconfig.CommandConfirm{Enabled: true},
				}
				a.confirmCommand(a.ownConn(a.activeIndex()), cmd, nil, schema.GroupVersionResource{}, func(appconfig.CommandConfig) tea.Cmd { return nil })
				a.Update(tea.KeyPressMsg{Code: tea.KeyTab})
			},
			kept: func(t *testing.T, a *App) {
				c := topContent(t, a).(*commandConfirmModel)
				if c.Focus() != 0 {
					t.Errorf("focus on button %d, want 0 (Run)", c.Focus())
				}
				if text := words(windowText(t, a)); !strings.Contains(text, longCommand) {
					t.Errorf("the confirmation lost its command:\n%s", text)
				}
			},
		},
		{
			name: "confirmation under help",
			open: func(t *testing.T, a *App) {
				openScaleConfirmation(t, a)
				a.showHelp(help.Keys)
			},
			kept: func(t *testing.T, a *App) {
				c := a.screen.Modals().Window(workloadConfirmModal).Content().(*workloadConfirmModel)
				if c.Focus() != 0 {
					t.Errorf("focus on button %d, want 0 (Scale)", c.Focus())
				}
			},
			overHelp: true,
		},
		{
			name: "delete dialog under help",
			open: func(t *testing.T, a *App) {
				openNamedDelete(a)
				a.showHelp(help.Keys)
			},
			kept:     keptTypedName,
			overHelp: true,
		},
		{
			name: "picker",
			open: func(t *testing.T, a *App) {
				useTestCluster(a, &kubeconfig.Context{Name: "kind-dev", Namespace: "default"}, nil)
				a.screen.SetFocus(1)
				a.showNamespacePicker(namespacesLoadedMsg{panel: 1, conn: a.ownConn(1).connID(), names: names})
				for _, k := range []tea.KeyPressMsg{keyText("n"), keyText("s"), {Code: tea.KeyEnd}} {
					a.Update(k)
				}
			},
			kept: func(t *testing.T, a *App) {
				p := topContent(t, a).(*ScopePickerModel)
				if got := p.choiceAt(p.selected).Value; got != "ns-39" || p.filter != "ns" {
					t.Errorf("selected %q with filter %q, want ns-39 with ns", got, p.filter)
				}
				if rows := windowText(t, a); !strings.Contains(strings.Join(rows, "\n"), "ns-39") {
					t.Errorf("the selected entry is not shown:\n%s", strings.Join(rows, "\n"))
				}
			},
		},
		{
			name: "delete dialog",
			open: func(_ *testing.T, a *App) { openNamedDelete(a) },
			kept: keptTypedName,
		},
		{
			name: "configuration file dialog",
			open: func(t *testing.T, a *App) {
				a.cfgStore = appconfig.NewStore(configPath)
				a.showConfigFile()
			},
			kept: func(*testing.T, *App) {},
		},
		{
			name: "copy dialog",
			open: func(t *testing.T, a *App) {
				a.openTransfer(&transferJob{
					model:     NewTransferModel([][2]string{{"Pod", "shop/web-1"}, {"From", "/data"}}, longDest, nil),
					req:       filexfer.Request{Dir: "/data", Entries: fileEntries("a.txt")},
					source:    &fakeTransferSource{sess: &transferFS{}},
					destPanel: 1,
				})
				a.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
				a.Update(keyText("2"))
			},
			kept: func(t *testing.T, a *App) {
				if v := a.transfer.model.dest.Value(); v != longDest+"2" {
					t.Errorf("destination = %q, want the typed %q", v, longDest+"2")
				}
			},
		},
		{
			name: "help window",
			open: func(t *testing.T, a *App) {
				a.showHelp(help.Keys)
			},
			kept: func(t *testing.T, a *App) {
				if p := a.helpViewer.Page(); p != help.Keys {
					t.Errorf("help shows %q, want %q", p, help.Keys)
				}
			},
		},
		{
			name: "help window over the dashboard",
			app:  newDashboardTestApp,
			open: func(t *testing.T, a *App) {
				a.showHelp(help.Dashboard)
			},
			kept: func(t *testing.T, a *App) {
				if !a.dashboardOpen() || a.helpViewer.Page() != help.Dashboard {
					t.Errorf("dashboard open %v, help shows %q", a.dashboardOpen(), a.helpViewer.Page())
				}
			},
		},
		{
			name: "viewer under its options",
			open: func(t *testing.T, a *App) {
				view := NewTextViewer("notes.txt", strings.Repeat("a line of the viewer\n", 60), "text", "text/plain", "notes.txt", a.viewerTheme(), nil, nil, nil)
				a.showViewerModal("notes.txt", view, nil)
				a.showViewerOptionsModal(view)
			},
			kept: func(t *testing.T, a *App) {
				if _, ok := topContent(t, a).(*ViewOptionsModel); !ok {
					t.Errorf("dialog on top is %T, want the viewer options", topContent(t, a))
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			newApp := tc.app
			if newApp == nil {
				newApp = resizeTestApp
			}
			a := newApp(t, 120, 40)
			tc.open(t, a)
			top := a.screen.Modals().TopName()
			if top == "" {
				t.Fatal("no dialog opened")
			}
			dialogScreen(t, a)
			for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 60, Height: 16}, {Width: 120, Height: 40}} {
				a.Update(size)
				fresh := newApp(t, size.Width, size.Height)
				tc.open(t, fresh)
				// dialogScreen also checks that the frame fits the screen.
				got, want := dialogScreen(t, a), dialogScreen(t, fresh)
				if a.screen.Modals().TopName() != top {
					t.Fatalf("after the resize to %dx%d the dialog on top is %q, want %q", size.Width, size.Height, a.screen.Modals().TopName(), top)
				}
				gotWin, wantWin := a.screen.Modals().Active().Drawn(), fresh.screen.Modals().Active().Drawn()
				if gotWin != wantWin {
					t.Errorf("after the resize to %dx%d the window is %+v, opened at that size %+v", size.Width, size.Height, gotWin, wantWin)
				}
				if got != want {
					t.Fatalf("after the resize to %dx%d the screen is\n%s\nopened at that size it is\n%s", size.Width, size.Height, got, want)
				}
				// The colors too: the focus, the selection and the marked
				// prefill are drawn in them.
				if drawnFrame(a) != drawnFrame(fresh) {
					t.Errorf("after the resize to %dx%d the screen has other colors than one opened at that size", size.Width, size.Height)
				}
				tc.kept(t, a)
			}
			if !tc.overHelp {
				return
			}
			a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			fresh := newApp(t, 80, 24)
			tc.open(t, fresh)
			for _, app := range []*App{a, fresh} {
				app.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
				if app.screen.Modals().TopName() == helpModalName || app.screen.Modals().TopName() == "" {
					t.Fatalf("Esc must close the help window and leave the dialog, top is %q", app.screen.Modals().TopName())
				}
			}
			if got, want := dialogScreen(t, a), dialogScreen(t, fresh); got != want {
				t.Fatalf("with the help window closed at 80x24 the screen is\n%s\nopened at that size it is\n%s", got, want)
			}
			if drawnFrame(a) != drawnFrame(fresh) {
				t.Errorf("with the help window closed at 80x24 the screen has other colors than one opened at that size")
			}
			tc.kept(t, a)
		})
	}
}

// The help window keeps a picture of the screen behind it, shell line
// included, and draws it again on a resize. A narrower terminal must not
// leave the shell line of the old width in that picture: padded to the
// old width, it made every row of the help window wrap.
func TestHelpWithAShellFollowsANarrowerTerminal(t *testing.T) {
	t.Parallel()
	a := resizeTestApp(t, 120, 40)
	attachShell(t, a)
	dialogScreen(t, a)
	a.showHelp(help.Keys)
	dialogScreen(t, a)
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	// dialogScreen fails on a frame of more rows or columns than the screen.
	dialogScreen(t, a)
}
