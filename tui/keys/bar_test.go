package keys_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/styles"
)

// functionKeys is a bar of F1 to F10 as mc draws it under the panels.
func functionKeys(labels ...string) []keys.Slot {
	slots := make([]keys.Slot, len(labels))
	for i, label := range labels {
		slots[i] = keys.Slot{Key: fmt.Sprintf("%2d", i+1), Label: label, Enabled: true}
	}
	return slots
}

func TestStarts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		n, width int
		want     []int
	}{
		{n: 0, width: 80, want: []int{0}},
		{n: 1, width: 80, want: []int{0, 80}},
		{n: 3, width: 10, want: []int{0, 3, 6, 10}},
		{n: 4, width: 2, want: []int{0, 0, 1, 1, 2}},
	}
	for _, tc := range tests {
		if got := keys.Starts(tc.n, tc.width); !slices.Equal(got, tc.want) {
			t.Errorf("Starts(%d, %d) = %v, want %v", tc.n, tc.width, got, tc.want)
		}
	}
}

// A click at the first and the last column of a slot maps to the slot
// that Render drew there, with and without a prefix marker, and the bar
// fills the row.
func TestBarClicksHitTheSlotDrawn(t *testing.T) {
	t.Parallel()
	slots := functionKeys("Help", "Menu", "View", "Edit", "Copy", "", "Mkdir", "Delete", "PullDn", "Quit")
	for _, prefix := range []string{"", "Esc-", "C-x-"} {
		for _, width := range []int{80, 97, 120, 203} {
			bar := keys.Bar{Slots: slots, Prefix: prefix}
			view := bar.Render(width)
			if got := lipgloss.Width(view); got != width {
				t.Fatalf("prefix %q, width %d: the bar is %d cells wide", prefix, width, got)
			}
			plain := []rune(ansi.Strip(view))
			mw := keys.MarkerWidth(prefix, width)
			if got := string(plain[:mw]); prefix != "" && got != " "+prefix+" " {
				t.Fatalf("prefix %q, width %d: the bar starts with %q", prefix, width, got)
			}
			starts := keys.Starts(len(slots), width-mw)
			for i, s := range slots {
				first, last := mw+starts[i], mw+starts[i+1]-1
				if got := bar.At(width, first); got != i {
					t.Errorf("prefix %q, width %d: a click at the start of slot %d maps to %d", prefix, width, i, got)
				}
				if got := bar.At(width, last); got != i {
					t.Errorf("prefix %q, width %d: a click at the end of slot %d maps to %d", prefix, width, i, got)
				}
				// A slot too narrow for its label cuts it.
				want := s.Key + s.Label
				want = want[:min(len(want), last+1-first)]
				if got := strings.TrimRight(string(plain[first:last+1]), " "); got != want {
					t.Errorf("prefix %q, width %d: slot %d shows %q, want %q", prefix, width, i, got, want)
				}
			}
			outside := []int{-1, width}
			if mw > 0 {
				// The marker is no slot.
				outside = append(outside, 0, mw-1)
			}
			for _, x := range outside {
				if got := bar.At(width, x); got != -1 {
					t.Errorf("prefix %q, width %d: a click at column %d maps to slot %d", prefix, width, x, got)
				}
			}
		}
	}
}

func TestBarRenderStyles(t *testing.T) {
	t.Parallel()
	bar := keys.Bar{Slots: []keys.Slot{
		{Key: " 1", Label: "Help", Enabled: true},
		{Key: " 2", Label: "Menu"},
		{Key: " 3"},
	}}
	view := bar.Render(30)
	for _, want := range []string{
		styles.FunctionBarKeyStyle.Render(" 1") + styles.FunctionBarLabelStyle.Width(8).Render("Help"),
		styles.FunctionBarKeyStyle.Render(" 2") + styles.FunctionBarDisabledStyle.Width(8).Render("Menu"),
		// An empty slot is not grayed out.
		styles.FunctionBarKeyStyle.Render(" 3") + styles.FunctionBarLabelStyle.Width(8).Render(""),
	} {
		if !strings.Contains(view, want) {
			t.Errorf("the bar lacks %q:\n%q", want, view)
		}
	}
	if got := (keys.Bar{}).Render(80); got != "" {
		t.Errorf("a bar without slots draws %q", got)
	}
	if got := (keys.Bar{Slots: bar.Slots}).Render(0); got != "" {
		t.Errorf("a bar 0 cells wide draws %q", got)
	}
}

// A slot narrower than its key shows the start of the key and no label,
// and slots past the offsets are left out.
func TestRenderAtCutsAndLeavesOut(t *testing.T) {
	t.Parallel()
	slots := []keys.Slot{
		{Key: " C-o", Label: "Return to panels", Enabled: true},
		{Key: "10", Label: "Quit", Enabled: true},
		{Key: " 9", Label: "PullDn", Enabled: true},
	}
	got := ansi.Strip(keys.RenderAt(slots, []int{0, 2, 8}))
	if want := " C10Quit"; got != want {
		t.Errorf("RenderAt = %q, want %q", got, want)
	}
}

func TestMarker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		prefix    string
		width     int
		wantWidth int
		wantPlain string
	}{
		{prefix: "", width: 80, wantWidth: 0, wantPlain: ""},
		{prefix: "Esc-", width: 80, wantWidth: 6, wantPlain: " Esc- "},
		{prefix: "C-x-", width: 80, wantWidth: 6, wantPlain: " C-x- "},
		{prefix: "Esc-", width: 3, wantWidth: 3, wantPlain: " Es"},
		{prefix: "Esc-", width: 0, wantWidth: 0, wantPlain: ""},
	}
	for _, tc := range tests {
		if got := keys.MarkerWidth(tc.prefix, tc.width); got != tc.wantWidth {
			t.Errorf("MarkerWidth(%q, %d) = %d, want %d", tc.prefix, tc.width, got, tc.wantWidth)
		}
		if got := ansi.Strip(keys.Marker(tc.prefix, tc.width)); got != tc.wantPlain {
			t.Errorf("Marker(%q, %d) = %q, want %q", tc.prefix, tc.width, got, tc.wantPlain)
		}
	}
	if got := keys.Marker("", 80); got != "" {
		t.Errorf("Marker without a prefix draws %q", got)
	}
}
