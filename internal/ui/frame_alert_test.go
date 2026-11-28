package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
)

// The alert of a frame sits at the right end of the top border, after the
// path. A narrow panel draws the longest form that fits beside the path,
// and none rather than a cut one.
func TestFrameAlertInTheTopBorder(t *testing.T) {
	t.Parallel()
	forms := []string{"unreachable since 15:04:05, retrying", "unreachable since 15:04:05", "unreachable"}
	tests := []struct {
		name  string
		width int
		title string
		want  string // the form drawn; "" for none
	}{
		{name: "the whole text", width: 60, title: "/pods", want: forms[0]},
		{name: "80 columns keep the time", width: 40, title: "/pods", want: forms[1]},
		{name: "a long path keeps a third", width: 40, title: "/customresourcedefinitions", want: forms[2]},
		{name: "too narrow for any", width: 16, title: "/pods", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := NewPanel("left")
			frame := p.renderFrame(strings.Repeat(" ", 10), panelcontent.FrameInfo{Alert: forms}, tt.title, tt.width, 6, true, false)
			top, _, _ := strings.Cut(frame, "\n")
			plain := ansi.Strip(top)
			if w := lipgloss.Width(top); w != tt.width {
				t.Fatalf("top border is %d columns, want %d: %q", w, tt.width, plain)
			}
			if tt.want == "" {
				if strings.Contains(plain, "unreachable") {
					t.Fatalf("top border %q shows an alert that does not fit", plain)
				}
				return
			}
			if !strings.Contains(plain, " "+tt.want+" ──┐") {
				t.Fatalf("top border %q, want the alert %q", plain, tt.want)
			}
			if strings.Contains(plain, tt.want+",") {
				t.Fatalf("top border %q shows a longer form than %q", plain, tt.want)
			}
		})
	}
}

// An alert and the type mark share the top border; the alert comes first.
func TestFrameAlertBeforeTheTypeMark(t *testing.T) {
	t.Parallel()
	p := NewPanel("left")
	p.SetTypeMark("outside Work")
	frame := p.renderFrame(strings.Repeat(" ", 10), panelcontent.FrameInfo{Alert: []string{"unreachable"}}, "/leases", 60, 6, true, false)
	top, _, _ := strings.Cut(frame, "\n")
	if plain := ansi.Strip(top); !strings.Contains(plain, " unreachable ─ outside Work ──┐") {
		t.Fatalf("top border = %q", plain)
	}
}
