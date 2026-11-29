package modal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	tuikeys "github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/overlay"
	uistyles "github.com/stokaro/kc/tui/styles"
)

// Window is one dialog: its content in a frame with the title on the top
// border, and a key bar on the last row of the screen. A Window is drawn
// over the whole screen (Stacked, Fullscreen) or, after SetWindowed, as a
// window with a shadow over the screen behind it.
//
// The methods run on the UI goroutine. A Window holds its Esc prefix, so
// it must not be copied once it is in use.
type Window struct {
	title   string
	content tea.Model
	width   int
	height  int
	visible bool
	onClose func() tea.Cmd
	esc     EscPolicy
	// prefix holds a lone Esc that waits for the key after it, with the
	// number its timeout carries (see EscTimeoutMsg).
	prefix tuikeys.Prefixes
	// Windowed overlay support
	windowed       bool
	danger         bool // red: the dialog confirms a change that cannot be undone
	winWidth       int
	winHeight      int
	background     string        // full-screen base to overlay on when windowed
	backgroundFunc func() string // dynamic background provider
	windowOffsetX  int
	windowOffsetY  int
	windowHasPos   bool
	// refit sizes and places the window again for its content and the
	// current screen, as opening the dialog would. The program sets it
	// with SetRefit; a content change (Manager.RefitActive) and a
	// terminal resize (Manager.Resize) run it; nil for a window drawn
	// over the whole screen.
	refit          func()
	contentOffsetX int
	contentOffsetY int
	// drawn is where the last View put the window, frame included; zero
	// when the window is not windowed.
	drawn          Rect
	footerHotspots []footerHotspot
	footerCursor   *tea.Cursor
	mode           Mode
	escTimeout     time.Duration
	// name and manager are set by Manager.Register; F1 asks the manager
	// for the help of this dialog.
	name    string
	manager *Manager
}

// EscTimeoutMsg ends the lone Esc of a window when no key followed it
// within the Esc timeout. It carries the window and the number of the Esc
// that armed it, so the timeout of an earlier Esc, or of another window,
// leaves a newer Esc alone. The program hands it to the dialogs with
// Manager.Update. It is a type of its own, apart from keys.EscTimeoutMsg,
// so that the program can route the timeout of its panels' Esc prefix past
// the dialogs and this one to them.
type EscTimeoutMsg struct{ esc tuikeys.EscTimeoutMsg }

// EscapeHandler is content that sees each Esc before the window does, as
// a viewer that ends its search on Esc. When it reports the key handled,
// the window leaves its Esc state alone.
type EscapeHandler interface {
	HandleModalEscape(tea.KeyMsg) (handled bool, cmd tea.Cmd)
}

// Mode selects how a window that is not windowed is drawn.
type Mode int

const (
	// Stacked draws the gray dialog frame over the whole screen.
	Stacked Mode = iota
	// Fullscreen draws the blue frame of mc's viewer over the whole
	// screen, without side and bottom borders.
	Fullscreen
)

// FooterHints is content that puts keys in the window's key bar, next to
// "Esc Close".
type FooterHints interface {
	// FooterHints returns the keys and their labels for the key bar.
	FooterHints() []Hint
}

// FooterStatus is content that appends a status, such as a search input,
// to the key bar.
type FooterStatus interface {
	FooterStatus(width int) string
}

// FooterCursor is content that shows the terminal cursor in its footer
// status.
type FooterCursor interface {
	FooterCursor(width int) *tea.Cursor
}

// Rules is content with separator rules across its whole width. A
// windowed Window joins them to the frame with tees (├───┤), as mc does.
type Rules interface {
	// RuleRows are the content rows of the rules in the last View.
	RuleRows() []int
}

// joinContentRules joins the rules of content, when it reports any, to
// the frame box.
func joinContentRules(content tea.Model, box string) string {
	if rules, ok := content.(Rules); ok {
		return joinRules(box, rules.RuleRows())
	}
	return box
}

// joinRules replaces the side borders of the given content rows of box
// (the frame without its top line) with tees.
func joinRules(box string, rows []int) string {
	if len(rows) == 0 {
		return box
	}
	lines := strings.Split(box, "\n")
	for _, r := range rows {
		// The last line is the bottom border.
		if r < 0 || r >= len(lines)-1 {
			continue
		}
		l := lines[r]
		first, last := strings.Index(l, "│"), strings.LastIndex(l, "│")
		if first < 0 || first == last {
			continue
		}
		lines[r] = l[:first] + "├" + l[first+len("│"):last] + "┤" + l[last+len("│"):]
	}
	return strings.Join(lines, "\n")
}

// Hint is one key in a window's key bar: the key ("F2", "Enter", "M-c"),
// its label, and whether it does something now. Keys F1 to F10 put the
// bar in mc's layout of ten numbered slots.
type Hint struct {
	Key     string
	Label   string
	Enabled bool
}

// Init initializes the content.
func (m *Window) Init() tea.Cmd {
	return m.content.Init()
}

// NewWindow returns a hidden window with content under title, drawn
// Stacked, with the Esc policy esc and DefaultEscTimeout.
func NewWindow(title string, content tea.Model, esc EscPolicy) *Window {
	return &Window{
		title:      title,
		content:    content,
		visible:    false,
		esc:        esc,
		mode:       Stacked,
		escTimeout: DefaultEscTimeout,
	}
}

// SetContent replaces the content model inside the window.
func (m *Window) SetContent(content tea.Model) { m.content = content }

// Content returns the content model.
func (m *Window) Content() tea.Model { return m.content }

// Title returns the title on the frame.
func (m *Window) Title() string { return m.title }

// SetTitle changes the title on the frame.
func (m *Window) SetTitle(title string) { m.title = title }

// Name returns the name the window is registered under, "" before
// Manager.Register.
func (m *Window) Name() string { return m.name }

// Show shows the window.
func (m *Window) Show() {
	m.visible = true
}

// Hide hides the window. It does not run the OnClose callback.
func (m *Window) Hide() {
	m.visible = false
}

// Close hides the window and returns the command of its OnClose callback,
// as Esc does: nil when it has none.
func (m *Window) Close() tea.Cmd {
	m.Hide()
	if m.onClose == nil {
		return nil
	}
	return m.onClose()
}

// IsVisible returns true if the window is visible.
func (m *Window) IsVisible() bool {
	return m.visible
}

// SetDimensions sets the size of the screen the window is drawn on.
func (m *Window) SetDimensions(width, height int) {
	m.width = width
	m.height = height
}

// SetOnClose sets the callback that runs when the window closes itself
// (Esc) or Close closes it.
func (m *Window) SetOnClose(callback func() tea.Cmd) {
	m.onClose = callback
}

// SetEsc sets what a lone Esc does.
func (m *Window) SetEsc(esc EscPolicy) { m.esc = esc }

// SetEscTimeout sets how long a lone Esc waits for the key after it; zero
// or less is DefaultEscTimeout.
func (m *Window) SetEscTimeout(timeout time.Duration) {
	if timeout <= 0 {
		timeout = DefaultEscTimeout
	}
	m.escTimeout = timeout
}

// SetWindowed configures the window to render as a centered window of the
// given size over the provided background (full-screen base). If bg is
// empty, the window is centered over a blank backdrop.
func (m *Window) SetWindowed(winW, winH int, bg string) {
	m.windowed = true
	m.winWidth, m.winHeight = winW, winH
	m.background = bg
	m.contentOffsetX = 0
	m.contentOffsetY = 0
	m.windowHasPos = false
}

// SetWindowedBackgroundProvider sets a function to produce the background
// view dynamically each render (e.g., for live preview under dialogs).
func (m *Window) SetWindowedBackgroundProvider(f func() string) { m.backgroundFunc = f }

// SetWindowOffset positions the window relative to the main view's origin.
// Only applies when windowed=true.
func (m *Window) SetWindowOffset(offsetX, offsetY int) {
	m.windowOffsetX = offsetX
	m.windowOffsetY = offsetY
	m.windowHasPos = true
}

// Rect is the position and size of a window on the screen.
type Rect struct {
	X, Y          int
	Width, Height int
}

// WindowPosition returns the configured window offset and size when windowed.
func (m *Window) WindowPosition() (Rect, bool) {
	if !m.windowed {
		return Rect{}, false
	}
	return Rect{X: m.windowOffsetX, Y: m.windowOffsetY, Width: m.winWidth, Height: m.winHeight}, true
}

// Drawn returns where the last View put the window, frame included; zero
// when the window is not windowed.
func (m *Window) Drawn() Rect { return m.drawn }

// SetDanger draws the dialog in red, for confirming a change that cannot
// be undone.
func (m *Window) SetDanger(on bool) { m.danger = on }

// Danger reports whether the dialog is drawn in red.
func (m *Window) Danger() bool { return m.danger }

// SetMode configures the presentation style.
func (m *Window) SetMode(mode Mode) { m.mode = mode }

// SetRefit sets what sizes and places the window again for its content
// and the current screen, as opening the dialog would; Fit is the usual
// body. Manager.RefitActive runs it when the content asks (Refitter), and
// Manager.Resize on a terminal resize.
func (m *Window) SetRefit(refit func()) { m.refit = refit }

// Refit runs the function SetRefit set, if any.
func (m *Window) Refit() {
	if m.refit != nil {
		m.refit()
	}
}

// escAltKey turns a plain character typed after Esc into the matching Meta
// key: "a" becomes "alt+a". Keys with modifiers other than Shift, and keys
// that are not a single character, are left alone.
func escAltKey(msg tea.KeyMsg) (tea.KeyPressMsg, bool) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return tea.KeyPressMsg{}, false
	}
	key := press.Key()
	if key.Mod&^tea.ModShift != 0 {
		return tea.KeyPressMsg{}, false
	}
	runes := []rune(key.Text)
	if len(runes) != 1 || !unicode.IsPrint(runes[0]) || unicode.IsSpace(runes[0]) {
		return tea.KeyPressMsg{}, false
	}
	return tea.KeyPressMsg(tea.Key{Code: runes[0], Mod: tea.ModAlt}), true
}

// escPending reports whether a lone Esc waits for the key after it.
func (m *Window) escPending() bool {
	return m.prefix.Pending() == tuikeys.Esc
}

// armEsc starts waiting for the key after a lone Esc and returns the
// command that delivers its EscTimeoutMsg.
func (m *Window) armEsc() tea.Cmd {
	tick := m.prefix.ArmEsc(m.escTimeout)
	return func() tea.Msg {
		msg, _ := tick().(tuikeys.EscTimeoutMsg)
		return EscTimeoutMsg{esc: msg}
	}
}

// Update handles messages and updates the window state
//
//nolint:gocognit,gocyclo // the window key and mouse switch, one case per message type; splitting it is a larger refactor than the lint baseline (#128)
func (m *Window) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.visible {
		return m, nil
	}

	var cmds []tea.Cmd
	var rerouted tea.Msg

	// Handle window-specific keys
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			if handler, ok := m.content.(EscapeHandler); ok {
				if handled, hcmd := handler.HandleModalEscape(msg); handled {
					if hcmd != nil {
						cmds = append(cmds, hcmd)
					}
					return m, tea.Batch(cmds...)
				}
			}
			// Double-ESC always closes, whatever the policy.
			if m.escPending() {
				m.prefix.Next()
				cmds = append(cmds, m.Close())
				return m, tea.Batch(cmds...)
			}
			// Single ESC: close immediately only when enabled
			if m.esc == EscOnce {
				cmds = append(cmds, m.Close())
				return m, tea.Batch(cmds...)
			}
			// Otherwise arm ESC sequence to allow ESC ESC close
			return m, m.armEsc()
		case "1", "2", "3", "4", "5", "6", "7", "8", "9", "0":
			if m.escPending() {
				m.prefix.Next()
				if fk, ok := tuikeys.DigitFunctionKey(msg.String()); ok {
					rerouted = tea.KeyPressMsg(tea.Key{Code: fk})
					break
				}
				// Unhandled number: cancel esc sequence
				return m, nil
			}
		default:
			// M-<digit> is the F-key, as Esc <digit> is: tmux before 3.5
			// joins a fast Esc and digit into one Meta key (ADR 0381).
			if press, ok := msg.(tea.KeyPressMsg); ok {
				if d, ok := tuikeys.MetaDigit(press); ok {
					fk, _ := tuikeys.DigitFunctionKey(d)
					m.prefix.Next()
					rerouted = tea.KeyPressMsg(tea.Key{Code: fk})
					break
				}
			}
			// Esc <char> is the fallback for M-<char> (Esc c copies the
			// command, Esc a the output), as on the panels.
			if m.escPending() {
				m.prefix.Next()
				if alt, ok := escAltKey(msg); ok {
					rerouted = alt
				}
			}
		}
	case tea.MouseMsg:
		if m.wheelOutsideWindow(msg) {
			return m, nil
		}
		if model, cmd, handled := m.handleFooterMouse(msg); handled {
			return model, cmd
		}
	case EscTimeoutMsg:
		// Only the timeout of the Esc that waits now ends it: after Esc,
		// a key and Esc again, the first timeout comes a moment after the
		// second Esc and used to close the viewer at once.
		if m.prefix.Expire(msg.esc) {
			// Timeout expired without second ESC.
			if m.esc == EscTimeout {
				return m, m.Close()
			}
			// EscTwice waits for an explicit action; EscOnce closed on
			// the Esc already.
			return m, nil
		}
	}

	// Update the content
	updateMsg := msg
	if rerouted != nil {
		updateMsg = rerouted
	}
	if mm, ok := msg.(tea.MouseMsg); ok {
		updateMsg = shiftMouseMsg(mm, m.contentOffsetX, m.contentOffsetY)
	}
	if key, ok := updateMsg.(tea.KeyMsg); ok && key.String() == "f1" {
		if m.hasHelp() && m.manager.openHelp != nil {
			return m, tea.Batch(append(cmds, m.manager.openHelp(m.name))...)
		}
	}
	model, cmd := m.content.Update(updateMsg)
	m.content = model
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// hasHelp reports whether F1 opens help over this dialog: the manager's
// help knows its name. The help window itself has none.
func (m *Window) hasHelp() bool {
	return m.manager != nil && m.manager.hasHelp != nil && m.manager.hasHelp(m.name)
}

// titleGrowth returns how much wider a window of width winW gets so that
// its title fits: the title, its padding, a line glyph on each side and the
// corners. It grows up to the screen width less the dialog padding; a title
// that still does not fit is cut (fitFrameTitle).
func titleGrowth(title string, winW, screenW int) int {
	need := lipgloss.Width(title) + 6
	if need <= winW {
		return 0
	}
	return max(0, min(need, screenW-2*PadX)-winW)
}

// fitFrameTitle cuts title with "…" so that, with its padding and a line
// glyph on each side, it fits a top border of available columns.
func fitFrameTitle(title string, available int) string {
	room := available - 4
	if room < 1 {
		return ""
	}
	return ansi.Truncate(title, room, "…")
}

// View renders the window and optionally returns a cursor when the
// content exposes one (e.g., viewer search input).
//
//nolint:gocognit,gocyclo,nestif // renders the window modes (windowed, fullscreen, danger) in one pass; splitting it is a larger refactor than the lint baseline (#128)
func (m *Window) View() tea.View {
	if !m.visible {
		return tea.NewView("")
	}
	m.footerHotspots = m.footerHotspots[:0]
	m.footerCursor = nil
	var contentCur *tea.Cursor
	var inner string
	// Fullscreen window styled like panel
	// Reserve 1 line for overlay header and 1 terminal line for the function key bar outside the frame.
	// The framed box below has total height (m.height-2); its interior height is (m.height-2) - bottom border (1) = m.height-3.
	contentW := max(1, m.width-2)
	contentH := max(1, m.height-3)
	fullscreen := m.mode == Fullscreen
	if fullscreen {
		contentW = m.width
		// Viewers do not draw a bottom border; give them one extra row of
		// interior height so content reaches the footer line.
		contentH = max(1, m.height-2)
	}
	m.contentOffsetX = 0
	m.contentOffsetY = 0
	m.drawn = Rect{}

	if m.windowed {
		// Render background (use provided base or blank)
		base := m.background
		if m.backgroundFunc != nil {
			if s := m.backgroundFunc(); s != "" {
				base = s
			}
		}
		if base == "" {
			base = lipgloss.NewStyle().Width(m.width).Height(m.height).Render("")
		}

		// Compute inner dimensions and render content
		bgWidth, bgHeight := lipgloss.Size(base)
		if bgWidth == 0 {
			bgWidth = m.width
		}
		if bgHeight == 0 {
			bgHeight = m.height
		}
		availableHeight := max(0, bgHeight-1) // leave room for footer outside
		winW := min(m.winWidth, bgWidth)
		if winW <= 0 {
			winW = bgWidth
		}
		grow := titleGrowth(m.title, winW, bgWidth)
		winW += grow
		winH := max(1, min(m.winHeight, max(1, availableHeight)))
		innerW := max(1, winW-2)
		innerH := max(1, winH-2)
		windowOffsetX := 0
		if bgWidth > winW {
			windowOffsetX = (bgWidth - winW) / 2
		}
		windowOffsetY := 0
		if availableHeight > winH {
			windowOffsetY = (availableHeight - winH) / 2
		}
		if m.windowHasPos {
			// A window widened for its title keeps its center.
			windowOffsetX = m.windowOffsetX - grow/2
			windowOffsetY = m.windowOffsetY
		}
		// Like mc, the frame sits inside a padded window that casts a
		// shadow; drop the padding when the screen is too small for it.
		padX, padY := PadX, PadY
		if winW+2*padX > bgWidth {
			padX = 0
		}
		if winH+2*padY > availableHeight {
			padY = 0
		}
		windowOffsetX = clampInt(windowOffsetX, padX, max(padX, bgWidth-winW-padX))
		windowOffsetY = clampInt(windowOffsetY, padY, max(padY, availableHeight-winH-padY))
		m.contentOffsetX = windowOffsetX + 1
		m.contentOffsetY = windowOffsetY + 1
		m.drawn = Rect{X: windowOffsetX, Y: windowOffsetY, Width: winW, Height: winH}
		if setter, ok := m.content.(interface{ SetDimensions(int, int) }); ok {
			setter.SetDimensions(innerW, innerH)
		}
		inner, contentCur = renderModelView(m.content)

		frameBg := lipgloss.Color(uistyles.ColorModalBg)
		frameFg := lipgloss.Color(uistyles.ColorModalFg)
		titleFg := lipgloss.Color(uistyles.ColorModalTitle)
		if m.danger {
			frameBg = lipgloss.Color(uistyles.ColorDangerBg)
			frameFg = lipgloss.Color(uistyles.ColorDangerFg)
			titleFg = frameFg
		}
		boxStyle := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(frameFg).
			BorderBackground(frameBg).
			Background(frameBg).
			Width(winW).
			Height(winH)

		labelStyle := lipgloss.NewStyle().
			Foreground(titleFg).
			Bold(m.danger).
			Background(frameBg).
			Padding(0, 1)
		border := boxStyle.GetBorderStyle()
		topBorderStyler := lipgloss.NewStyle().
			Foreground(boxStyle.GetBorderTopForeground()).
			Background(boxStyle.GetBorderTopBackground()).
			Render
		// In windowed settings dialogs we keep corners; viewers don't use windowed mode.
		topLeft := topBorderStyler(border.TopLeft)
		topRight := topBorderStyler(border.TopRight)
		available := winW - lipgloss.Width(topLeft+topRight)
		label := labelStyle.Render(fitFrameTitle(m.title, available))
		lw := lipgloss.Width(label)
		var top string
		if lw >= available {
			gap := strings.Repeat(border.Top, max(0, available-lw))
			top = topLeft + label + topBorderStyler(gap) + topRight
		} else {
			total := available - lw
			left := total / 2
			right := total - left
			top = topLeft + topBorderStyler(strings.Repeat(border.Top, left)) + label + topBorderStyler(strings.Repeat(border.Top, right)) + topRight
		}
		// Render inner content using the dialog palette.
		inner = lipgloss.NewStyle().
			Background(frameBg).
			Foreground(frameFg).
			Width(innerW).
			Height(innerH).
			Render(inner)

		winBottom := boxStyle.
			BorderTop(false).
			Width(winW).
			Height(winH - 1).
			Render(inner)
		winBottom = joinContentRules(m.content, winBottom)
		winFrame := Pad(top+"\n"+winBottom, winW, padX, padY, frameBg)

		// Compose window over background (centered)
		composed := overlay.Composite(
			winFrame,
			base,
			overlay.Left, overlay.Top,
			windowOffsetX-padX, windowOffsetY-padY,
		)
		if padX > 0 || padY > 0 {
			composed = CastShadow(composed, base, windowOffsetX-padX, windowOffsetY-padY, winW+2*padX, winH+2*padY)
		}
		bgLines := strings.Split(composed, "\n")
		// Footer line
		footer := m.buildFooter(false)
		if m.height > 0 {
			if len(bgLines) < m.height {
				for len(bgLines) < m.height {
					bgLines = append(bgLines, "")
				}
			}
			bgLines[m.height-1] = uistyles.FunctionKeyBarStyle.Width(m.width).Render(footer)
		}
		composed = strings.Join(bgLines, "\n")
		// Return composed screen without forcing a global background color so
		// the 2-line terminal retains its original styling.
		cursor := m.contentCursorForView(contentCur)
		if cursor == nil {
			cursor = m.footerCursorForView()
		}
		return viewWithCursor(
			lipgloss.NewStyle().
				Width(m.width).
				Height(m.height).
				Render(composed),
			cursor,
		)
	}
	if setter, ok := m.content.(interface{ SetDimensions(int, int) }); ok {
		setter.SetDimensions(contentW, contentH)
	}
	inner, contentCur = renderModelView(m.content)
	// Build frame with overlay title (match focused panel style)
	modalBg := lipgloss.Color(uistyles.ColorModalBg)
	modalFg := lipgloss.Color(uistyles.ColorModalFg)
	if fullscreen {
		modalBg = lipgloss.Blue
		modalFg = lipgloss.White
	}
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(modalFg).
		BorderBackground(modalBg).
		Background(modalBg)

	labelStyle := lipgloss.NewStyle().
		Foreground(modalFg).
		Background(lipgloss.Color(uistyles.ColorModalSelBg)).
		Padding(0, 1)
	if fullscreen {
		labelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Black).
			Background(lipgloss.Color(uistyles.ColorModalBg)).
			Padding(0, 1)
	}
	border := boxStyle.GetBorderStyle()
	topBorderStyler := lipgloss.NewStyle().
		Foreground(boxStyle.GetBorderTopForeground()).
		Background(boxStyle.GetBorderTopBackground()).
		Render

	// For viewers, do not show corner glyphs; use '-' for the entire top line.
	// For viewers, use the horizontal border rune for the entire top line,
	// including the ends, instead of corner glyphs.
	topRune := border.Top
	tl := border.TopLeft
	tr := border.TopRight
	if fullscreen {
		tl, tr = topRune, topRune
	}
	topLeft := topBorderStyler(tl)
	topRight := topBorderStyler(tr)
	available := m.width - lipgloss.Width(topLeft+topRight)
	label := labelStyle.Render(fitFrameTitle(m.title, available))
	title := centeredOnRule(label, available, topBorderStyler, string(topRune))
	if fullscreen {
		title = m.fullscreenTitle(labelStyle, available, topBorderStyler, string(topRune))
	}
	top := topLeft + title + topRight

	// Box content under header (no footer inside the frame)
	bottomSty := boxStyle.
		BorderTop(false).
		Width(m.width).
		// Reserve one terminal line for the footer outside the frame
		Height(m.height - 2)
	if fullscreen {
		// Remove vertical borders and bottom border for viewers.
		bottomSty = bottomSty.BorderLeft(false).BorderRight(false).BorderBottom(false)
	}
	bottom := bottomSty.Render(inner)
	if fullscreen {
		m.contentOffsetX = 0
	} else {
		m.contentOffsetX = 1
	}
	m.contentOffsetY = 1

	// Replace bottom corners to T junction at the top border of bottom
	lines := strings.Split(bottom, "\n")
	frame := top + "\n" + strings.Join(lines, "\n")
	// Function key bar outside the frame
	footer := m.buildFooter(true)
	footerLine := uistyles.FunctionKeyBarStyle.Width(m.width).Render(footer)
	cursor := m.contentCursorForView(contentCur)
	if cursor == nil {
		cursor = m.footerCursorForView()
	}
	return viewWithCursor(lipgloss.JoinVertical(lipgloss.Left, frame, footerLine), cursor)
}

func renderModelView(model tea.Model) (string, *tea.Cursor) {
	if model == nil {
		return "", nil
	}
	view := model.View()
	return view.Content, view.Cursor
}

func viewWithCursor(content string, cursor *tea.Cursor) tea.View {
	view := tea.NewView(content)
	view.Cursor = cursor
	return view
}

// wheelOutsideWindow reports whether msg is a wheel event away from the
// window of a windowed Window. Such events are dropped, so a list dialog
// scrolls only while the pointer is over it, as in mc, and the wheel never
// reaches the panels under the dialog. Windows over the whole screen take
// every wheel event.
func (m *Window) wheelOutsideWindow(msg tea.MouseMsg) bool {
	if _, ok := msg.(tea.MouseWheelMsg); !ok || !m.windowed {
		return false
	}
	p, w := msg.Mouse(), m.drawn
	return p.X < w.X || p.X >= w.X+w.Width || p.Y < w.Y || p.Y >= w.Y+w.Height
}

func shiftMouseMsg(msg tea.MouseMsg, dx, dy int) tea.MouseMsg {
	if dx == 0 && dy == 0 {
		return msg
	}
	mouse := msg.Mouse()
	mouse.X -= dx
	mouse.Y -= dy
	switch msg.(type) {
	case tea.MouseClickMsg:
		return tea.MouseClickMsg(mouse)
	case tea.MouseReleaseMsg:
		return tea.MouseReleaseMsg(mouse)
	case tea.MouseWheelMsg:
		return tea.MouseWheelMsg(mouse)
	case tea.MouseMotionMsg:
		return tea.MouseMotionMsg(mouse)
	default:
		return msg
	}
}

type footerHotspot struct {
	key     string
	start   int
	end     int
	enabled bool
}

func (m *Window) handleFooterMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd, bool) {
	mouse := msg.Mouse()
	if mouse.Button != tea.MouseLeft {
		return nil, nil, false
	}
	if mouse.Y != m.height-1 {
		return nil, nil, false
	}
	// Swallow clicks on footer to prevent fallthrough to content.
	if _, ok := msg.(tea.MouseClickMsg); ok {
		return m, nil, true
	}
	if _, ok := msg.(tea.MouseReleaseMsg); !ok {
		return m, nil, true
	}
	key, enabled := m.keyAtFooterColumn(mouse.X)
	if key == "" || !enabled {
		return m, nil, true
	}
	if km, ok := keyMsgForLabel(key); ok {
		model, cmd := m.Update(km)
		return updated(m, model), cmd, true
	}
	return m, nil, true
}

func (m *Window) keyAtFooterColumn(x int) (string, bool) {
	for _, hs := range m.footerHotspots {
		if x >= hs.start && x < hs.end {
			return hs.key, hs.enabled
		}
	}
	return "", false
}

// buildFooter renders the window's key bar in the layout of the panel function
// bar. Footers with function keys (F1..F10) get ten numbered slots like Midnight
// Commander; other footers get one slot per hint. Slots are spread over the full
// width unless a footer status (e.g. the search input) needs the space.
func (m *Window) buildFooter(includeEsc bool) string {
	m.footerCursor = nil
	var hints []Hint
	if provider, ok := m.content.(FooterHints); ok {
		for _, hint := range provider.FooterHints() {
			if hint.Key != "" && hint.Label != "" {
				hints = append(hints, hint)
			}
		}
	}
	numbered := false
	hasEsc := false
	for _, hint := range hints {
		if functionKeyNumber(hint.Key) > 0 {
			numbered = true
		}
		if strings.EqualFold(hint.Key, "esc") {
			hasEsc = true
		}
	}

	// "F1 Help" in the key bar of every dialog that has help, where mc
	// shows it. A content hint for F1 wins.
	withHelp := m.hasHelp()
	for _, hint := range hints {
		if functionKeyNumber(hint.Key) == 1 {
			withHelp = false
		}
	}

	var keys []tuikeys.Slot
	var hotkeys []string
	if numbered {
		keys = make([]tuikeys.Slot, 10)
		hotkeys = make([]string, 10)
		for i := range keys {
			keys[i] = tuikeys.Slot{Key: fmt.Sprintf("%2d", i+1)}
			hotkeys[i] = fmt.Sprintf("F%d", i+1)
		}
		if withHelp {
			keys[0].Label, keys[0].Enabled = "Help", true
		}
	} else {
		if withHelp {
			keys = append(keys, tuikeys.Slot{Key: " F1", Label: "Help", Enabled: true})
			hotkeys = append(hotkeys, "F1")
		}
		if includeEsc && m.esc == EscOnce && !hasEsc {
			keys = append(keys, tuikeys.Slot{Key: " Esc", Label: "Close", Enabled: true})
			hotkeys = append(hotkeys, "Esc")
		}
	}
	for _, hint := range hints {
		if n := functionKeyNumber(hint.Key); n > 0 {
			keys[n-1].Label = hint.Label
			keys[n-1].Enabled = hint.Enabled
			continue
		}
		keys = append(keys, tuikeys.Slot{Key: " " + hint.Key, Label: hint.Label, Enabled: hint.Enabled})
		hotkeys = append(hotkeys, hint.Key)
	}
	return m.renderFooterSlots(keys, hotkeys, numbered)
}

// footerStatus returns the content's footer status and the width it
// takes, or "" and 0 when the content has none. lineWidth is the width of
// the key bar, naturalTotal the width the keys need. A fullscreen window
// shows the status on its title line instead (see titleStatus), so its
// key bar keeps the whole width.
func (m *Window) footerStatus(lineWidth, naturalTotal int, numbered bool) (status string, width int) {
	if m.mode == Fullscreen {
		return "", 0
	}
	if numbered {
		// Give the status only the room its text needs (up to a third of
		// the line) so the numbered slots stay readable.
		return m.contentStatus(lineWidth/3, true)
	}
	return m.contentStatus(lineWidth-naturalTotal-1, false)
}

// escMarker is "Esc-" while a lone Esc waits in a window that closes when
// the Esc timeout passes: a viewer. The key bar shows it, as the panels
// show theirs, so the second it takes to close is not a mystery and
// Esc Esc reads as the way to close at once.
func (m *Window) escMarker() string {
	if m.escPending() && m.esc == EscTimeout {
		return tuikeys.Esc.Marker()
	}
	return ""
}

// contentStatus asks the content for its status in at most width cells,
// and returns it with the width it takes. With fit, the status gets only
// the room its text needs.
func (m *Window) contentStatus(width int, fit bool) (status string, w int) {
	statusProvider, ok := m.content.(FooterStatus)
	if !ok || width <= 0 {
		return "", 0
	}
	if fit {
		if probe := statusProvider.FooterStatus(width); probe != "" {
			width = min(width, lipgloss.Width(strings.TrimRight(ansi.Strip(probe), " "))+1)
		}
	}
	status = statusProvider.FooterStatus(width)
	if strings.TrimSpace(ansi.Strip(status)) == "" {
		return "", 0
	}
	return status, width
}

// titleStatus is the content's status as plain text of at most width
// cells, for the title line of a fullscreen window. mc's viewer shows the
// position on its top line too; the key bar has no room left for it.
func (m *Window) titleStatus(width int) string {
	status, _ := m.contentStatus(width, true)
	return strings.TrimRight(ansi.Strip(status), " ")
}

func (m *Window) renderFooterSlots(keys []tuikeys.Slot, hotkeys []string, numbered bool) string {
	natural := make([]int, len(keys))
	naturalTotal := 0
	for i, k := range keys {
		natural[i] = footerSlotNatural(k)
		naturalTotal += natural[i]
	}

	// A pending Esc takes the left of the line; the keys and the status
	// share the rest, and their hotspots move right by its width.
	marker := m.escMarker()
	mw := tuikeys.MarkerWidth(marker, m.width)
	lineWidth := m.width - mw

	status, statusWidth := m.footerStatus(lineWidth, naturalTotal, numbered)

	barWidth := lineWidth
	var starts []int
	switch {
	case statusWidth == 0 || numbered:
		if statusWidth > 0 {
			barWidth = max(0, lineWidth-statusWidth-1)
		}
		keep := len(keys)
		if numbered {
			keep = 10
		}
		var n int
		n, starts = layoutFooterSlots(natural, keep, barWidth)
		keys, hotkeys = keys[:n], hotkeys[:n]
	default:
		barWidth = min(naturalTotal, lineWidth)
		starts = make([]int, len(keys)+1)
		for i, w := range natural {
			starts[i+1] = min(barWidth, starts[i]+w)
		}
	}

	for i, k := range keys {
		m.footerHotspots = append(m.footerHotspots, footerHotspot{
			key:     hotkeys[i],
			start:   mw + starts[i],
			end:     mw + starts[i+1],
			enabled: k.Enabled && strings.TrimSpace(k.Label) != "",
		})
	}
	footer := tuikeys.Marker(marker, m.width) + tuikeys.RenderAt(keys, starts)
	if status == "" {
		return footer
	}
	start := mw + barWidth + 1
	m.footerHotspots = append(m.footerHotspots, footerHotspot{
		start: start,
		end:   start + lipgloss.Width(status),
	})
	if cursorProvider, ok := m.content.(FooterCursor); ok {
		if cur := cursorProvider.FooterCursor(statusWidth); cur != nil {
			clone := tea.NewCursor(start+cur.X, cur.Y)
			clone.Blink = cur.Blink
			clone.Color = cur.Color
			clone.Shape = cur.Shape
			m.footerCursor = clone
		}
	}
	return footer + " " + status
}

// centeredOnRule centers label on a rule of r that is width cells wide. A
// label as wide as that or wider is returned alone.
func centeredOnRule(label string, width int, rule func(...string) string, r string) string {
	lw := lipgloss.Width(label)
	if lw >= width {
		return label
	}
	left := (width - lw) / 2
	return rule(strings.Repeat(r, left)) + label + rule(strings.Repeat(r, width-lw-left))
}

// fullscreenTitle is the title line of a fullscreen window between its ends,
// width cells: the title in style centered on a rule of r, and the
// content's status at the right end, as mc's viewer shows the position
// there. The title moves left of the center when the status needs the
// room. A long title gives the status at least half the line and loses
// its start ("…/path/file"): the end names the file.
func (m *Window) fullscreenTitle(style lipgloss.Style, width int, rule func(...string) string, r string) string {
	pad := style.GetHorizontalPadding()
	title := m.title
	tw := lipgloss.Width(title) + pad
	status := ""
	// The status keeps a rule cell on each side and one after the title.
	if text := m.titleStatus(width - min(tw, width/2) - 3 - pad); text != "" {
		status = style.Render(text)
	}
	sw := lipgloss.Width(status)
	room := width
	if sw > 0 {
		room = width - sw - 3
	}
	if tw > room && room > pad+1 {
		title = ansi.TruncateLeft(title, tw-room+1, "…")
	}
	label := style.Render(title)
	lw := lipgloss.Width(label)
	if lw >= width {
		return ansi.Truncate(label, width, "")
	}
	if status == "" {
		return centeredOnRule(label, width, rule, r)
	}
	// One rule cell after the status, at least one between the label and
	// the status.
	left := (width - lw) / 2
	mid := width - left - lw - sw - 1
	if mid < 1 {
		left = max(0, left-(1-mid))
		mid = width - left - lw - sw - 1
	}
	return rule(strings.Repeat(r, left)) + label + rule(strings.Repeat(r, max(0, mid))) + status + rule(r)
}

// footerSlotNatural is the width a key needs: its key, its label and one
// cell of space after them.
func footerSlotNatural(k tuikeys.Slot) int {
	return lipgloss.Width(k.Key) + lipgloss.Width(k.Label) + 1
}

// layoutFooterSlots spreads keys of the given natural widths over width.
// It returns how many keys show and the n+1 offsets of their slots. When
// every key fits in an equal slot, the slots are equal, as mc draws its
// button bar. Otherwise each slot gets its natural width and an equal
// share of the rest, so no label is cut; when even that does not fit, the
// keys after the first keep are left out from the end, so a key shows
// whole or not at all (the help page lists every key). Only a bar too
// narrow for the first keep keys cuts their labels.
func layoutFooterSlots(natural []int, keep, width int) (int, []int) {
	n := len(natural)
	equal := tuikeys.Starts(n, width)
	fits := true
	for i, w := range natural {
		if w > equal[i+1]-equal[i] {
			fits = false
			break
		}
	}
	if fits {
		return n, equal
	}
	total := 0
	for _, w := range natural {
		total += w
	}
	for n > keep && total > width {
		n--
		total -= natural[n]
	}
	if total > width || n == 0 {
		return n, tuikeys.Starts(n, width)
	}
	spare := width - total
	starts := make([]int, n+1)
	for i := range n {
		extra := spare / n
		if i < spare%n {
			extra++
		}
		starts[i+1] = starts[i] + natural[i] + extra
	}
	return n, starts
}

// functionKeyNumber returns n for "F<n>" with n in 1..10, or 0.
func functionKeyNumber(key string) int {
	if len(key) < 2 || (key[0] != 'F' && key[0] != 'f') {
		return 0
	}
	n, err := strconv.Atoi(key[1:])
	if err != nil || n < 1 || n > 10 {
		return 0
	}
	return n
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// keyModsForLabels returns the modifiers named in a key label such as
// "ctrl+alt+x"; unknown names are ignored.
func keyModsForLabels(names []string) tea.KeyMod {
	mod := tea.KeyMod(0)
	for _, name := range names {
		switch strings.ToLower(name) {
		case "ctrl", "control":
			mod |= tea.ModCtrl
		case "alt":
			mod |= tea.ModAlt
		case "shift":
			mod |= tea.ModShift
		case "meta":
			mod |= tea.ModMeta
		case "super":
			mod |= tea.ModSuper
		case "hyper":
			mod |= tea.ModHyper
		}
	}
	return mod
}

func keyMsgForLabel(label string) (tea.KeyMsg, bool) {
	if label == "" {
		return nil, false
	}
	lower := strings.ToLower(label)
	switch lower {
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEsc}, true
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}, true
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}, true
	}
	if strings.HasPrefix(lower, "f") && len(label) > 1 {
		if n, err := strconv.Atoi(label[1:]); err == nil {
			if key, ok := functionKeyConstant(n); ok {
				return tea.KeyPressMsg{Code: key}, true
			}
		}
	}
	if strings.Contains(lower, "+") {
		parts := strings.Split(label, "+")
		if len(parts) < 2 {
			return nil, false
		}
		mod := keyModsForLabels(parts[:len(parts)-1])
		finalPart := parts[len(parts)-1]
		finalLower := strings.ToLower(finalPart)
		switch finalLower {
		case "esc":
			return tea.KeyPressMsg{Code: tea.KeyEsc, Mod: mod}, true
		case "enter":
			return tea.KeyPressMsg{Code: tea.KeyEnter, Mod: mod}, true
		}
		runes := []rune(finalLower)
		if len(runes) == 1 {
			return tea.KeyPressMsg{Code: runes[0], Text: string(runes[0]), Mod: mod}, true
		}
		return nil, false
	}
	return nil, false
}

func (m *Window) footerCursorForView() *tea.Cursor {
	if m.footerCursor == nil || m.height <= 0 {
		return nil
	}
	cur := tea.NewCursor(m.footerCursor.X, m.height-1)
	cur.Blink = m.footerCursor.Blink
	cur.Color = m.footerCursor.Color
	cur.Shape = m.footerCursor.Shape
	return cur
}

func (m *Window) contentCursorForView(cur *tea.Cursor) *tea.Cursor {
	if cur == nil || m.height <= 0 {
		return nil
	}
	x := cur.X + m.contentOffsetX
	y := cur.Y + m.contentOffsetY
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	c := tea.NewCursor(x, y)
	c.Blink = cur.Blink
	c.Color = cur.Color
	c.Shape = cur.Shape
	return c
}

// functionKeyCodes are the codes of F1 to F24, in order.
var functionKeyCodes = [...]rune{
	tea.KeyF1, tea.KeyF2, tea.KeyF3, tea.KeyF4, tea.KeyF5, tea.KeyF6,
	tea.KeyF7, tea.KeyF8, tea.KeyF9, tea.KeyF10, tea.KeyF11, tea.KeyF12,
	tea.KeyF13, tea.KeyF14, tea.KeyF15, tea.KeyF16, tea.KeyF17, tea.KeyF18,
	tea.KeyF19, tea.KeyF20, tea.KeyF21, tea.KeyF22, tea.KeyF23, tea.KeyF24,
}

func functionKeyConstant(n int) (rune, bool) {
	if n < 1 || n > len(functionKeyCodes) {
		return 0, false
	}
	return functionKeyCodes[n-1], true
}

// Manager is the stack of open dialogs. Each Window is registered under a
// name; Show puts it on top of the stack, and only the window on top gets
// messages. A window that closed itself (Esc Esc, the Esc timeout) leaves
// the stack before the next message.
//
// The methods run on the UI goroutine.
type Manager struct {
	windows map[string]*Window
	stack   []string // window name stack; top-most is last
	// escTimeout is the Esc timeout of every registered window.
	escTimeout time.Duration
	// hasHelp tells whether a dialog has help; openHelp shows it over the
	// open dialogs. See SetHelp.
	hasHelp  func(name string) bool
	openHelp func(name string) tea.Cmd
}

// NewManager returns an empty Manager whose windows wait escTimeout for
// the key after a lone Esc; zero or less is DefaultEscTimeout.
func NewManager(escTimeout time.Duration) *Manager {
	if escTimeout <= 0 {
		escTimeout = DefaultEscTimeout
	}
	return &Manager{
		windows:    make(map[string]*Window),
		stack:      make([]string, 0),
		escTimeout: escTimeout,
	}
}

// SetHelp makes F1 in a dialog open its help. has reports whether the
// dialog registered as name has help, which also puts "F1 Help" in its
// key bar; open shows that help over the open dialogs. Both get the name
// the window is registered under and run on the UI goroutine.
func (mm *Manager) SetHelp(has func(name string) bool, open func(name string) tea.Cmd) {
	mm.hasHelp = has
	mm.openHelp = open
}

// TopName returns the name of the dialog on top, or "".
func (mm *Manager) TopName() string {
	mm.dropHidden()
	if len(mm.stack) == 0 {
		return ""
	}
	return mm.stack[len(mm.stack)-1]
}

// Register registers w under name, replacing a window registered under
// that name before, and gives it the manager's Esc timeout.
func (mm *Manager) Register(name string, w *Window) {
	w.SetEscTimeout(mm.escTimeout)
	w.name = name
	w.manager = mm
	mm.windows[name] = w
}

// Window returns the window registered under name, or nil.
func (mm *Manager) Window(name string) *Window {
	return mm.windows[name]
}

// SetEscTimeout sets the Esc timeout of every registered window and of
// those registered later; zero or less is DefaultEscTimeout.
func (mm *Manager) SetEscTimeout(timeout time.Duration) {
	if timeout <= 0 {
		timeout = DefaultEscTimeout
	}
	mm.escTimeout = timeout
	for _, w := range mm.windows {
		w.SetEscTimeout(timeout)
	}
}

// Show shows the window registered under name and puts it on top of the
// stack. A window already on top stays there once; a window lower in the
// stack is put on top again.
func (mm *Manager) Show(name string) {
	if w, exists := mm.windows[name]; exists {
		// If already on top, just ensure visible
		if len(mm.stack) > 0 && mm.stack[len(mm.stack)-1] == name {
			w.Show()
			return
		}
		w.Show()
		mm.stack = append(mm.stack, name)
	}
}

// Hide hides the window on top and takes it off the stack. It does not
// run its OnClose callback.
func (mm *Manager) Hide() {
	if len(mm.stack) > 0 {
		top := mm.stack[len(mm.stack)-1]
		if w, exists := mm.windows[top]; exists {
			w.Hide()
		}
		mm.stack = mm.stack[:len(mm.stack)-1]
	}
}

// HideName hides a specific window by name regardless of position.
func (mm *Manager) HideName(name string) {
	if w, exists := mm.windows[name]; exists {
		w.Hide()
	}
	for i := len(mm.stack) - 1; i >= 0; i-- {
		if mm.stack[i] == name {
			mm.stack = append(mm.stack[:i], mm.stack[i+1:]...)
			break
		}
	}
}

// IsVisible reports whether a dialog is shown.
func (mm *Manager) IsVisible() bool {
	mm.dropHidden()
	return len(mm.stack) > 0
}

// dropHidden removes dialogs that closed themselves (Esc Esc, the Esc
// timeout) from the top of the stack. Left there, they would keep taking
// every key and click while nothing is shown.
func (mm *Manager) dropHidden() {
	for len(mm.stack) > 0 {
		top, ok := mm.windows[mm.stack[len(mm.stack)-1]]
		if ok && top.visible {
			return
		}
		mm.stack = mm.stack[:len(mm.stack)-1]
	}
}

// Shown returns the dialogs on the stack that are shown, bottom first.
func (mm *Manager) Shown() []*Window {
	mm.dropHidden()
	var out []*Window
	for _, name := range mm.stack {
		if w, ok := mm.windows[name]; ok && w.visible && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// Active returns the window on top, or nil.
func (mm *Manager) Active() *Window {
	mm.dropHidden()
	if len(mm.stack) > 0 {
		name := mm.stack[len(mm.stack)-1]
		return mm.windows[name]
	}
	return nil
}

// Update hands msg to the window on top. A window that closed on it
// leaves the stack.
func (mm *Manager) Update(msg tea.Msg) tea.Cmd {
	if len(mm.stack) > 0 {
		name := mm.stack[len(mm.stack)-1]
		if w, exists := mm.windows[name]; exists {
			model, cmd := w.Update(msg)
			mm.windows[name] = updated(mm.windows[name], model)
			// If the window was closed externally, pop it safely
			if !w.IsVisible() && len(mm.stack) > 0 && mm.stack[len(mm.stack)-1] == name {
				mm.stack = mm.stack[:len(mm.stack)-1]
			}
			return cmd
		}
	}
	return nil
}

// View renders the window on top (if any) and returns its view.
func (mm *Manager) View() tea.View {
	if len(mm.stack) > 0 {
		name := mm.stack[len(mm.stack)-1]
		if w, exists := mm.windows[name]; exists {
			return w.View()
		}
	}
	return tea.NewView("")
}

// updated returns the model that an Update call returned, as the type of
// the current one. The models in this package return themselves from
// Update, so a model of another type keeps the current one.
func updated[T any](current T, next any) T {
	if m, ok := next.(T); ok {
		return m
	}
	return current
}
