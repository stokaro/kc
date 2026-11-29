package ui

// These tests cover the keys that stand in for keys common terminals do
// not send (ADR 0381): the Esc prefix, M-<digit> as the F-key, the menu
// entries of the M- keys and the hint about Option. The App's routing is
// unexported, so they are white-box like the rest of the package.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
	nav "github.com/stokaro/kc/internal/navigation"
	"github.com/stokaro/kc/pkg/appconfig"
	tuikeys "github.com/stokaro/kc/tui/keys"
	tuimodal "github.com/stokaro/kc/tui/modal"
)

// viewerMetaKeys are the M- keys that act only inside a viewer. The F9 menu
// bar does not open over a viewer; its footer lists each of these keys as
// a hint that a click runs.
var viewerMetaKeys = map[string]bool{"M-a": true, "M-A": true, "M-g": true, "M-m": true, "M-v": true, "M-z": true}

// sameActionShortcut names the key a menu entry shows for an action that
// has two keys: Quick search shows C-s, and M-s does the same.
var sameActionShortcut = map[string]string{"M-s": "C-s"}

// Every key kc binds itself is reachable without it: the menu bar has an
// entry that shows the key, or, for a key of the viewer, the viewer's
// footer has a hint for it. The list comes from the key table, so a new
// M- key or C-x chord without an entry fails here (#381). Access, the
// overview, attach, the container shell and the node actions had none.
func TestEveryBuiltinKeyHasAMenuEntry(t *testing.T) {
	app := newMenuTestApp(t)
	inMenu := make(map[string]bool)
	for _, m := range app.menuBarMenus() {
		for _, it := range m.Items {
			if it.Shortcut != "" {
				inMenu[it.Shortcut] = true
			}
		}
	}
	// A merged logs viewer with record actions shows every viewer hint.
	lv := NewLogsViewer("deployment/web", models.LogsSpec{}, nil, "")
	lv.onFilter = func() tea.Cmd { return nil }
	lv.onFields = func() tea.Cmd { return nil }
	lv.onSources = func() tea.Cmd { return nil }
	lv.merged = true
	inFooter := make(map[string]bool)
	for _, h := range lv.FooterHints() {
		inFooter[h.Key] = true
	}
	for key, what := range appconfig.BuiltinHotkeys() {
		switch {
		case inMenu[key], inMenu[sameActionShortcut[key]]:
		case viewerMetaKeys[key] && inFooter[key]:
		default:
			t.Errorf("%s (%s) has no menu entry: add one in menu_bar.go, or a footer hint in its viewer", key, what)
		}
	}
}

// escFormNeedsTarget are the M- keys whose Esc form, like the M- key, goes
// on to the shell line when the panel has nothing for it to act on. The
// test list has no nodes and no object columns.
var escFormNeedsTarget = map[string]string{"M-n": "a node list", "M-o": "an object list", "M-r": "an object list"}

// Each M- key of the panels has an Esc form for terminals whose Option or
// Alt key does not send Meta: Esc and the letter. A key kc does not take
// after Esc starts the shell line, which is how Esc i failed (#381). The
// keys come from the key table, so a new M- key needs its Esc form.
func TestEveryPanelMetaKeyHasAnEscForm(t *testing.T) {
	for key := range appconfig.BuiltinHotkeys() {
		letter, ok := strings.CutPrefix(key, "M-")
		if !ok || viewerMetaKeys[key] || escFormNeedsTarget[key] != "" {
			continue
		}
		t.Run(key, func(t *testing.T) {
			app, shell := shellKeysApp(t)
			shell.take()
			app.Update(escKey)
			app.Update(tea.KeyPressMsg{Code: []rune(letter)[0], Text: letter})
			if got := shell.take(); got != "" {
				t.Errorf("Esc %s typed %q on the shell line; kc must take it as %s", letter, got, key)
			}
			if app.escPending() {
				t.Errorf("the Esc prefix still waits after Esc %s", letter)
			}
		})
	}
}

// Esc i opens the overview as M-i does; it typed "i" on the shell line.
func TestEscIOpensTheOverview(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []tea.KeyPressMsg
	}{
		{"M-i", []tea.KeyPressMsg{{Code: 'i', Mod: tea.ModAlt}}},
		{"Esc i", []tea.KeyPressMsg{escKey, {Code: 'i', Text: "i"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, shell := shellKeysApp(t)
			app.leftNav = nav.NewNavigator(mkFolder("root"))
			for _, k := range tc.keys {
				app.Update(k)
			}
			if got := shell.take(); got != "" {
				t.Errorf("the shell got %q", got)
			}
			walk := app.panelNavs[0]
			if walk == nil || len(walk.path.Elems) != 1 || walk.path.Elems[0].ID != models.OverviewRowID {
				t.Fatalf("the left panel does not walk to /overview: %+v", walk)
			}
		})
	}
}

// M-<digit> is the F-key in the panels, as Esc <digit> is: tmux before
// 3.5 joins a fast Esc and digit into one Meta key, and kc mapped no
// M-<digit>, so the key went to the shell. A custom command's hotkey
// still takes it.
func TestAltDigitIsTheFunctionKey(t *testing.T) {
	alt := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }

	app, shell := shellKeysApp(t)
	app.Update(alt('9'))
	if !app.screen.Menu().IsOpen() {
		t.Fatal("M-9 did not open the menu bar")
	}
	if got := shell.take(); got != "" {
		t.Errorf("M-9 reached the shell: %q", got)
	}
	app.screen.Menu().Close()

	_, cmd := app.Update(alt('0'))
	quit := false
	for _, m := range collect(cmd) {
		_, quit = m.(tea.QuitMsg)
	}
	if !quit {
		t.Error("M-0 did not quit, as F10 does with nothing running")
	}

	app.Update(alt('1'))
	if top := app.screen.Modals().TopName(); top == "" {
		t.Error("M-1 did not open the help, as F1 does")
	}

	hot := newHotkeyApp(t, appconfig.CommandConfig{
		Name: "Mine", Command: "echo mine", Type: appconfig.CommandTypeGlobal,
		Hotkey: "M-9", Confirm: appconfig.CommandConfirm{Enabled: true},
	})
	pressHotkeyApp(t, hot, tea.Key{Code: '9', Mod: tea.ModAlt})
	if hot.screen.Menu().IsOpen() {
		t.Error("M-9 opened the menu bar although a custom command takes it")
	}
	_ = modalText(t, hot, commandConfirmModal)
}

// M-<digit> in a dialog or viewer is the F-key there too.
func TestModalAltDigitIsTheFunctionKey(t *testing.T) {
	rec := &keyRecorder{}
	m := NewModal("viewer", rec)
	m.SetEsc(tuimodal.EscTwice)
	m.Show()
	m.Update(tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt})
	m.Update(tea.KeyPressMsg{Code: '0', Mod: tea.ModAlt})
	if strings.Join(rec.keys, ",") != "f3,f10" {
		t.Fatalf("content got %q, want [f3 f10]", rec.keys)
	}
}

// Esc F1 and Esc F2 open the panel options, as M-F1 and M-F2 do; desktops
// keep Alt-F1 and Alt-F2 for themselves.
func TestEscFunctionKeyOpensPanelOptions(t *testing.T) {
	for idx, fk := range []rune{tea.KeyF1, tea.KeyF2} {
		app := newMenuTestApp(t)
		ctx := t.Context()
		for _, p := range []*Panel{app.leftPanel, app.rightPanel} {
			p.UseFolder(ctx, true)
			p.SetFolder(ctx, mkFolder("root"), false)
		}
		app = feedMenu(app, keyEsc)
		_, cmd := app.Update(tea.KeyPressMsg{Code: fk})
		for _, m := range collect(cmd) {
			app.Update(m)
		}
		modal := app.screen.Modals().Window("view_options")
		if modal == nil || !modal.IsVisible() {
			t.Fatalf("Esc F%d: no panel options open (top %q)", idx+1, app.screen.Modals().TopName())
		}
		if vm, ok := modal.Content().(*ViewOptionsModel); !ok || vm.PanelIndex() != idx {
			t.Fatalf("Esc F%d: options of the wrong panel", idx+1)
		}
	}
}

// bottomLine is the plain text of the screen's last row.
func bottomLine(app *App) string {
	lines := screenLines(app)
	return lines[len(lines)-1]
}

// While C-x or Esc waits for its key, the function key bar says so; the
// next key or the Esc timeout clears it. A forgotten C-x used to take the
// next key unseen.
func TestPrefixMarkerShowsAndClears(t *testing.T) {
	app := newMenuTestApp(t)
	if strings.Contains(bottomLine(app), "C-x-") || strings.Contains(bottomLine(app), "Esc-") {
		t.Fatalf("a marker without a prefix: %q", bottomLine(app))
	}
	app = feedMenu(app, tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if line := bottomLine(app); !strings.HasPrefix(line, " C-x- ") || !strings.Contains(line, "PullDn") {
		t.Fatalf("after C-x the bar is %q", line)
	}
	app = feedMenu(app, tea.KeyPressMsg{Code: 'z', Text: "z"})
	if line := bottomLine(app); strings.Contains(line, "C-x-") {
		t.Fatalf("the key after C-x left the marker: %q", line)
	}

	app = feedMenu(app, keyEsc)
	first := escTimeoutOf(t, app)
	if line := bottomLine(app); !strings.HasPrefix(line, " Esc- ") {
		t.Fatalf("after Esc the bar is %q", line)
	}
	// A second Esc arms a new prefix; the first one's timeout leaves it.
	app = feedMenu(app, keyEsc, first)
	if !app.escPending() || !strings.HasPrefix(bottomLine(app), " Esc- ") {
		t.Fatalf("an earlier timeout ended the new prefix: %q", bottomLine(app))
	}
	// A click on a slot hits the key drawn there, after the marker.
	x := strings.Index(bottomLine(app), "PullDn")
	app = feedMenu(app, tea.MouseReleaseMsg{X: x, Y: app.screenHeight() - 1, Button: tea.MouseLeft})
	if !app.screen.Menu().IsOpen() {
		t.Fatalf("a click on PullDn at column %d with the marker shown did not open the menu bar", x)
	}
	app = feedMenu(app, keyEsc)

	// The timeout of another owner's Esc leaves the panels' prefix alone;
	// its own timeout ends it.
	app = feedMenu(app, keyEsc)
	var other tuikeys.Prefixes
	other.ArmEsc(time.Second)
	foreign, _ := other.EscTimeout()
	app = feedMenu(app, foreign)
	if !app.escPending() {
		t.Fatal("the timeout of another Esc prefix ended the panels' prefix")
	}
	app = feedMenu(app, escTimeoutOf(t, app))
	if line := bottomLine(app); app.escPending() || strings.Contains(line, "Esc-") {
		t.Fatalf("the Esc timeout left the marker: %q", line)
	}

	// Any key ends the prefix, also one kc handles before the Esc forms:
	// Esc Tab switches panels and leaves no prefix for the next key.
	app = feedMenu(app, keyEsc, tea.KeyPressMsg{Code: tea.KeyTab})
	if line := bottomLine(app); app.escPending() || strings.Contains(line, "Esc-") {
		t.Fatalf("Esc Tab left the prefix waiting: %q", line)
	}
}

// Esc 3 and M-3 run F3 with the checks of the function key bar: on a local
// text file they open the viewer.
func TestDigitFunctionKeyViewsTheRow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		keys []tea.Msg
	}{
		{"Esc 3", []tea.Msg{keyEsc, tea.KeyPressMsg{Code: '3', Text: "3"}}},
		{"M-3", []tea.Msg{tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newLocalPanelApp(t, dir, "notes.txt")
			for _, k := range tc.keys {
				app.Update(k)
			}
			if !app.screen.Modals().IsVisible() || !strings.Contains(app.View().Content, "hello local") {
				t.Fatalf("%s opened no viewer of the file", tc.name)
			}
		})
	}
}

// The dashboard takes Esc and a digit as the F-key; Esc alone steps back
// once the Esc timeout passes. It used to close at once on Esc.
func TestDashboardEscDigitIsTheFunctionKey(t *testing.T) {
	app := newDashboardTestApp(t, 100, 30)
	// Closing stops the engine; the fake sources have none.
	app.dash.engine = &gatedInfo{cancel: func() {}}
	app = feedMenu(app, tea.KeyPressMsg{Code: tea.KeyEscape})
	if !app.dashboardOpen() {
		t.Fatal("Esc closed the dashboard before the Esc timeout")
	}
	if line := bottomLine(app); !strings.HasPrefix(line, " Esc- ") {
		t.Errorf("the dashboard's key bar does not show the Esc prefix: %q", line)
	}
	app = feedMenu(app, tea.KeyPressMsg{Code: '3', Text: "3"})
	if !app.dashboardOpen() || !strings.Contains(screenLines(app)[0], "PAUSED") {
		t.Fatalf("Esc 3 did not pause the dashboard as F3 does: open=%t, top %q", app.dashboardOpen(), screenLines(app)[0])
	}
	if strings.Contains(bottomLine(app), "Esc-") {
		t.Errorf("the Esc prefix stayed after Esc 3: %q", bottomLine(app))
	}

	// M-<digit> is the F-key too: M-3 goes live again.
	app = feedMenu(app, tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt})
	if strings.Contains(screenLines(app)[0], "PAUSED") {
		t.Fatalf("M-3 did not go live: %q", screenLines(app)[0])
	}

	// F4 expands a widget. Esc Esc steps back twice: the second Esc
	// collapses it at once, and its own step closes the dashboard when
	// the timeout passes.
	app = feedMenu(app, tea.KeyPressMsg{Code: tea.KeyF4}, tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: tea.KeyEscape})
	if !app.dashboardOpen() || !app.escPending() {
		t.Fatalf("after F4 Esc Esc: open=%t prefix=%t", app.dashboardOpen(), app.escPending())
	}
	app = feedMenu(app, escTimeoutOf(t, app))
	if app.dashboardOpen() {
		t.Fatal("a lone Esc did not close the dashboard after the timeout")
	}

	// When the step back of Esc closes the dashboard, the next key goes
	// to the panels, as it did when Esc closed the dashboard at once:
	// Esc C-x leaves C-x waiting for its key there.
	app = newDashboardTestApp(t, 100, 30)
	app.dash.engine = &gatedInfo{cancel: func() {}}
	app = feedMenu(app, tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if app.dashboardOpen() || !ctrlXPending(app) {
		t.Fatalf("after Esc C-x: open=%t, C-x pending=%t; want closed with C-x pending", app.dashboardOpen(), ctrlXPending(app))
	}
}

// A composed Option character typed at the panels with an empty shell line
// shows, once, that Option does not send Meta and what to do instead. The
// character still reaches the shell.
func TestOptionCharacterShowsAHintOnce(t *testing.T) {
	hints := func(msgs []tea.Msg) int {
		n := 0
		for _, m := range msgs {
			if t, ok := m.(showToastMsg); ok && t.Text == optionMetaHintText {
				n++
			}
		}
		return n
	}
	app, shell := shellKeysApp(t)
	// œ is Option-q, and kc has no M-q: no hint.
	if n := hints(pressKeys(app, tea.KeyPressMsg{Code: 'œ', Text: "œ"})); n != 0 {
		t.Fatalf("Option-q (unbound) showed the hint")
	}
	app.screen.Shell().ClearTyped()
	shell.take()
	if n := hints(pressKeys(app, tea.KeyPressMsg{Code: 'ƒ', Text: "ƒ"})); n != 1 {
		t.Fatalf("Option-f showed the hint %d times, want once", n)
	}
	if got := shell.take(); got != "ƒ" {
		t.Errorf("the shell got %q, want the character as typed", got)
	}
	app.screen.Shell().ClearTyped()
	if n := hints(pressKeys(app, tea.KeyPressMsg{Code: '∂', Text: "∂"})); n != 0 {
		t.Errorf("the hint showed a second time")
	}

	// With text on the shell line the character is plain typing.
	app, _ = shellKeysApp(t)
	typeOnShellLine(app, "echo ")
	if n := hints(pressKeys(app, tea.KeyPressMsg{Code: 'ƒ', Text: "ƒ"})); n != 0 {
		t.Errorf("the hint showed while the shell line had text")
	}
}
