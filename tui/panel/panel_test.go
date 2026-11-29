package panel

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// recWidget records what the panel tells it.
type recWidget struct {
	name     string
	focused  bool
	inits    int
	size     Size
	torn     bool
	images   string
	took     []tea.Msg
	released int
}

func (w *recWidget) Init(context.Context) tea.Cmd {
	w.inits++
	return nil
}

func (w *recWidget) Update(_ context.Context, msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		w.size = Size{Width: m.Width, Height: m.Height}
		return nil, true
	case bgMsg:
		if m.to != w.name {
			return nil, false
		}
	}
	w.took = append(w.took, msg)
	return nil, true
}

func (w *recWidget) View(context.Context, Frame) tea.View { return tea.NewView(w.name) }
func (w *recWidget) SetFocus(_ context.Context, on bool)  { w.focused = on }
func (w *recWidget) Teardown(context.Context)             { w.torn = true }
func (w *recWidget) ReleaseImages() string {
	w.released++
	return w.images
}

// bgMsg is a background result for the widget named to.
type bgMsg struct{ to string }

func (bgMsg) WidgetBackground() {}

func TestModesBuildTheirWidgetOnce(t *testing.T) {
	ctx := t.Context()
	built := 0
	list := &recWidget{name: "list"}
	p := New(Hooks{})
	p.RegisterMode(ModeList, "List", func() Widget { return list })
	p.RegisterMode(2, "Two", func() Widget { built++; return &recWidget{name: "two"} })
	p.RegisterMode(1, "One", nil)
	p.RegisterMode(2, "Two again", func() Widget { built++; return &recWidget{name: "two"} })

	if got := p.Modes(); !slices.Equal(got, []Mode{ModeList, 2, 1}) {
		t.Errorf("Modes() = %v, want the order of registration", got)
	}
	if p.ModeLabel(2) != "Two again" || p.ModeLabel(7) != "" || !p.HasMode(1) || p.HasMode(7) {
		t.Errorf("labels %q %q, HasMode %t %t", p.ModeLabel(2), p.ModeLabel(7), p.HasMode(1), p.HasMode(7))
	}
	if p.BuiltWidget(2) != nil {
		t.Error("a widget was built before its mode was used")
	}
	w := p.Widget(ctx, 2)
	if p.Widget(ctx, 2) != w || built != 1 {
		t.Errorf("the widget was built %d times, want once", built)
	}
	p.DropWidget(2)
	if p.Widget(ctx, 2) == w || built != 2 {
		t.Errorf("DropWidget kept the widget (%d builds)", built)
	}
	if p.Widget(ctx, 1) != nil {
		t.Error("a mode without a factory has a widget")
	}
}

func TestSetModeMovesTheFocus(t *testing.T) {
	ctx := t.Context()
	list := &recWidget{name: "list", images: "\x1b_Gdelete\x1b\\"}
	other := &recWidget{name: "other"}
	var activated []Mode
	p := New(Hooks{Activated: func(_ context.Context, m Mode) tea.Cmd {
		activated = append(activated, m)
		return nil
	}})
	p.RegisterMode(ModeList, "List", func() Widget { return list })
	p.RegisterMode(1, "Other", func() Widget { return other })
	p.Resize(ctx, 30, 10)

	cmd := p.SetMode(ctx, 1)
	if list.focused || !other.focused || other.inits != 1 || other.size != (Size{Width: 28, Height: 8}) {
		t.Fatalf("list focused %t, other focused %t inits %d size %v", list.focused, other.focused, other.inits, other.size)
	}
	if list.released != 1 || cmd == nil {
		t.Fatalf("the list released its images %d times, command %v; want once, with a raw write", list.released, cmd)
	}
	if !slices.Equal(activated, []Mode{1}) {
		t.Fatalf("Activated ran for %v, want [1]", activated)
	}
	if p.SetMode(ctx, 1); list.released != 1 {
		t.Fatal("setting the same mode again released images")
	}
	if !strings.Contains(ansi.Strip(p.Render(ctx, 30, 10, true)), "Other") {
		t.Error("the bottom border does not name the mode")
	}
}

// Background results reach every widget, active or not; each takes its own.
func TestDeliverBackground(t *testing.T) {
	ctx := t.Context()
	list := &recWidget{name: "list"}
	other := &recWidget{name: "other"}
	p := New(Hooks{})
	p.RegisterMode(ModeList, "List", func() Widget { return list })
	p.RegisterMode(1, "Other", func() Widget { return other })
	p.Widget(ctx, 1)
	p.DeliverBackground(ctx, bgMsg{to: "other"})
	if len(other.took) != 1 || len(list.took) != 0 {
		t.Fatalf("other took %d, list took %d; want 1 and 0", len(other.took), len(list.took))
	}
}

// Render reuses the last frame until something changes it.
func TestRenderCache(t *testing.T) {
	ctx := t.Context()
	list := &recWidget{name: "list"}
	p := newListPanel(list)
	first := p.Render(ctx, 30, 8, true)
	if cached, ok := p.CachedFrame(30, 8, true); !ok || cached != first {
		t.Fatal("the frame was not cached")
	}
	if p.HasCachedFrame(30, 8, false) || p.HasCachedFrame(31, 8, true) {
		t.Fatal("the cache matched another focus or size")
	}
	p.SetPath("/pods")
	if p.HasCachedFrame(30, 8, true) {
		t.Fatal("a new path kept the cached frame")
	}
	if top, _, _ := strings.Cut(ansi.Strip(p.Render(ctx, 30, 8, true)), "\n"); !strings.Contains(top, "/pods") {
		t.Fatalf("top border %q, want the path", top)
	}
	w, h := p.FrameSize()
	if w != 30 || h != 8 || p.ContentSize() != (Size{Width: 28, Height: 6}) {
		t.Fatalf("frame %dx%d content %v", w, h, p.ContentSize())
	}
}

// Hooks.Info and Hooks.View replace what the widget asks for, as a still
// picture does.
func TestInfoAndViewHooks(t *testing.T) {
	ctx := t.Context()
	still := false
	p := New(Hooks{
		Info: func(_ context.Context, widget func() FrameInfo) FrameInfo {
			if still {
				return FrameInfo{Breadcrumb: "/still", HeaderStatus: "FROZEN", SuppressFooter: true}
			}
			return widget()
		},
		View: func(_ context.Context, frame Frame) (tea.View, bool) {
			if !still {
				return tea.View{}, false
			}
			return tea.NewView("picture"), true
		},
	})
	p.RegisterMode(ModeList, "List", func() Widget { return &recWidget{name: "live"} })
	if got := ansi.Strip(p.Render(ctx, 30, 6, false)); !strings.Contains(got, "live") {
		t.Fatalf("frame %q, want the widget", got)
	}
	still = true
	p.InvalidateRenderCache()
	got := ansi.Strip(p.Render(ctx, 30, 6, false))
	if !strings.Contains(got, "picture") || !strings.Contains(got, "/still") || strings.Contains(got, "live") {
		t.Fatalf("frame %q, want the still picture", got)
	}
}

// A widget that holds the keys draws the frame in dialog colors.
func TestKeysHeldChangesTheFrame(t *testing.T) {
	ctx := t.Context()
	p := newListPanel(&recWidget{name: "cmd"})
	plain := p.Render(ctx, 30, 6, true)
	p.SetKeysHeld(true)
	if !p.KeysHeld() {
		t.Fatal("KeysHeld is false")
	}
	held := p.Render(ctx, 30, 6, true)
	if held == plain || ansi.Strip(held) != ansi.Strip(plain) {
		t.Fatal("holding the keys should change the colors of the frame only")
	}
}
