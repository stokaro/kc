package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/menubar"
	"github.com/stokaro/kc/tui/modal"
	"github.com/stokaro/kc/tui/panel"
	"github.com/stokaro/kc/tui/shell"
	"github.com/stokaro/kc/tui/toast"
)

// Focus names the panel that has the keys, 0 for the left one and 1 for
// the right one, and its mode.
type Focus struct {
	Panel int
	Mode  panel.Mode
}

// Options configure a Screen. The callbacks run on the UI goroutine, while
// the screen handles a message or draws, and must not block.
type Options struct {
	// FunctionKeys returns the function key bar under the panels for the
	// focused panel. The screen calls it each time it draws the bar. A
	// click on an enabled slot whose key is a number n presses Fn.
	FunctionKeys func(Focus) keys.Bar
	// Menus returns the menus of the F9 menu bar. The screen builds them
	// again each time the bar opens, so enabled states and check marks
	// are current. Without Menus, F9 does nothing.
	Menus func() []menubar.Menu
	// MenuBar keeps the titles of the menus on the top row while no menu
	// is open, as mc's visible menu bar.
	MenuBar bool
	// Keys are the program's key bindings. They win over the screen's own
	// keys: Tab, C-o, C-u, C-s, M-s and F9.
	Keys *keys.Map
	// Shell gives the screen an embedded shell: the shell line under the
	// panels and the full-screen shell behind C-o. nil has no shell.
	Shell *shell.Config
	// ShellBar is the key bar under the full-screen shell. Without slots
	// it shows C-o "Return to panels".
	ShellBar keys.Bar
	// EscTimeout is how long the Esc prefix and a dialog's lone Esc wait
	// for the key after them; zero or less is modal.DefaultEscTimeout.
	EscTimeout time.Duration

	// The options below let a program that does more than the screen does
	// keep its own rules. Each is optional; nil keeps the screen's
	// behavior.

	// Terminal is an embedded shell the program made itself with
	// shell.New, for a logger or settings of its own. It takes the place
	// of the one Shell would make.
	Terminal *shell.Terminal
	// Layout changes the arrangement the screen works out before it sizes
	// the panels, places a window or draws a frame: the rows the program
	// adds under the panels (Layout.Extra), or a menu bar row kept by a
	// rule of the program's own.
	Layout func(Layout) Layout
	// Frame returns what a frame at the panels shows in the layout l, in
	// place of the screen's own panels, shell line, function key bar and
	// menu bar row. The screen draws it with l.Render and the open menu
	// bar over it.
	Frame func(l Layout) Frame
	// Route changes the walk of a key press at the panels: it gets the
	// screen's steps and returns the steps to walk. Steps of the
	// program's own keep the screen's Prefixes, which Esc timeouts end.
	Route func(Route) Route
	// Mouse gets a mouse event at the panels before the screen routes it
	// and reports whether it took the event. The top dialog gets the
	// mouse before Mouse does.
	Mouse func(tea.MouseMsg) (tea.Cmd, bool)
	// Paste gets pasted text at the panels before the screen does and
	// reports whether it took the text.
	Paste func(tea.PasteMsg) (tea.Cmd, bool)
	// UpdatePanel hands msg to panel i, 0 or 1, in place of the screen's
	// call of panel.Panel.Update with the run context: a program whose
	// panels wrap a panel.Panel routes the message through its wrapper.
	UpdatePanel func(i int, msg tea.Msg) tea.Cmd
}

// Screen is the two-panel screen of an mc-style program: the menu bar
// row, two panels side by side, the shell line and the function key bar,
// with the F9 menu bar, the stack of dialogs and the full-screen shell
// over them. It owns the focus and walks each key press through mc's
// order (Route); it routes Background messages past the menu bar and the
// dialogs to their owners. The program handles its own messages in its
// Update and hands the rest to Screen.Update.
//
// A Screen is used on the UI goroutine only.
type Screen struct {
	ctx    context.Context
	opts   Options
	panels [2]*panel.Panel
	focus  int
	width  int
	height int
	// split is the left panel's share of the width in percent.
	split    int
	modals   *modal.Manager
	menu     menubar.Bar
	shell    *shell.Terminal
	full     bool
	prefixes keys.Prefixes
	// own are the screen's keys, looked up after the program's.
	own   keys.Map
	toast toast.Toast
	frame cachedFrame
}

// cachedFrame is the last frame View drew; Update drops it.
type cachedFrame struct {
	view   string
	cursor *tea.Cursor
	valid  bool
}

// New returns a screen of the panels left and right, both non-nil, with
// the left one focused. ctx is the run context: the screen hands it to the
// panels and the shell, and the shell logs to its logger
// (logr.FromContextOrDiscard). Init starts the shell.
func New(ctx context.Context, left, right *panel.Panel, opts Options) *Screen {
	s := &Screen{
		ctx:    ctx,
		opts:   opts,
		panels: [2]*panel.Panel{left, right},
		width:  80,
		height: 24,
		split:  50,
		modals: modal.NewManager(opts.EscTimeout),
	}
	switch {
	case opts.Terminal != nil:
		s.shell = opts.Terminal
	case opts.Shell != nil:
		s.shell = shell.New(ctx, *opts.Shell)
	}
	s.bindOwnKeys()
	return s
}

// bindOwnKeys binds the screen's keys. The names are valid, so Bind
// cannot fail.
func (s *Screen) bindOwnKeys() {
	_ = s.own.Bind("C-o", func() tea.Cmd { return s.ToggleShell() })
	_ = s.own.Bind("C-u", func() tea.Cmd { return s.Swap() })
	_ = s.own.Bind("F9", func() tea.Cmd {
		s.OpenMenu(-1)
		return nil
	})
	search := func() tea.Cmd {
		s.focused().StartQuickSearch(s.ctx)
		return nil
	}
	_ = s.own.Bind("C-s", search)
	_ = s.own.Bind("M-s", search)
}

// Init starts the shell, if the screen has one.
func (s *Screen) Init() tea.Cmd {
	if s.shell == nil {
		return nil
	}
	return s.shell.Init()
}

// Close closes the shell, if the screen has one: its emulator stops
// reading and the shell gets a hangup. Call it when the program ends.
func (s *Screen) Close() error {
	if s.shell == nil {
		return nil
	}
	return s.shell.Close()
}

// Panel returns the left (0) or the right (1) panel.
func (s *Screen) Panel(i int) *panel.Panel { return s.panels[i&1] }

// Focus returns the focused panel and its mode.
func (s *Screen) Focus() Focus {
	return Focus{Panel: s.focus, Mode: s.focused().Mode()}
}

// focused returns the focused panel.
func (s *Screen) focused() *panel.Panel { return s.panels[s.focus] }

// SetFocus gives the keys to panel i, 0 or 1, while it has room on
// screen.
func (s *Screen) SetFocus(i int) {
	if i < 0 || i > 1 || s.panelWidth(i) <= 0 {
		return
	}
	s.focus = i
	s.frame.valid = false
}

// Swap swaps the panels, as C-u does; the focus stays with the panel it
// was on.
func (s *Screen) Swap() tea.Cmd {
	s.panels[0], s.panels[1] = s.panels[1], s.panels[0]
	s.focus = 1 - s.focus
	return s.resizePanels()
}

// SetSplit gives the left panel leftPercent of the width and the right one
// the rest (see Split); 100 or 0 hides a panel, and the focus moves to the
// one left on screen.
func (s *Screen) SetSplit(leftPercent int) tea.Cmd {
	s.split, _ = NormalizePercents(leftPercent, 100-leftPercent)
	if s.panelWidth(s.focus) <= 0 {
		s.focus = 1 - s.focus
	}
	return s.resizePanels()
}

// Size returns the size of the screen as of the last tea.WindowSizeMsg.
func (s *Screen) Size() (width, height int) { return s.width, s.height }

// Split returns the left panel's share of the width in percent, as
// SetSplit left it; the right panel has the rest.
func (s *Screen) Split() int { return s.split }

// Layout returns the arrangement of the screen now, after Options.Layout.
func (s *Screen) Layout() Layout { return s.layout() }

// Relayout gives the panels the size the layout leaves them, after the
// answer of Options.Layout changed in a way the screen did not see, such
// as a row the program added under the panels.
func (s *Screen) Relayout() tea.Cmd {
	s.frame.valid = false
	return s.resizePanels()
}

// Invalidate drops the frame View keeps, after the program changed what
// Options.Frame or a panel draws outside Update.
func (s *Screen) Invalidate() { s.frame.valid = false }

// SetContext replaces the run context the screen hands to the panels, for
// a program whose run context changes after New. The shell keeps the
// logger it was made with.
func (s *Screen) SetContext(ctx context.Context) { s.ctx = ctx }

// Menu returns the F9 menu bar, for a program that opens it on menus of
// its own or asks whether it is open.
func (s *Screen) Menu() *menubar.Bar { return &s.menu }

// Prefixes returns the Esc and C-x prefixes of the panels, for the steps
// of a program's own Route.
func (s *Screen) Prefixes() *keys.Prefixes { return &s.prefixes }

// Modals returns the stack of dialogs, for SetHelp and to look at the
// open dialogs; Show and ShowWindow open one.
func (s *Screen) Modals() *modal.Manager { return s.modals }

// Shell returns the embedded shell, nil without one.
func (s *Screen) Shell() *shell.Terminal { return s.shell }

// ShellFull reports whether the shell covers the screen.
func (s *Screen) ShellFull() bool { return s.full }

// Show opens w under name on top of the dialog stack, drawn as w is set
// up, over the whole screen by default. A window registered under another
// name, or none, is registered first.
func (s *Screen) Show(name string, w *modal.Window) {
	s.menu.Close()
	if s.modals.Window(name) != w {
		s.modals.Register(name, w)
	}
	w.SetDimensions(s.width, s.height)
	s.modals.Show(name)
	s.frame.valid = false
}

// ShowWindow opens w under name as a window over the focused panel, as
// Show does: its content's preferred size (modal.Sizer), or width x height
// cells, frame included, where zero or less takes the room there is. The
// panels go on drawing around it, and a resize fits it again.
func (s *Screen) ShowWindow(name string, w *modal.Window, width, height int) {
	w.SetWindowed(0, 0, "")
	w.SetWindowedBackgroundProvider(s.backdrop)
	w.SetRefit(func() { w.Fit(s.area(), width, height) })
	s.Show(name, w)
	w.Refit()
}

// Hide closes the dialog registered under name, wherever it is on the
// stack, without its OnClose callback.
func (s *Screen) Hide(name string) {
	s.modals.HideName(name)
	s.frame.valid = false
}

// OpenMenu opens the menu bar on the menu used last time, or on menu i
// when i >= 0. It does nothing while the shell covers the screen or
// without Options.Menus.
func (s *Screen) OpenMenu(i int) {
	if s.full || s.opts.Menus == nil {
		return
	}
	s.prefixes.DropEsc()
	if i < 0 {
		s.menu.Open(s.opts.Menus(), s.width)
	} else {
		s.menu.OpenAt(s.opts.Menus(), s.width, i)
	}
	s.frame.valid = false
}

// SetShellFull covers the screen with the shell, or shows the panels
// again, without the rest of what ToggleShell does: it starts no shell,
// keeps the Esc prefix and leaves the panels at their size, which
// Relayout changes. It does nothing without a shell.
func (s *Screen) SetShellFull(full bool) {
	if s.shell == nil {
		return
	}
	s.full = full
	s.shell.SetShowPanels(!full)
	s.frame.valid = false
}

// ToggleShell switches between the panels and the full-screen shell, as
// C-o does. Without a running shell, the full-screen shell starts one.
func (s *Screen) ToggleShell() tea.Cmd {
	if s.shell == nil {
		return nil
	}
	s.full = !s.full
	// An Esc prefix armed at the panels does not carry over.
	s.prefixes.DropEsc()
	s.shell.SetShowPanels(!s.full)
	s.shell.Focus()
	var cmds []tea.Cmd
	if s.full {
		cmds = append(cmds, s.shell.StartNow())
	}
	cmds = append(cmds, s.resizePanels())
	s.frame.valid = false
	return tea.Batch(cmds...)
}

// Update handles a message the program did not handle itself:
//
//   - the shell's lifecycle, a resize, the panels' Esc timeout and the
//     toast, whatever covers the screen;
//   - a Background message, which goes to the widgets of both panels
//     (panel.BackgroundMsg) and to each open dialog;
//   - while a dialog is open, everything else goes to the top dialog;
//   - a key press walks the screen's Route;
//   - a mouse event goes to the menu bar, the shell, the menu bar row, the
//     function key bar or the panel under it;
//   - anything else goes to both panels and the shell.
func (s *Screen) Update(msg tea.Msg) tea.Cmd {
	keep := false
	defer func() {
		if !keep {
			s.frame.valid = false
		}
	}()
	if s.shell != nil {
		if cmd, ev, ok := s.shell.Lifecycle(msg); ok {
			if ev.Exit != nil && s.full {
				// exit in the full-screen shell returns to the panels.
				cmd = tea.Batch(cmd, s.ToggleShell())
			}
			return cmd
		}
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return s.resize(msg.Width, msg.Height)
	case keys.EscTimeoutMsg:
		s.prefixes.Expire(msg)
		return nil
	case toast.ShowMsg:
		cmd, _ := s.toast.Update(msg)
		return cmd
	case toast.TickMsg:
		cmd, hidden := s.toast.Update(msg)
		// A tick that leaves the toast up changes nothing on screen.
		keep = !hidden
		return cmd
	}
	if IsBackground(msg) {
		return s.background(msg)
	}
	if s.modals.IsVisible() {
		return s.dialog(msg)
	}
	switch msg := msg.(type) {
	case modal.EscTimeoutMsg:
		// The Esc timeout of a dialog that closed.
		return nil
	case tea.KeyPressMsg:
		return s.route().Key(msg)
	case tea.KeyMsg:
		return nil
	case tea.MouseMsg:
		return s.mouse(msg)
	case tea.PasteMsg:
		return s.paste(msg)
	}
	var cmds []tea.Cmd
	if !s.full {
		for i := range s.panels {
			cmds = append(cmds, s.updatePanel(i, msg))
		}
	}
	if s.shell != nil {
		cmds = append(cmds, s.shell.Update(msg))
	}
	return tea.Batch(cmds...)
}

// updatePanel hands msg to panel i, through Options.UpdatePanel when the
// program has one.
func (s *Screen) updatePanel(i int, msg tea.Msg) tea.Cmd {
	if s.opts.UpdatePanel != nil {
		return s.opts.UpdatePanel(i, msg)
	}
	cmd, _ := s.panels[i].Update(s.ctx, msg)
	return cmd
}

// background hands a Background message to the widgets of both panels,
// when it is the result of a widget's work, and to each open dialog; each
// takes only its own.
func (s *Screen) background(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	if bg, ok := msg.(panel.BackgroundMsg); ok {
		for _, p := range s.panels {
			cmds = append(cmds, p.DeliverBackground(s.ctx, bg))
		}
	}
	for _, w := range s.modals.Shown() {
		_, cmd := w.Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// dialog hands msg to the top dialog. Messages other than input reach the
// shell too, so its output keeps the shell line under a window current.
func (s *Screen) dialog(msg tea.Msg) tea.Cmd {
	cmd := s.modals.Update(msg)
	s.modals.RefitActive()
	if !isInput(msg) && s.shell != nil {
		cmd = tea.Batch(cmd, s.shell.Update(msg))
	}
	return cmd
}

// isInput reports whether msg is the user's input: a key, pasted text or
// a mouse event. Input under an open dialog is the dialog's alone; the
// shell gets the rest, such as its process output, so the shell line
// under a window stays current.
func isInput(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyMsg, tea.PasteMsg, tea.MouseMsg:
		return true
	}
	return false
}

// resize takes the new size of the terminal.
func (s *Screen) resize(width, height int) tea.Cmd {
	s.width, s.height = max(width, 1), max(height, 1)
	s.menu.SetHeight(s.height)
	var cmds []tea.Cmd
	if s.shell != nil {
		// The full-screen shell leaves the last row to its key bar.
		cmds = append(cmds, s.shell.Update(tea.WindowSizeMsg{Width: s.width, Height: s.height - 1}))
	}
	cmds = append(cmds, s.resizePanels())
	// The dialogs last: a window over a panel fits to the new panels.
	s.modals.Resize(s.width, s.height)
	return tea.Batch(cmds...)
}

// resizePanels gives the panels the size the layout leaves them.
func (s *Screen) resizePanels() tea.Cmd {
	height := s.layout().PanelsHeight()
	left, right := s.widths()
	return tea.Batch(
		s.panels[0].Resize(s.ctx, left, height),
		s.panels[1].Resize(s.ctx, right, height),
	)
}

// layout is the arrangement of the screen now.
func (s *Screen) layout() Layout {
	l := Layout{Width: s.width, Height: s.height, MenuBar: s.opts.MenuBar && s.opts.Menus != nil && !s.full}
	if s.shell != nil && !s.full {
		l.Shell = shell.InlineLines
	}
	if s.opts.Layout != nil {
		l = s.opts.Layout(l)
	}
	return l
}

// widths returns the widths of the left and the right panel.
func (s *Screen) widths() (left, right int) {
	return Split(s.width, s.split, 100-s.split)
}

// panelWidth returns the width of panel i.
func (s *Screen) panelWidth(i int) int {
	left, right := s.widths()
	if i == 0 {
		return left
	}
	return right
}

// area is the part of the screen a window over the focused panel gets.
func (s *Screen) area() modal.Area {
	l := s.layout()
	left, right := s.widths()
	a := modal.Area{Width: s.width, Height: s.height, PanelHeight: l.PanelsHeight(), Top: l.MenuRows() + 1}
	switch {
	case s.focus == 1 && right > 0:
		a.PanelX, a.PanelWidth = left, right
	case s.focus == 0 && left > 0:
		a.PanelWidth = left
	default:
		a.PanelWidth, a.Centered = s.width, true
	}
	return a
}

// route is the walk of a key press: the screen's steps, or the program's
// (Options.Route).
func (s *Screen) route() Route {
	r := s.ownRoute()
	if s.opts.Route != nil {
		r = s.opts.Route(r)
	}
	return r
}

// ownRoute is the screen's walk of a key press.
func (s *Screen) ownRoute() Route {
	return Route{
		Prefixes: &s.prefixes,
		Shell:    s.shellKey,
		Menu:     s.menuKey,
		Held:     s.heldKey,
		Search:   s.searchKey,
		CtrlX:    s.ctrlXKey,
		Line:     s.lineKey,
		Keys:     s.bindingKey,
		Panel:    s.panelKey,
		Type:     s.typeKey,
	}
}

// shellKey gives every key to the full-screen shell but C-o, which returns
// to the panels.
func (s *Screen) shellKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	if !s.full {
		return nil, false
	}
	if press.String() == "ctrl+o" {
		return s.ToggleShell(), true
	}
	return s.shell.Update(press), true
}

// menuKey gives every key to the open menu bar.
func (s *Screen) menuKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	if !s.menu.IsOpen() {
		return nil, false
	}
	return s.menu.HandleKey(press), true
}

// heldKey gives every key to the focused panel while its widget holds
// the keys.
func (s *Screen) heldKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	if !s.focused().KeysHeld() {
		return nil, false
	}
	return s.updatePanel(s.focus, press), true
}

// searchKey gives quick search the keys it uses while it runs.
func (s *Screen) searchKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	p := s.focused()
	if !p.QuickSearchActive() {
		return nil, false
	}
	return nil, p.QuickSearchKey(s.ctx, press)
}

// ctrlXKey runs the program's binding of C-x and press, if any.
func (s *Screen) ctrlXKey(press tea.KeyPressMsg) tea.Cmd {
	if s.opts.Keys == nil {
		return nil
	}
	if run, ok := s.opts.Keys.Lookup(press, keys.CtrlX); ok {
		return run()
	}
	return nil
}

// lineKey gives press to the shell while the shell line holds typed
// text, but for the keys lineKeepsKey keeps. Enter and C-c end the line
// and give the keys back to the panels.
func (s *Screen) lineKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	if s.shell == nil || !s.shell.HasInput() || lineKeepsKey(press) {
		return nil, false
	}
	// An Esc prefix armed on the empty line before a paste ends here.
	s.prefixes.DropEsc()
	cmd := s.shell.Update(press)
	switch press.String() {
	case "enter", "ctrl+c":
		s.shell.ClearTyped()
	}
	return cmd, true
}

// lineKeepsKey reports whether the panels keep a key while the shell line
// holds typed text: the function keys, C-o, and Up, Down, PgUp and PgDn,
// which move the panel's cursor as in mc.
func lineKeepsKey(press tea.KeyPressMsg) bool {
	if k := press.Key(); k.Code >= tea.KeyF1 && k.Code <= tea.KeyF63 {
		return true
	}
	switch press.String() {
	case "ctrl+o", "up", "down", "pgup", "pgdown":
		return true
	}
	return false
}

// bindingKey runs the program's binding of press, else the screen's, and
// handles Tab, Esc and C-x. A key after Esc without a Meta binding does
// what it does without the prefix.
func (s *Screen) bindingKey(press tea.KeyPressMsg, esc bool) (tea.Cmd, bool) {
	maps := []*keys.Map{s.opts.Keys, &s.own}
	after := []keys.Prefix{keys.NoPrefix}
	if esc {
		after = []keys.Prefix{keys.Esc, keys.NoPrefix}
	}
	for _, prefix := range after {
		for _, m := range maps {
			if m == nil {
				continue
			}
			if run, ok := m.Lookup(press, prefix); ok {
				return run(), true
			}
		}
	}
	switch press.String() {
	case "tab":
		s.SetFocus(1 - s.focus)
		return nil, true
	case "esc":
		timeout := s.opts.EscTimeout
		if timeout <= 0 {
			timeout = modal.DefaultEscTimeout
		}
		return s.prefixes.ArmEsc(timeout), true
	case "ctrl+x":
		s.prefixes.ArmCtrlX()
		return nil, true
	}
	return nil, false
}

// panelKey gives press to the focused panel. With a shell, a key that
// types text goes on to the shell line instead.
func (s *Screen) panelKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	if s.shell != nil && typesText(press) {
		return nil, false
	}
	return s.updatePanel(s.focus, press), true
}

// typesText reports whether press types text on the shell line: a
// printable key, but for +, - and *, which mark rows in the list as in mc.
func typesText(press tea.KeyPressMsg) bool {
	switch press.Text {
	case "", "+", "-", "*":
		return false
	}
	return true
}

// typeKey starts typing on the shell line.
func (s *Screen) typeKey(press tea.KeyPressMsg) tea.Cmd {
	if s.shell == nil {
		return nil
	}
	return s.shell.Update(press)
}

// mouse routes a mouse event: Options.Mouse sees it first; the open menu
// bar takes every event, the full-screen shell every event above its key
// bar; a press on a title of the menu bar row opens that menu, a click on
// the function key bar presses the key of the slot, and the panel under
// the pointer gets the focus and the event.
func (s *Screen) mouse(msg tea.MouseMsg) tea.Cmd {
	if s.opts.Mouse != nil {
		if cmd, ok := s.opts.Mouse(msg); ok {
			return cmd
		}
	}
	if s.menu.IsOpen() {
		return s.menu.HandleMouse(msg)
	}
	m := msg.Mouse()
	release := false
	if r, ok := msg.(tea.MouseReleaseMsg); ok && r.Mouse().Button == tea.MouseLeft {
		release = true
	}
	if s.full {
		if m.Y < s.height-1 {
			return s.shell.Update(msg)
		}
		if release {
			return s.ToggleShell()
		}
		return nil
	}
	l := s.layout()
	switch {
	case l.MenuBar && m.Y == 0:
		if i := MenuClick(s.opts.Menus(), msg); i >= 0 {
			s.OpenMenu(i)
		}
		return nil
	case m.Y == s.height-1:
		if release {
			return s.clickKey(m.X)
		}
		return nil
	}
	y := m.Y - l.MenuRows()
	if y < 0 || y >= l.PanelsHeight() {
		return nil
	}
	return s.panelMouse(msg, y)
}

// panelMouse gives a wheel turn or a click on row y of the panels to the
// panel under the pointer, which gets the focus.
func (s *Screen) panelMouse(msg tea.MouseMsg, y int) tea.Cmd {
	left, right := s.widths()
	idx := 0
	if left <= 0 || right > 0 && msg.Mouse().X >= left {
		idx = 1
	}
	var pm panel.MouseMsg
	switch mm := msg.(type) {
	case tea.MouseWheelMsg:
		switch mm.Button {
		case tea.MouseWheelUp:
			pm = panel.MouseMsg{Intent: panel.MouseIntentWheel, DeltaY: -1}
		case tea.MouseWheelDown:
			pm = panel.MouseMsg{Intent: panel.MouseIntentWheel, DeltaY: 1}
		default:
			return nil
		}
	case tea.MouseClickMsg:
		// Row 0 is the first row under the top border.
		pm = panel.MouseMsg{Intent: panel.MouseIntentClick, Row: max(y-1, 0), Button: mm.Button}
	default:
		return nil
	}
	s.SetFocus(idx)
	return s.updatePanel(idx, pm)
}

// clickKey presses the function key of the slot under column x of the
// function key bar. A toast in the bar's place takes no clicks.
func (s *Screen) clickKey(x int) tea.Cmd {
	if s.toast.Visible() {
		return nil
	}
	bar := s.functionBar()
	i := bar.At(s.width, x)
	if i < 0 || i >= len(bar.Slots) || !bar.Slots[i].Enabled {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(bar.Slots[i].Key))
	if err != nil || n < 1 || n > 24 {
		return nil
	}
	return s.route().Key(tea.KeyPressMsg{Code: tea.KeyF1 + rune(n-1)})
}

// paste gives pasted text to Options.Paste, else to a widget that holds
// the keys, else to the shell.
func (s *Screen) paste(msg tea.PasteMsg) tea.Cmd {
	if s.opts.Paste != nil {
		if cmd, ok := s.opts.Paste(msg); ok {
			return cmd
		}
	}
	if s.focused().KeysHeld() {
		return s.updatePanel(s.focus, msg)
	}
	if s.shell != nil {
		return s.shell.Update(msg)
	}
	return nil
}

// functionBar is the program's function key bar for the focus.
func (s *Screen) functionBar() keys.Bar {
	if s.opts.FunctionKeys == nil {
		return keys.Bar{}
	}
	return s.opts.FunctionKeys(s.Focus())
}

// View draws the screen.
func (s *Screen) View() tea.View {
	if !s.frame.valid {
		s.frame.view, s.frame.cursor = s.render()
		s.frame.valid = true
	}
	v := tea.NewView(s.frame.view)
	if c := s.frame.cursor; c != nil {
		cursor := *c
		v.Cursor = &cursor
	}
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// render draws a frame: the full-screen shell, the top dialog, or the
// panels with the open menu bar over them.
func (s *Screen) render() (string, *tea.Cursor) {
	if s.full {
		bar := s.opts.ShellBar
		if len(bar.Slots) == 0 {
			bar = keys.Bar{Slots: []keys.Slot{{Key: " C-o", Label: "Return to panels", Enabled: true}}}
		}
		return FullScreen(s.shell.View(), bar.Render(s.width), s.height)
	}
	if s.modals.IsVisible() {
		v := s.modals.View()
		return v.Content, v.Cursor
	}
	view, cursor := s.panelsView()
	if s.menu.IsOpen() {
		// The menu bar has the keys; no cursor blinks under it.
		return OverlayMenu(&s.menu, view, s.width, s.height), nil
	}
	return view, cursor
}

// backdrop is what a window draws around itself: the panels as they are
// now, on every frame.
func (s *Screen) backdrop() string {
	view, _ := s.panelsView()
	return view
}

// panelsView draws the menu bar row, the panels, the shell line and the
// function key bar, or the toast in its place; with Options.Frame, the
// program's frame.
func (s *Screen) panelsView() (string, *tea.Cursor) {
	l := s.layout()
	if s.opts.Frame != nil {
		return l.Render(s.opts.Frame(l))
	}
	height := l.DrawHeight()
	left, right := s.widths()
	var f Frame
	if l.MenuBar {
		f.Menu = menubar.RenderTitles(s.opts.Menus(), s.width)
	}
	for i, width := range []int{left, right} {
		if width <= 0 {
			continue
		}
		p := s.panels[i]
		focused := i == s.focus
		view := p.Render(s.ctx, width, height, focused)
		if i == 0 {
			f.Left = view
		} else {
			f.Right = view
		}
		if focused && p.KeysHeld() {
			f.PanelCursor = p.Cursor(s.ctx)
			if i == 1 {
				f.PanelX = left
			}
		}
	}
	if l.Shell > 0 {
		v := s.shell.View()
		f.Shell = v.Content
		if !s.focused().KeysHeld() {
			f.ShellCursor = v.Cursor
		}
	}
	if s.toast.Visible() {
		f.Keys = s.toast.View(s.width)
	} else {
		bar := s.functionBar()
		bar.Prefix = s.prefixes.Marker()
		f.Keys = bar.Render(s.width)
	}
	return l.Render(f)
}
