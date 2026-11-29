package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/dialog"
	"github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/menubar"
	"github.com/stokaro/kc/tui/modal"
	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/panel/list"
	"github.com/stokaro/kc/tui/shell"
	"github.com/stokaro/kc/tui/toast"
)

// errorTTL is how long an error stays in the toast.
const errorTTL = 4 * time.Second

func main() {
	dir, err := startDir(os.Args[1:])
	if err == nil {
		err = run(context.Background(), dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "files:", err)
		os.Exit(1)
	}
}

// startDir is the directory both panels start in: the argument, or the
// working directory.
func startDir(args []string) (string, error) {
	if len(args) > 1 {
		return "", errors.New("usage: files [directory]")
	}
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("start directory: %w", err)
	}
	return abs, nil
}

// run shows the two panels over dir until F10.
func run(ctx context.Context, dir string) error {
	m, err := newModel(ctx, dir)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m).Run()
	if cerr := m.screen.Close(); err == nil {
		err = cerr
	}
	return err
}

// side is one panel and the directory it shows.
type side struct {
	panel  *panel.Panel
	list   *list.Widget
	folder *folder
}

// model is the program: the screen of tui/app and the two sides.
type model struct {
	ctx    context.Context
	screen *app.Screen
	sides  [2]*side
}

// actionMsg asks for a panel action of the list on s: F3, F7 or F8.
type actionMsg struct {
	side   *side
	action panel.Action
}

// mkdirMsg is the answer of the F7 dialog.
type mkdirMsg struct {
	side   *side
	result dialog.TextInputResult
}

// deleteMsg is the answer of the F8 question.
type deleteMsg struct {
	side *side
	path string
	yes  bool
}

// The names of the dialogs.
const (
	viewDialog   = "view"
	mkdirDialog  = "mkdir"
	deleteDialog = "delete"
)

func newModel(ctx context.Context, dir string) (*model, error) {
	m := &model{ctx: ctx}
	for i := range m.sides {
		s, err := m.newSide(dir)
		if err != nil {
			return nil, err
		}
		m.sides[i] = s
	}
	var bindings keys.Map
	if err := bindings.Bind("F10", func() tea.Cmd { return tea.Quit }); err != nil {
		return nil, fmt.Errorf("bind F10: %w", err)
	}
	if err := bindings.Bind("C-r", func() tea.Cmd { return m.reread() }); err != nil {
		return nil, fmt.Errorf("bind C-r: %w", err)
	}
	m.screen = app.New(ctx, m.sides[0].panel, m.sides[1].panel, app.Options{
		FunctionKeys: m.functionKeys,
		Menus:        m.menus,
		Keys:         &bindings,
		Shell:        &shell.Config{},
	})
	return m, nil
}

// newSide builds a panel with a list over dir.
func (m *model) newSide(dir string) (*side, error) {
	f, err := readFolder(dir)
	if err != nil {
		return nil, err
	}
	s := &side{panel: panel.New(panel.Hooks{}), folder: f}
	s.list = list.New(panel.Deps{
		InvokeAction: func(_ context.Context, action panel.Action) tea.Cmd {
			return func() tea.Msg { return actionMsg{side: s, action: action} }
		},
		Path: func() string { return s.folder.dir },
	}, list.Hooks{})
	s.list.UseFolder(true)
	s.list.SetFolderNavHandler(func(isBack bool, _ string, next panel.Folder) {
		if isBack {
			m.open(s, filepath.Dir(s.folder.dir), filepath.Base(s.folder.dir))
			return
		}
		if f, ok := next.(*folder); ok {
			m.show(s, f, "")
		}
	})
	s.panel.RegisterMode(panel.ModeList, "List", func() panel.Widget { return s.list })
	m.show(s, f, "")
	return s, nil
}

// open reads dir into the panel of s with the cursor on the row id.
func (m *model) open(s *side, dir, id string) tea.Cmd {
	f, err := readFolder(dir)
	if err != nil {
		return toast.Show(err.Error(), errorTTL)
	}
	m.show(s, f, id)
	return nil
}

// show puts f in the panel of s with the cursor on the row id, or on the
// first row.
func (m *model) show(s *side, f *folder, id string) {
	s.folder = f
	s.list.SetFolder(m.ctx, f, f.hasBack())
	if id != "" {
		s.list.SelectByRowID(m.ctx, id)
	}
	s.panel.SetPath(f.dir)
	s.panel.InvalidateRenderCache()
}

// reread reads the directories of both panels again, as after a change,
// and keeps each cursor on its row when it is still there.
func (m *model) reread() tea.Cmd {
	var cmds []tea.Cmd
	for _, s := range m.sides {
		cmds = append(cmds, m.open(s, s.folder.dir, s.list.CurrentSelectionID(m.ctx)))
	}
	return tea.Batch(cmds...)
}

// focused is the side with the keys.
func (m *model) focused() *side {
	p := m.screen.Panel(m.screen.Focus().Panel)
	for _, s := range m.sides {
		if s.panel == p {
			return s
		}
	}
	return m.sides[0]
}

func (m *model) Init() tea.Cmd { return m.screen.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case actionMsg:
		return m, m.action(msg.side, msg.action)
	case closeViewMsg:
		m.screen.Hide(viewDialog)
		return m, nil
	case mkdirMsg:
		return m, m.mkdir(msg)
	case deleteMsg:
		return m, m.delete(msg)
	}
	return m, m.screen.Update(msg)
}

func (m *model) View() tea.View { return m.screen.View() }

// action runs F3, F7 or F8 on the row under the cursor of s.
func (m *model) action(s *side, action panel.Action) tea.Cmd {
	cur := s.list.CurrentItem(m.ctx)
	var e *entry
	if cur != nil {
		switch it := cur.Item.(type) {
		case entry:
			e = &it
		case directory:
			e = &it.entry
		}
	}
	switch action {
	case panel.ActionView:
		if e == nil || e.info.IsDir() {
			return nil
		}
		v, err := newFileView(e.path())
		if err != nil {
			return toast.Show(err.Error(), errorTTL)
		}
		w := modal.NewWindow(e.info.Name(), v, modal.EscOnce)
		w.SetMode(modal.Fullscreen)
		m.screen.Show(viewDialog, w)
		return nil
	case panel.ActionCreate:
		in := dialog.NewTextInput(dialog.TextInputConfig{
			Label: "Enter directory name:",
			Validate: func(name string) error {
				if name == "" || strings.ContainsRune(name, filepath.Separator) {
					return errors.New("a name without " + string(filepath.Separator))
				}
				return nil
			},
			ResultMsg: func(r dialog.TextInputResult) tea.Msg { return mkdirMsg{side: s, result: r} },
		})
		m.screen.ShowWindow(mkdirDialog, modal.NewWindow("Create a new directory", in, modal.EscOnce), 0, 0)
		return in.FocusInput()
	case panel.ActionDelete:
		if e == nil {
			return nil
		}
		path := e.path()
		q := dialog.NewQuestion("Delete "+e.info.Name()+"?", func(yes bool) tea.Cmd {
			return func() tea.Msg { return deleteMsg{side: s, path: path, yes: yes} }
		})
		if e.info.IsDir() {
			q.Notes = []string{"The directory and everything in it go away."}
		}
		w := modal.NewWindow("Delete", q, modal.EscOnce)
		w.SetDanger(true)
		m.screen.ShowWindow(deleteDialog, w, 0, 0)
	}
	return nil
}

// mkdir makes the directory the F7 dialog named and puts the cursor on
// it.
func (m *model) mkdir(msg mkdirMsg) tea.Cmd {
	if msg.result.Close {
		m.screen.Hide(mkdirDialog)
	}
	if !msg.result.Confirm {
		return nil
	}
	dir := msg.side.folder.dir
	if err := os.Mkdir(filepath.Join(dir, msg.result.Value), 0o750); err != nil {
		return toast.Show(err.Error(), errorTTL)
	}
	cmd := m.reread()
	m.show(msg.side, msg.side.folder, msg.result.Value)
	return cmd
}

// delete removes the file or directory of the F8 question after Yes.
func (m *model) delete(msg deleteMsg) tea.Cmd {
	m.screen.Hide(deleteDialog)
	if !msg.yes {
		return nil
	}
	if err := os.RemoveAll(msg.path); err != nil {
		return tea.Batch(toast.Show(err.Error(), errorTTL), m.reread())
	}
	return m.reread()
}

// functionKeys is the function key bar under the panels.
func (m *model) functionKeys(app.Focus) keys.Bar {
	labels := map[int]string{3: "View", 7: "Mkdir", 8: "Delete", 9: "PullDn", 10: "Quit"}
	slots := make([]keys.Slot, 10)
	for i := range slots {
		n := i + 1
		slots[i] = keys.Slot{Key: fmt.Sprintf("%2d", n), Label: labels[n], Enabled: labels[n] != ""}
	}
	return keys.Bar{Slots: slots}
}

// menus are the menus of the F9 menu bar.
func (m *model) menus() []menubar.Menu {
	act := func(action panel.Action) func() tea.Cmd {
		return func() tea.Cmd { return m.action(m.focused(), action) }
	}
	rescan := func() tea.Cmd { return m.reread() }
	return []menubar.Menu{
		{Title: "&Left", Items: []menubar.Item{{Label: "&Rescan", Shortcut: "C-r", Run: rescan}}},
		{Title: "&File", Items: []menubar.Item{
			{Label: "&View", Shortcut: "F3", Run: act(panel.ActionView)},
			{Label: "&Mkdir", Shortcut: "F7", Run: act(panel.ActionCreate)},
			{Label: "&Delete", Shortcut: "F8", Run: act(panel.ActionDelete)},
			menubar.Separator(),
			{Label: "E&xit", Shortcut: "F10", Run: func() tea.Cmd { return tea.Quit }},
		}},
		{Title: "&Right", Items: []menubar.Item{{Label: "&Rescan", Shortcut: "C-r", Run: rescan}}},
	}
}
