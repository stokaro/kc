package panel

import (
	"context"
	"image/color"
	"slices"

	tea "charm.land/bubbletea/v2"

	uistyles "github.com/stokaro/kc/tui/styles"
)

// Mode names what a panel shows: the list of a folder, or a view the
// program adds, such as kc's describe output. The program registers each
// mode with a label for the frame and a factory for its widget.
type Mode int

// ModeList is the mode a panel starts in: the list of a folder. Quick
// search and the type mark work in it only.
const ModeList Mode = 0

// Hooks are what the program adds to a panel's frame and modes. They run
// on the UI goroutine, from Update or while the panel draws, and must not
// block. A nil hook leaves the panel's own behavior.
type Hooks struct {
	// Info changes the frame info before the frame draws it. widget
	// returns what the active widget asks for; a hook that replaces the
	// whole frame, as kc's still picture does, need not call it.
	Info func(ctx context.Context, widget func() FrameInfo) FrameInfo
	// View replaces the active widget's view when ok is true, as kc's
	// still picture does.
	View func(ctx context.Context, frame Frame) (view tea.View, ok bool)
	// Labels draws labels after the bottom-left corner of the outer bottom
	// border, such as kc's context and namespace. dash is one border
	// glyph in the border's colors, offset the width of the corner, room
	// the columns the labels may take, and status the text at the right
	// end, which should keep some room. While quick search is active the
	// panel draws the search there instead and does not call Labels.
	Labels func(dash string, offset, room int, status string) string
	// Activated runs at the end of SetMode, after the new mode's widget
	// got the focus, its size and its Init; its command joins SetMode's.
	Activated func(ctx context.Context, mode Mode) tea.Cmd
	// SearchMiss looks for what the quick search text names when no row
	// matches it, and for the next such match on C-s while a note shows.
	// It returns the note to show, or false to keep the current one.
	SearchMiss func(text string, next bool) (SearchNote, bool)
}

// modeEntry is a registered mode.
type modeEntry struct {
	label   string
	factory func() Widget
}

// frameCache is the last frame Render drew.
type frameCache struct {
	frame   string
	width   int
	height  int
	focused bool
	valid   bool
}

// Panel is one of the two panels of an mc-style screen: a frame with the
// path at the top and the status and mode at the bottom, around the
// widget of the active mode. It keeps the widgets of its modes, draws the
// frame, caches the last frame, and runs quick search on the list.
//
// A Panel is used on the UI goroutine only.
type Panel struct {
	path        string
	frameWidth  int
	frameHeight int
	width       int
	height      int
	mode        Mode
	modes       map[Mode]modeEntry
	order       []Mode
	widgets     map[Mode]Widget
	cache       frameCache
	search      quickSearch
	keysHeld    bool
	tint        color.Color
	hint        []string
	mark        string
	hooks       Hooks
}

// New returns a panel at the path "/" in ModeList, with no modes
// registered yet.
func New(hooks Hooks) *Panel {
	return &Panel{
		path:    "/",
		mode:    ModeList,
		modes:   make(map[Mode]modeEntry),
		widgets: make(map[Mode]Widget),
		hooks:   hooks,
	}
}

// RegisterMode registers mode with its label for the frame and the
// factory that builds its widget the first time the mode is used. A mode
// registered again keeps its place in Modes and its widget, if built;
// DropWidget makes the next use build a new one.
func (p *Panel) RegisterMode(mode Mode, label string, factory func() Widget) {
	if _, ok := p.modes[mode]; !ok {
		p.order = append(p.order, mode)
	}
	p.modes[mode] = modeEntry{label: label, factory: factory}
}

// HasMode reports whether mode is registered.
func (p *Panel) HasMode(mode Mode) bool {
	_, ok := p.modes[mode]
	return ok
}

// Modes returns the registered modes in the order of registration.
func (p *Panel) Modes() []Mode { return slices.Clone(p.order) }

// ModeLabel is the label mode was registered with, "" for a mode that is
// not registered.
func (p *Panel) ModeLabel(mode Mode) string { return p.modes[mode].label }

// Mode returns the active mode.
func (p *Panel) Mode() Mode { return p.mode }

// SetMode makes mode the active mode. The widget of the mode it leaves
// loses the focus and its terminal images; the new one, built if needed,
// gets the focus, the panel's size and its Init, then Hooks.Activated
// runs.
func (p *Panel) SetMode(ctx context.Context, mode Mode) tea.Cmd {
	var cmds []tea.Cmd
	if current := p.ActiveWidget(ctx); current != nil && p.mode != mode {
		current.SetFocus(ctx, false)
		// Images of the mode it leaves stay on the terminal until deleted.
		if owner, ok := current.(ImageOwner); ok {
			if seq := owner.ReleaseImages(); seq != "" {
				cmds = append(cmds, tea.Raw(seq))
			}
		}
	}
	if p.mode != mode {
		p.InvalidateRenderCache()
	}
	p.mode = mode
	w := p.ActiveWidget(ctx)
	if w == nil {
		return tea.Batch(cmds...)
	}
	w.SetFocus(ctx, true)
	if sizeCmd := p.forwardSizeToWidget(ctx, Size{Width: p.width, Height: p.height}); sizeCmd != nil {
		cmds = append(cmds, sizeCmd)
	}
	if initCmd := w.Init(ctx); initCmd != nil {
		cmds = append(cmds, initCmd)
	}
	if p.hooks.Activated != nil {
		if cmd := p.hooks.Activated(ctx, mode); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	switch len(cmds) {
	case 0:
		return nil
	case 1:
		return cmds[0]
	default:
		return tea.Batch(cmds...)
	}
}

// ActiveWidget returns the widget of the active mode, built if needed;
// nil when the mode has no factory.
func (p *Panel) ActiveWidget(ctx context.Context) Widget {
	return p.Widget(ctx, p.mode)
}

// Widget returns the widget of mode. A widget not built yet is built from
// the mode's factory, and the active widget is told the panel's size;
// nil when the mode has no factory or the factory returns nil.
func (p *Panel) Widget(ctx context.Context, mode Mode) Widget {
	if widget, ok := p.widgets[mode]; ok && widget != nil {
		return widget
	}
	factory := p.modes[mode].factory
	if factory == nil {
		return nil
	}
	widget := factory()
	if widget == nil {
		return nil
	}
	p.widgets[mode] = widget
	p.forwardSizeToWidget(ctx, Size{Width: p.width, Height: p.height})
	return widget
}

// BuiltWidget returns the widget of mode if it was built, nil otherwise.
func (p *Panel) BuiltWidget(mode Mode) Widget { return p.widgets[mode] }

// SetWidget makes w the widget of mode in place of the one its factory
// built. The caller tears the old one down.
func (p *Panel) SetWidget(mode Mode, w Widget) {
	p.widgets[mode] = w
	p.InvalidateRenderCache()
}

// DropWidget forgets the widget of mode, so that the next use builds it
// again from the factory. The caller tears it down first.
func (p *Panel) DropWidget(mode Mode) { delete(p.widgets, mode) }

// DeliverBackground hands the result of background work to every widget of
// the panel, active or not; each widget takes only its own results.
func (p *Panel) DeliverBackground(ctx context.Context, msg BackgroundMsg) tea.Cmd {
	var cmds []tea.Cmd
	for _, widget := range p.widgets {
		if widget == nil {
			continue
		}
		if cmd, handled := widget.Update(ctx, msg); handled {
			p.InvalidateRenderCache()
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

// Update handles a message for the panel: a tea.WindowSizeMsg sets the
// size of the frame, a mouse message ends quick search, and the active
// widget gets the rest. It reports whether the panel took the message.
func (p *Panel) Update(ctx context.Context, msg tea.Msg) (tea.Cmd, bool) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		return p.Resize(ctx, ws.Width, ws.Height), true
	}
	if _, ok := msg.(tea.MouseMsg); ok {
		p.StopQuickSearch()
	}
	widget := p.ActiveWidget(ctx)
	if widget == nil {
		return nil, false
	}
	cmd, handled := widget.Update(ctx, msg)
	if handled {
		p.InvalidateRenderCache()
	}
	return cmd, handled
}

// Path returns the path the panel shows in its title.
func (p *Panel) Path() string { return p.path }

// SetPath sets the path of the title (absolute, with a leading slash).
func (p *Panel) SetPath(path string) {
	if p.path == path {
		return
	}
	p.path = path
	p.InvalidateRenderCache()
}

// ContentSize returns the size of the widget's area as of the last Resize
// or Render.
func (p *Panel) ContentSize() Size { return Size{Width: p.width, Height: p.height} }

// FrameSize returns the size of the whole panel as of the last Resize or
// Render.
func (p *Panel) FrameSize() (width, height int) { return p.frameWidth, p.frameHeight }

// Resize sets the size of the whole panel, frame included, and tells the
// active widget the size of its area.
func (p *Panel) Resize(ctx context.Context, frameWidth, frameHeight int) tea.Cmd {
	if frameWidth <= 0 || frameHeight <= 0 {
		p.frameWidth = 0
		p.frameHeight = 0
		p.width = 0
		p.height = 0
		p.InvalidateRenderCache()
		return nil
	}
	size, _ := p.FrameContentSize(ctx, frameWidth, frameHeight)
	changed := frameWidth != p.frameWidth || frameHeight != p.frameHeight || size.Width != p.width || size.Height != p.height
	p.frameWidth = frameWidth
	p.frameHeight = frameHeight
	p.width = size.Width
	p.height = size.Height
	if changed {
		p.InvalidateRenderCache()
	}
	return p.forwardSizeToWidget(ctx, size)
}

func (p *Panel) forwardSizeToWidget(ctx context.Context, size Size) tea.Cmd {
	if size.Width <= 0 || size.Height <= 0 {
		return nil
	}
	widget := p.ActiveWidget(ctx)
	if widget == nil {
		return nil
	}
	if cmd, handled := widget.Update(ctx, tea.WindowSizeMsg{Width: size.Width, Height: size.Height}); handled {
		return cmd
	}
	return nil
}

// Cursor returns the terminal cursor the active widget asks for, if any.
func (p *Panel) Cursor(ctx context.Context) *tea.Cursor {
	if widget := p.ActiveWidget(ctx); widget != nil {
		if cp, ok := widget.(interface{ Cursor() *tea.Cursor }); ok {
			return cp.Cursor()
		}
	}
	return nil
}

// SetKeysHeld says whether the active widget holds the keys, as kc's
// interactive command does; the frame is then drawn in the colors of a
// dialog.
func (p *Panel) SetKeysHeld(held bool) {
	if p.keysHeld == held {
		return
	}
	p.keysHeld = held
	p.InvalidateRenderCache()
}

// KeysHeld reports whether the active widget holds the keys.
func (p *Panel) KeysHeld() bool { return p.keysHeld }

// SetFrameColor sets the color of the frame lines; nil takes the skin's.
// kc tints the frame of a panel by its kubeconfig context.
func (p *Panel) SetFrameColor(c color.Color) {
	p.tint = c
	p.InvalidateRenderCache()
}

// frameColor is the color of the frame lines: the tint or the skin's.
func (p *Panel) frameColor() color.Color {
	if p.tint != nil {
		return p.tint
	}
	return uistyles.Current().Frame
}

// SetHint sets the note at the right of the top border, its forms longest
// first: the panel draws the first that fits, or none. No forms remove
// it. kc says there how to bring back a hidden panel.
func (p *Panel) SetHint(forms ...string) {
	if slices.Equal(p.hint, forms) {
		return
	}
	p.hint = slices.Clone(forms)
	p.InvalidateRenderCache()
}

// Mark returns the mark SetMark set.
func (p *Panel) Mark() string { return p.mark }

// SetMark sets the mark at the right end of the top border in ModeList;
// "" removes it. kc marks a resource type that its type list leaves out.
func (p *Panel) SetMark(mark string) {
	if p.mark == mark {
		return
	}
	p.mark = mark
	p.InvalidateRenderCache()
}

// InvalidateRenderCache clears the cached render so the next View recomputes.
func (p *Panel) InvalidateRenderCache() {
	p.cache.valid = false
}

func (p *Panel) renderCacheMatches(width, height int, focused bool) bool {
	return p.cache.valid &&
		p.cache.width == width &&
		p.cache.height == height &&
		p.cache.focused == focused
}

// HasCachedFrame reports whether the last render can be reused for the given size/focus.
func (p *Panel) HasCachedFrame(width, height int, focused bool) bool {
	return p.renderCacheMatches(width, height, focused)
}

// CachedFrame returns the cached frame for the given dimensions/focus when valid.
func (p *Panel) CachedFrame(width, height int, focused bool) (string, bool) {
	if p.renderCacheMatches(width, height, focused) {
		return p.cache.frame, true
	}
	return "", false
}
