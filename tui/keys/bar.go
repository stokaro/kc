package keys

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/styles"
)

// Slot is one key of a key bar: the key as the bar shows it, and its
// label. mc shows a function key by its number, right-aligned in two
// columns (" 1" to "10"), and other keys by name, such as " C-o". The
// label of a slot that is not enabled is grayed out; a slot with an empty
// label is an empty slot, as F6 is under mc's panels.
type Slot struct {
	Key     string
	Label   string
	Enabled bool
}

// Bar is a row of key slots, such as the function key bar under mc's
// panels: the marker of a pending prefix at the left, then the slots
// spread over the rest of the row in slots of (almost) equal width.
// Render and At use the same layout, so a click maps to the slot drawn
// under it.
type Bar struct {
	Slots []Slot
	// Prefix is the marker of a prefix that waits for its key, such as
	// "Esc-" (see Prefixes.Marker); "" draws no marker.
	Prefix string
}

// Render draws the bar width cells wide: the marker, then each slot with
// its key on black and its label filling the rest of the slot. It returns
// "" for a bar without slots.
func (b Bar) Render(width int) string {
	mw := MarkerWidth(b.Prefix, width)
	if mw == 0 {
		return renderSlots(b.Slots, width)
	}
	return Marker(b.Prefix, width) + renderSlots(b.Slots, width-mw)
}

// At returns the index of the slot under column x of the bar drawn width
// cells wide, or -1 for the marker and for a column outside the slots.
func (b Bar) At(width, x int) int {
	mw := MarkerWidth(b.Prefix, width)
	return slotAt(len(b.Slots), width-mw, x-mw)
}

// Starts splits width into n slots of (almost) equal width, the way mc
// spreads its button bar across the screen. The result holds n+1
// offsets; slot i covers the columns from starts[i] up to starts[i+1].
func Starts(n, width int) []int {
	starts := make([]int, n+1)
	if n == 0 {
		return starts
	}
	for i := 0; i <= n; i++ {
		starts[i] = width * i / n
	}
	return starts
}

// RenderAt draws slots into the slots that starts gives (n+1 offsets, as
// Starts returns them), for a bar with a layout of its own: the key on
// black, the label filling the rest of the slot. Slots past the last
// offset are left out.
func RenderAt(slots []Slot, starts []int) string {
	var b strings.Builder
	for i, s := range slots {
		if i+1 >= len(starts) {
			break
		}
		width := starts[i+1] - starts[i]
		key := truncate(s.Key, width)
		b.WriteString(styles.FunctionBarKeyStyle.Render(key))
		labelWidth := width - lipgloss.Width(key)
		if labelWidth <= 0 {
			continue
		}
		style := styles.FunctionBarLabelStyle
		if !s.Enabled && strings.TrimSpace(s.Label) != "" {
			style = styles.FunctionBarDisabledStyle
		}
		b.WriteString(style.Width(labelWidth).Render(truncate(s.Label, labelWidth)))
	}
	return b.String()
}

// markerStyle draws a pending prefix in front of the slots, in the bright
// yellow of the menu bar's hotkeys, so that it stands out from them.
var markerStyle = lipgloss.NewStyle().Background(lipgloss.Black).Foreground(lipgloss.BrightYellow).Bold(true)

// MarkerWidth is the number of cells the marker of prefix takes at the
// left of a bar width cells wide: the prefix with a space on each side,
// at most width. It is 0 for "".
func MarkerWidth(prefix string, width int) int {
	if prefix == "" {
		return 0
	}
	return min(lipgloss.Width(prefix)+2, max(0, width))
}

// Marker draws the marker of prefix as the start of a bar width cells
// wide, in MarkerWidth(prefix, width) cells. It returns "" for "".
func Marker(prefix string, width int) string {
	mw := MarkerWidth(prefix, width)
	if mw == 0 {
		return ""
	}
	return markerStyle.Render(truncate(" "+prefix+" ", mw))
}

func renderSlots(slots []Slot, width int) string {
	if width <= 0 || len(slots) == 0 {
		return ""
	}
	return RenderAt(slots, Starts(len(slots), width))
}

// slotAt returns the index of the slot under column x of n slots spread
// over width, or -1.
func slotAt(n, width, x int) int {
	starts := Starts(n, width)
	for i := range n {
		if x >= starts[i] && x < starts[i+1] {
			return i
		}
	}
	return -1
}

// truncate cuts s to at most width cells, whole characters only.
func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width {
			break
		}
		w += rw
		b.WriteRune(r)
	}
	return b.String()
}
