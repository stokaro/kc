package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/stokaro/kc/pkg/appconfig"
	tuiapp "github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/dialog"
)

// Options > Configuration file... shows where kc reads its settings and
// what it made of the file at start, and opens the file in the editor F4
// opens on a local file (#386). kc reads the file only at start, so a
// change applies at the next start; when the editor exits, kc reads the
// file again in the background and says whether it loads.

// configFileModal names the configuration file dialog.
const configFileModal = "config_file"

const (
	configFileEdit     = "edit"
	configFileCopy     = "copy"
	configFileOK       = "ok"
	configFileMinWidth = 50
	configFileMaxWidth = 72
)

// configFileMessage marks the messages of the configuration file dialog.
// They pass any dialog (background.go): the file is checked after the
// editor exits, and another dialog may be open by then.
type configFileMessage interface {
	configFileMessage()
	tuiapp.Background
}

// configEditReadyMsg reports that the directory of the file exists, so the
// editor can save a file that did not exist.
type configEditReadyMsg struct {
	path string
	err  error
}

// configEditFinishedMsg reports that the editor exited.
type configEditFinishedMsg struct {
	path string
	err  error
}

// configCheckedMsg is the file as kc reads it after the editor exited.
type configCheckedMsg struct {
	path  string
	found bool
	err   error
}

func (configEditReadyMsg) configFileMessage()    {}
func (configEditFinishedMsg) configFileMessage() {}
func (configCheckedMsg) configFileMessage()      {}

// showConfigFile opens the configuration file dialog. It reads nothing
// from disk: what it shows is what kc recorded when it loaded the file.
func (a *App) showConfigFile() tea.Cmd {
	if a.modalManager == nil {
		return nil
	}
	store := a.configStore()
	home, _ := os.UserHomeDir()
	shown := homeRelative(store.Path(), home)
	if shown == "" {
		shown = "~/.kc/config.yaml"
	}
	m := newConfigFileModel(shown, configFileStatus(store.Path() != "", store.Found(), a.cfgLoadErr, a.readOnlyOverride))
	m.onButton = func(id string) tea.Cmd {
		a.hideModalName(configFileModal)
		switch id {
		case configFileEdit:
			return a.editConfigFile()
		case configFileCopy:
			return a.copyText(store.Path(), "the path of the configuration file")
		}
		return nil
	}
	modal := NewModal("Configuration file", m)
	a.modalManager.Register(configFileModal, modal)
	a.configureModalWindow(modal, -1, "", 0, 0)
	a.showModal(configFileModal)
	return nil
}

// configFileStatus says what kc made of the file at start, and what that
// means, one dialog line per entry.
func configFileStatus(known, found bool, le *appconfig.LoadError, override ReadOnlyOverride) []dialog.Text {
	var lines []dialog.Text
	switch {
	case !known:
		lines = append(lines, dialog.Text{Text: "kc found no home directory, so it has no configuration file and runs with the defaults.", Error: true})
	case le != nil:
		lines = append(lines, dialog.Text{Text: "Not loaded at start: " + le.Reason(), Error: true})
		var what string
		switch {
		case len(le.Sections) == 0:
			what = "kc runs with the defaults"
		default:
			what = "kc runs with the defaults for " + strings.Join(le.Sections, ", ")
		}
		if le.ReadOnlyLost() && override != ReadOnlyWriteForced {
			what += ", and every context is read-only"
		}
		lines = append(lines, dialog.Text{Text: what + ". kc does not save settings over this file."})
	case found:
		lines = append(lines, dialog.Text{Text: "Loaded at start."})
	default:
		lines = append(lines, dialog.Text{Text: "Not found at start: kc runs with the defaults. Edit creates the file."})
	}
	if known {
		lines = append(lines, dialog.Text{}, dialog.Text{Text: "kc reads the file only at start: start kc again after a change. F1 lists the settings."})
	}
	return lines
}

// editConfigFile opens the configuration file in the editor. The directory
// is made first, in the background, so the editor can save a new file.
func (a *App) editConfigFile() tea.Cmd {
	path := a.configStore().Path()
	if path == "" {
		return a.ShowToast("No configuration file: kc found no home directory", 5*time.Second)
	}
	return func() tea.Msg {
		return configEditReadyMsg{path: path, err: prepareConfigEdit(path)}
	}
}

// prepareConfigEdit makes the directory of path, as kc does when it saves
// a setting, and refuses a path that is not a file an editor can open.
func prepareConfigEdit(path string) error {
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	return os.MkdirAll(filepath.Dir(path), 0o700)
}

// handleConfigFileMessage runs the steps of an edit of the configuration
// file: the editor, then a check of what it saved.
func (a *App) handleConfigFileMessage(msg configFileMessage) tea.Cmd {
	home, _ := os.UserHomeDir()
	switch msg := msg.(type) {
	case configEditReadyMsg:
		if msg.err != nil {
			return a.ShowToast("Cannot edit the configuration file: "+msg.err.Error(), 5*time.Second)
		}
		cmd, commandStr := localEditCommand(localEditor(os.Getenv), msg.path)
		ctrllog.FromContext(a.ctx).WithName("config").Info("launching editor", "command", commandStr)
		a.logCommandToTerminal(commandStr)
		a.leaveForEditor("config edit exit terminal")
		path := msg.path
		return a.execProcess(cmd, func(err error) tea.Msg {
			return configEditFinishedMsg{path: path, err: err}
		})
	case configEditFinishedMsg:
		if msg.err != nil {
			return a.ShowToast("Edit "+homeRelative(msg.path, home)+" failed: "+msg.err.Error(), 5*time.Second)
		}
		path := msg.path
		return func() tea.Msg {
			store := appconfig.NewStore(path)
			_, err := store.Load()
			return configCheckedMsg{path: path, found: store.Found(), err: err}
		}
	case configCheckedMsg:
		shown := homeRelative(msg.path, home)
		switch {
		case msg.err != nil:
			reason := msg.err.Error()
			if le, ok := errors.AsType[*appconfig.LoadError](msg.err); ok {
				reason = le.Reason()
			}
			return a.ShowToast(shown+" does not load: "+reason, configToastTTL)
		case !msg.found:
			return a.ShowInfo(shown+" was not saved; kc runs with the defaults", configToastTTL)
		default:
			return a.ShowInfo(shown+" loads; kc uses it from the next start", configToastTTL)
		}
	}
	return nil
}

// configFileModel is the configuration file dialog: the path, what kc made
// of the file at start, and Edit, Copy path and OK.
type configFileModel struct {
	path     string
	status   []dialog.Text
	onButton func(id string) tea.Cmd

	form          dialog.Form
	width, height int
	rules         []int
	closed        bool
}

func newConfigFileModel(path string, status []dialog.Text) *configFileModel {
	m := &configFileModel{path: path, status: status, form: dialog.Form{Skin: dialog.Normal()}}
	m.syncItems(configFileMaxWidth)
	m.form.FocusButton(configFileEdit)
	return m
}

func (m *configFileModel) Init() tea.Cmd          { return nil }
func (m *configFileModel) SetDimensions(w, h int) { m.width, m.height = w, h }

// RuleRows implements ModalRules.
func (m *configFileModel) RuleRows() []int { return m.rules }

// HandleModalEscape closes the dialog on a single Esc.
func (m *configFileModel) HandleModalEscape(tea.KeyMsg) (bool, tea.Cmd) {
	return true, m.press(configFileOK)
}

func (m *configFileModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "ctrl+c", "ctrl+g", "f10":
			return m, m.press(configFileOK)
		}
	}
	ev, cmd := m.form.Update(msg)
	if ev.Pressed != "" {
		return m, m.press(ev.Pressed)
	}
	return m, cmd
}

// press runs a button once: a key that arrives before the dialog is gone
// must not start a second editor.
func (m *configFileModel) press(id string) tea.Cmd {
	if m.closed || m.onButton == nil {
		return nil
	}
	m.closed = true
	return m.onButton(id)
}

// syncItems lays the dialog out for a content width of width columns.
func (m *configFileModel) syncItems(width int) {
	inner := max(1, width-2)
	var items []dialog.Item
	for part := range strings.SplitSeq(ansi.Wrap(m.path, inner, "/"), "\n") {
		items = append(items, dialog.Text{Text: part, Bold: true})
	}
	items = append(items, dialog.Text{})
	for _, line := range m.status {
		for part := range strings.SplitSeq(ansi.Wrap(line.Text, inner, ""), "\n") {
			items = append(items, dialog.Text{Text: part, Error: line.Error})
		}
	}
	items = append(items, dialog.Rule{}, dialog.Buttons{
		{ID: configFileEdit, Label: "&Edit", Default: true},
		{ID: configFileCopy, Label: "&Copy path"},
		{ID: configFileOK, Label: "&OK"},
	})
	m.form.Items = items
}

// PreferredSize implements ModalSizer: wide enough for the path and the
// status, between configFileMinWidth and configFileMaxWidth.
func (m *configFileModel) PreferredSize(maxContentWidth, _ int) (width, height int) {
	width = lipgloss.Width(m.path) + 2
	for _, line := range m.status {
		width = max(width, min(lipgloss.Width(line.Text)+2, configFileMaxWidth))
	}
	width = min(max(width, configFileMinWidth), configFileMaxWidth)
	if maxContentWidth > 0 {
		width = min(width, maxContentWidth)
	}
	m.syncItems(width)
	return width, m.form.Height()
}

func (m *configFileModel) View() tea.View {
	width := m.width
	if width <= 0 {
		width, _ = m.PreferredSize(0, 0)
	}
	m.syncItems(width)
	content, cursor, rules := m.form.View(width)
	m.rules = rules
	return viewWithCursor(content, cursor)
}
