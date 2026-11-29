package panel

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// newListPanel returns a panel with a list mode labeled "List" whose
// widget is w.
func newListPanel(w Widget) *Panel {
	p := New(Hooks{})
	p.RegisterMode(ModeList, "List", func() Widget { return w })
	return p
}

func TestRenderFrameIndicatorsWithoutFooter(t *testing.T) {
	p := newListPanel(nil)
	content := strings.Repeat(" ", 10)
	info := FrameInfo{
		Breadcrumb:      "/paths/example",
		FooterStatus:    "6/10 • 60%",
		TopIndicator:    "^",
		BottomIndicator: "v",
		SuppressFooter:  true,
	}
	frame := p.renderFrame(content, info, "Title", 30, 6, true, false)
	lines := strings.Split(ansi.Strip(frame), "\n")
	if len(lines) == 0 {
		t.Fatalf("rendered frame empty")
	}
	top := lines[0]
	if !strings.HasSuffix(top, "▲┐") {
		t.Fatalf("expected top line to end with '▲┐', got %q", top)
	}
	bottom := lines[len(lines)-1]
	if !strings.HasPrefix(bottom, "└") || !strings.HasSuffix(bottom, "▼┘") {
		t.Fatalf("expected bottom line to start/end with corners, got %q", bottom)
	}
	if !strings.Contains(bottom, "6/10 • 60% • List") {
		t.Fatalf("expected status and mode on bottom border, got %q", bottom)
	}
}

func TestRenderFrameIndicatorsWithFooter(t *testing.T) {
	p := newListPanel(nil)
	content := strings.Repeat(" ", 10)
	info := FrameInfo{
		Breadcrumb:      "/paths/example",
		FooterStatus:    "6/10 • 60%",
		TopIndicator:    "^",
		BottomIndicator: "v",
		SuppressFooter:  false,
	}
	frame := p.renderFrame(content, info, "Title", 30, 6, true, true)
	lines := strings.Split(ansi.Strip(frame), "\n")
	if len(lines) == 0 {
		t.Fatalf("rendered frame empty")
	}
	top := lines[0]
	if !strings.HasSuffix(top, "▲┐") {
		t.Fatalf("expected top line to end with '▲┐', got %q", top)
	}
	bottom := lines[len(lines)-1]
	if !strings.HasPrefix(bottom, "├") || !strings.HasSuffix(bottom, "▼┤") {
		t.Fatalf("expected bottom line with adjusted corners and arrow when footer present, got %q", bottom)
	}
	if strings.Contains(bottom, "6/10") || strings.Contains(bottom, "List") {
		t.Fatalf("expected a plain separator above the footer, got %q", bottom)
	}

	footer, _ := p.renderFramedFooter("info", 30)
	footer = p.attachFooterStatus(footer, info, 30)
	footerLines := strings.Split(ansi.Strip(footer), "\n")
	last := footerLines[len(footerLines)-1]
	if !strings.HasPrefix(last, "└") || !strings.HasSuffix(last, "─┘") {
		t.Fatalf("expected footer bottom border with corners, got %q", last)
	}
	if !strings.Contains(last, " 6/10 • 60% • List ") {
		t.Fatalf("expected status and mode on the footer bottom border, got %q", last)
	}
}

func TestRenderFrameTitleLeftAligned(t *testing.T) {
	p := newListPanel(nil)
	frame := p.renderFrame(strings.Repeat(" ", 10), FrameInfo{}, "/namespaces/default", 40, 6, true, false)
	top, _, _ := strings.Cut(ansi.Strip(frame), "\n")
	if !strings.HasPrefix(top, "┌─ /namespaces/default ─") {
		t.Fatalf("expected title at the left of the top border, got %q", top)
	}
}

func TestFooterIndentWithoutMode(t *testing.T) {
	ctx := t.Context()
	p := newListPanel(nil)
	p.Update(ctx, tea.WindowSizeMsg{Width: 20, Height: 5})
	stub := &footerStub{footer: "footer"}
	p.SetWidget(p.Mode(), stub)

	footer := p.renderFooter(ctx, false)
	lines := strings.Split(ansi.Strip(footer), "\n")
	if len(lines) == 0 {
		t.Fatalf("expected footer lines")
	}
	last := lines[len(lines)-1]
	if strings.Contains(last, "List") {
		t.Fatalf("expected footer to omit mode label, got %q", last)
	}
	if !strings.HasPrefix(last, "footer") {
		t.Fatalf("expected footer content left-aligned without leading space, got %q", last)
	}
}

func TestRenderWithoutFooterKeepsContentHeight(t *testing.T) {
	ctx := t.Context()
	stub := &sizingWidget{
		info: FrameInfo{
			SuppressFooter: true,
			FooterStatus:   "status",
		},
	}
	p := newListPanel(nil)
	p.SetWidget(p.Mode(), stub)

	panelHeight := 8
	p.Update(ctx, tea.WindowSizeMsg{Width: 30, Height: panelHeight})
	p.Render(ctx, 30, panelHeight, false)

	expectedHeight := max(1, panelHeight-2)
	if stub.last.Height != expectedHeight {
		t.Fatalf("expected widget height %d, got %d", expectedHeight, stub.last.Height)
	}
}

// TestBreadcrumbTitleKeepsItsStart checks the top border title of a narrow
// panel: a title that does not fit as segments is cut at the end with "…"
// instead of collapsing to "...".
func TestBreadcrumbTitleKeepsItsStart(t *testing.T) {
	t.Parallel()
	style := lipgloss.NewStyle().Padding(0, 1)
	tests := []struct {
		title string
		width int
		want  string
	}{
		{title: "Info: kind-kc-demo: shop", width: 20, want: "Info: kind-kc-dem…"},
		{title: "Info: kind-kc-demo: shop", width: 40, want: "Info: kind-kc-demo: shop"},
		{title: "/pods/web-6989b69646-dgqgj", width: 15, want: ".../web-6989…"},
		{title: "/deployments/web/rollout", width: 22, want: ".../web/rollout"},
	}
	for _, tc := range tests {
		if got := ellipsizeBreadcrumbTitle(style, tc.title, tc.width); got != tc.want {
			t.Errorf("ellipsizeBreadcrumbTitle(%q, %d) = %q, want %q", tc.title, tc.width, got, tc.want)
		}
	}
}

func TestRenderMark(t *testing.T) {
	t.Parallel()
	dash := "─"
	if got := renderMark("outside Work", dash, 37); !strings.Contains(got, " outside Work ") || lipgloss.Width(got) != len(" outside Work ")+1 {
		t.Fatalf("mark in a 40-column panel = %q", got)
	}
	// It takes at most half of the room, and is left out rather than cut.
	if got := renderMark("outside Work", dash, 29); got != "" {
		t.Fatalf("mark in 29 columns = %q, want none", got)
	}
	if got := renderMark("", dash, 100); got != "" {
		t.Fatalf("no mark drew %q", got)
	}
}

func TestPanelFrameShowsMarkInListMode(t *testing.T) {
	t.Parallel()
	p := newListPanel(nil)
	p.RegisterMode(1, "Describe", nil)
	p.SetMark("outside Work")
	frame := p.renderFrame(strings.Repeat(" ", 10), FrameInfo{}, "/leases", 40, 6, true, false)
	top, _, _ := strings.Cut(frame, "\n")
	if !strings.Contains(ansi.Strip(top), "/leases") || !strings.Contains(ansi.Strip(top), " outside Work ──┐") {
		t.Fatalf("top border = %q", ansi.Strip(top))
	}
	if w := lipgloss.Width(top); w != 40 {
		t.Fatalf("top border is %d columns, want 40", w)
	}
	p.SetMode(t.Context(), 1)
	frame = p.renderFrame(strings.Repeat(" ", 10), FrameInfo{}, "/leases/web-leader", 40, 6, true, false)
	if top, _, _ := strings.Cut(frame, "\n"); strings.Contains(ansi.Strip(top), "outside") {
		t.Fatalf("the mark shows outside List mode")
	}
}

// The hint takes the longest form that fits after the path, and none when
// even the shortest does not.
func TestFrameHintTakesTheFormThatFits(t *testing.T) {
	t.Parallel()
	forms := []string{"M-w or Tab: both panels", "M-w: both panels"}
	tests := []struct {
		width int
		want  string
	}{
		{width: 60, want: forms[0]},
		{width: 36, want: forms[1]},
		{width: 16, want: ""},
	}
	for _, tt := range tests {
		p := newListPanel(nil)
		p.SetHint(forms...)
		top, _, _ := strings.Cut(ansi.Strip(p.renderFrame("", FrameInfo{}, "/pods", tt.width, 6, true, false)), "\n")
		switch {
		case tt.want == "" && strings.Contains(top, "both panels"):
			t.Errorf("width %d: top border %q shows a hint that does not fit", tt.width, top)
		case tt.want != "" && !strings.Contains(top, " "+tt.want+" ─"):
			t.Errorf("width %d: top border %q, want the hint %q", tt.width, top, tt.want)
		}
		p.SetHint()
		top, _, _ = strings.Cut(ansi.Strip(p.renderFrame("", FrameInfo{}, "/pods", tt.width, 6, true, false)), "\n")
		if strings.Contains(top, "both panels") {
			t.Errorf("width %d: a removed hint still shows: %q", tt.width, top)
		}
	}
}

// The labels hook fills the outer bottom border; quick search takes its
// place and the hook is not called.
func TestBottomBorderLabels(t *testing.T) {
	ctx := t.Context()
	calls := 0
	list := &searchList{names: []string{"api", "web"}}
	p := New(Hooks{Labels: func(dash string, offset, room int, status string) string {
		calls++
		if offset != 1 || status != "List" {
			t.Errorf("Labels(offset %d, status %q), want 1 and %q", offset, status, "List")
		}
		return dash + " ctx : ns "
	}})
	p.RegisterMode(ModeList, "List", func() Widget { return list })
	lines := strings.Split(ansi.Strip(p.Render(ctx, 40, 8, true)), "\n")
	if bottom := lines[len(lines)-1]; !strings.HasPrefix(bottom, "└─ ctx : ns ") || calls != 1 {
		t.Fatalf("bottom border %q after %d calls, want the labels once", bottom, calls)
	}
	if !p.StartQuickSearch(ctx) {
		t.Fatal("quick search did not start")
	}
	p.QuickSearchKey(ctx, tea.KeyPressMsg{Code: 'w', Text: "w"})
	lines = strings.Split(ansi.Strip(p.Render(ctx, 40, 8, true)), "\n")
	if bottom := lines[len(lines)-1]; !strings.Contains(bottom, "Search: w_") || strings.Contains(bottom, "ctx") || calls != 1 {
		t.Fatalf("bottom border %q after %d calls, want the search instead of the labels", bottom, calls)
	}
}

type footerStub struct {
	footer string
}

func (f *footerStub) Init(context.Context) tea.Cmd                    { return nil }
func (f *footerStub) Update(context.Context, tea.Msg) (tea.Cmd, bool) { return nil, false }
func (f *footerStub) View(context.Context, Frame) tea.View {
	return tea.NewView(f.footer)
}
func (f *footerStub) SetFocus(context.Context, bool)     {}
func (f *footerStub) Teardown(context.Context)           {}
func (f *footerStub) Footer(context.Context, int) string { return f.footer }
func (f *footerStub) FrameInfo(context.Context, FrameInfoRequest) FrameInfo {
	return FrameInfo{}
}

type sizingWidget struct {
	info FrameInfo
	last Size
}

func (s *sizingWidget) Init(context.Context) tea.Cmd { return nil }
func (s *sizingWidget) Update(_ context.Context, msg tea.Msg) (tea.Cmd, bool) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		s.last = Size{Width: ws.Width, Height: ws.Height}
		return nil, true
	}
	return nil, false
}
func (s *sizingWidget) View(_ context.Context, frame Frame) tea.View {
	lines := make([]string, max(1, frame.Size.Height))
	for i := range lines {
		lines[i] = "x"
	}
	return tea.NewView(strings.Join(lines, "\n"))
}
func (s *sizingWidget) SetFocus(context.Context, bool) {}
func (s *sizingWidget) Teardown(context.Context)       {}
func (s *sizingWidget) FrameInfo(context.Context, FrameInfoRequest) FrameInfo {
	return s.info
}
