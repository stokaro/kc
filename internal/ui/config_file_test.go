package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/help"
	"github.com/stokaro/kc/tui/menubar"
)

// configFileApp is a menu test app whose configuration file is
// ~/.kc/config.yaml under a temporary HOME, holding data, or missing when
// data is "". It loads the file as kc does at start.
func configFileApp(t *testing.T, data string) (*App, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".kc", "config.yaml")
	if data != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := newMenuTestApp(t)
	app.loadConfig()
	return app, path
}

// optionsItem returns the Options menu entry whose label, without its
// hotkey mark, is label.
func optionsItem(t *testing.T, app *App, label string) menubar.Item {
	t.Helper()
	for _, it := range app.menuBarMenus()[menuOptions].Items {
		if strings.ReplaceAll(it.Label, "&", "") == label {
			return it
		}
	}
	t.Fatalf("the Options menu has no %q entry", label)
	return menubar.Item{}
}

// openConfigFile opens the dialog from Options > Configuration file... and
// returns the screen as text.
func openConfigFile(t *testing.T, app *App) string {
	t.Helper()
	item := optionsItem(t, app, "Configuration file...")
	if item.Disabled {
		t.Fatal("Options > Configuration file... is gray")
	}
	item.Run()
	if !app.screen.Modals().IsVisible() || app.screen.Modals().TopName() != configFileModal {
		t.Fatalf("the entry opened %q, want the configuration file dialog", app.screen.Modals().TopName())
	}
	return ansi.Strip(viewString(app.View()))
}

// The configuration file had no menu entry and no help page: nothing in kc
// said where the file is or whether it loaded (#386). The dialog names the
// file as ~/.kc/config.yaml and what kc made of it at start.
func TestConfigFileDialogSaysWhetherTheFileLoaded(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want []string
	}{
		{"missing", "", []string{"Not found at start: kc runs with the defaults."}},
		{"loaded", "layout:\n  menuBarVisible: true\n", []string{"Loaded at start."}},
		{"broken", "layout: [\n", []string{"Not loaded at start: yaml:", "every context is read-only"}},
		{"bad section", "layout:\n  rightPanelMode: describ\n", []string{"Not loaded at start: layout.rightPanelMode", "defaults for layout"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := configFileApp(t, tc.data)
			screen := strings.Join(strings.Fields(openConfigFile(t, app)), " ")
			for _, want := range append([]string{"Configuration file", "~/.kc/config.yaml", "[< Edit >]", "Copy path", "start kc again after a change"}, tc.want...) {
				if !strings.Contains(screen, want) {
					t.Errorf("the dialog does not show %q:\n%s", want, ansi.Strip(viewString(app.View())))
				}
			}
		})
	}
}

// F1 in the dialog opens the page about the configuration file.
func TestConfigFileDialogHelp(t *testing.T) {
	if got := modalHelpPage(configFileModal); got != help.ConfigFile {
		t.Fatalf("F1 in the configuration file dialog opens %q, want %q", got, help.ConfigFile)
	}
}

// Edit opens the file in the editor F4 uses on a local file, also when
// neither the file nor ~/.kc exists yet, and reports whether what the
// editor saved loads.
func TestConfigFileEditRunsTheEditorAndChecksTheFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake editor is a shell script")
	}
	for _, tc := range []struct {
		name, data, saves, want string
		toast                   bool
	}{
		{"creates a missing file", "", "layout:\\n  menuBarVisible: false\\n", "~/.kc/config.yaml loads; kc uses it from the next start", false},
		{"saves a broken file", "layout:\n  menuBarVisible: true\n", "layout: [\\n", "~/.kc/config.yaml does not load: yaml:", true},
		{"quits without saving", "", "", "~/.kc/config.yaml was not saved; kc runs with the defaults", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, path := configFileApp(t, tc.data)
			editor := filepath.Join(t.TempDir(), "editor.sh")
			script := "#!/bin/sh\n"
			if tc.saves != "" {
				script += "printf '" + tc.saves + "' > \"$1\"\n"
			}
			if err := os.WriteFile(editor, []byte(script), 0o700); err != nil { // #nosec G306 -- the test runs it
				t.Fatal(err)
			}
			t.Setenv("KUBE_EDITOR", "")
			t.Setenv("EDITOR", editor)
			var ran []string
			app.execProcess = func(cmd *exec.Cmd, cb tea.ExecCallback) tea.Cmd {
				ran = append(ran, cmd.Args[len(cmd.Args)-1])
				return func() tea.Msg { return cb(cmd.Run()) }
			}

			openConfigFile(t, app)
			_, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			if app.screen.Modals().IsVisible() {
				t.Fatal("Edit left the dialog open")
			}
			msgs := runCmd(cmd)
			for range 3 {
				var next []tea.Msg
				for _, msg := range msgs {
					if _, ok := msg.(configFileMessage); ok {
						_, c := app.Update(msg)
						next = append(next, runCmd(c)...)
						continue
					}
					next = append(next, msg)
				}
				msgs = next
			}
			if len(ran) != 1 || ran[0] != path {
				t.Fatalf("the editor ran on %v, want once on %s", ran, path)
			}
			var got *showToastMsg
			for _, msg := range msgs {
				if m, ok := msg.(showToastMsg); ok {
					got = &m
				}
			}
			if got == nil || !strings.Contains(got.Text, tc.want) {
				t.Fatalf("message = %+v, want %q", got, tc.want)
			}
			if got.Info == tc.toast {
				t.Fatalf("message %q: info = %v, want an error %v", got.Text, got.Info, tc.toast)
			}
		})
	}
}

// Every key the menus show is on the Keys help page, so the page covers
// the keys of the panels that are not in appconfig's table: the function
// keys, C-w, C-u, the marks and the like.
func TestEveryMenuKeyIsOnTheKeysPage(t *testing.T) {
	app := newMenuTestApp(t)
	page, ok := help.Book().Lookup(help.Keys)
	if !ok {
		t.Fatal("no Keys page")
	}
	for _, m := range app.menuBarMenus() {
		for _, it := range m.Items {
			if it.Shortcut != "" && !strings.Contains(page.Markdown, "`"+it.Shortcut+"`") {
				t.Errorf("%s > %s: the Keys page does not list %s", strings.ReplaceAll(m.Title, "&", ""), strings.ReplaceAll(it.Label, "&", ""), it.Shortcut)
			}
		}
	}
}
