// Package menubar implements a pull-down menu bar like the one Midnight
// Commander opens with F9: a one-line bar of menu titles on the top screen
// row and a framed drop-down under the selected title.
//
// The bar holds no knowledge of the application. Callers describe menus as
// data (a slice of Menu, each with Items) and attach a Run function to each
// item. The bar handles keys and mouse events, and runs the chosen item.
//
// A program keeps a Bar in its model and opens it with Open on F9, or with
// OpenAt to drop a menu down at once. While IsOpen reports true, the
// program sends every key to HandleKey and every mouse event to
// HandleMouse, and returns the command they give back: the bar consumes
// them all and closes itself when an item runs or the user leaves it. In
// View the program draws RenderBar on the top row and RenderDropdown over
// the screen at DropdownBounds. SetWidth and SetHeight follow a resize.
// RenderTitles and TitleIndex draw and hit-test the bar row while the bar
// is closed, for a program that keeps the row on screen.
//
// Labels and titles mark their hotkey with "&", as in mc.
package menubar

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Item is one entry of a drop-down menu.
//
// An Item with an empty Label is a separator. An Item with Disabled set or
// without Run is drawn dim and cannot be chosen.
type Item struct {
	// Label is the entry text. A '&' marks the next letter as the hotkey,
	// as in mc ("&View" has hotkey 'v'); "&&" is a literal '&'.
	Label string
	// Shortcut is the key that runs the same action outside the menu, in mc
	// notation ("F3", "C-u", "M-c"). It is drawn aligned to the right.
	Shortcut string
	// Checked draws a mark in front of the label, as for the current
	// listing mode.
	Checked bool
	// Disabled dims the entry.
	Disabled bool
	// Run executes the action. The bar is closed before Run is called.
	Run func() tea.Cmd
}

// Separator returns a separator item.
func Separator() Item { return Item{} }

// IsSeparator reports whether the item is a separator.
func (it Item) IsSeparator() bool { return it.Label == "" }

// Selectable reports whether the item can be highlighted and chosen.
func (it Item) Selectable() bool {
	return !it.IsSeparator() && !it.Disabled && it.Run != nil
}

// Hotkey returns the lower-cased hotkey letter of the label, or 0.
func (it Item) Hotkey() rune { return hotkey(it.Label) }

// Text returns the label without hotkey marks.
func (it Item) Text() string { text, _ := splitLabel(it.Label); return text }

// Menu is one title of the bar with its drop-down entries.
type Menu struct {
	// Title is drawn on the bar; '&' marks the hotkey letter.
	Title string
	Items []Item
}

// Hotkey returns the lower-cased hotkey letter of the title, or 0.
func (m Menu) Hotkey() rune { return hotkey(m.Title) }

// Bar is the state of the menu bar. The zero value is a closed bar.
type Bar struct {
	menus []Menu
	open  bool
	// dropped is set while the drop-down of the selected menu is shown.
	dropped bool
	cur     int // index of the selected menu
	sel     int // index of the highlighted item in the current menu, or -1
	// pressed is the item a mouse button went down on; the item runs when
	// the button is released over it.
	pressed int
	width   int
	// height, when above zero, is the screen height: a drop-down with
	// more entries than fit under the bar shows a part of them and
	// scrolls with the highlight (see SetHeight).
	height int
	// top is the index of the first entry the drop-down shows.
	top int
	// anchor, when above zero, is the column after the right edge of the
	// drop-down, which then hangs there instead of under its title (see
	// OpenAnchored).
	anchor int
}

// Open shows the bar with menus and highlights the title that was selected
// the last time the bar was open (the first one initially), as mc does.
// No menu is dropped down yet: a title hotkey, Enter or Down does that.
func (b *Bar) Open(menus []Menu, width int) {
	b.open = len(menus) > 0
	b.menus = menus
	b.width = width
	b.dropped = false
	b.pressed = -1
	if b.open {
		b.selectMenu(min(max(b.cur, 0), len(menus)-1))
	}
}

// OpenAt shows the bar with menus and drops down menu i.
func (b *Bar) OpenAt(menus []Menu, width, i int) {
	b.cur = i
	b.Open(menus, width)
	b.dropped = b.open
}

// OpenAnchored drops down menu i as a pop-up under a cell the caller
// draws on the bar row, rather than under the menu's title: the
// drop-down's right edge is at column end (exclusive), shifted to fit the
// screen. The bar row is not drawn while it is anchored (see Anchored),
// so the caller's cell stays in view above it. Keys, hotkeys and the
// mouse work as in any drop-down; moving to another menu with Left,
// Right or its title drops that one down under its title as usual.
func (b *Bar) OpenAnchored(menus []Menu, width, i, end int) {
	b.OpenAt(menus, width, i)
	if b.open {
		b.anchor = max(1, end)
	}
}

// Anchored reports whether the drop-down hangs under the caller's cell
// (OpenAnchored), so the caller's bar row stays on screen.
func (b *Bar) Anchored() bool { return b.Dropped() && b.anchor > 0 }

// Close hides the bar. The selected menu is remembered for the next Open.
func (b *Bar) Close() {
	b.open = false
	b.dropped = false
	b.pressed = -1
}

// Dropped reports whether the drop-down of the selected menu is shown.
func (b *Bar) Dropped() bool { return b.open && b.dropped }

// IsOpen reports whether the bar is shown.
func (b *Bar) IsOpen() bool { return b.open }

// SetWidth sets the screen width the bar is laid out for.
func (b *Bar) SetWidth(width int) { b.width = width }

// SetHeight sets the screen height the drop-down must fit in. A menu with
// more entries than fit between the bar row and the bottom of the screen
// shows as many as fit and scrolls to keep the highlight in view; 0 means
// no limit.
func (b *Bar) SetHeight(height int) {
	b.height = height
	b.follow()
}

// Current returns the index of the selected menu.
func (b *Bar) Current() int { return b.cur }

// Selected returns the index of the highlighted item, or -1.
func (b *Bar) Selected() int { return b.sel }

// selectMenu highlights menu i, which drops down under its title.
func (b *Bar) selectMenu(i int) {
	b.cur = i
	b.sel = b.nextSelectable(-1, 1)
	b.pressed = -1
	b.anchor = 0
	b.top = 0
}

// dropdownY is the screen row of the drop-down's top frame line: under the
// bar row.
const dropdownY = 1

// rows returns how many entries of the current menu the drop-down shows:
// all of them, or as many as fit between the bar row and the bottom of the
// screen, frame included.
func (b *Bar) rows() int {
	n := len(b.items())
	if b.height <= 0 || n == 0 {
		return n
	}
	return max(1, min(n, b.height-dropdownY-2))
}

// first returns the index of the first entry the drop-down shows: top,
// moved so that the highlighted entry is in view. The first and last
// selectable entries bring the start or the end of the menu into view, so
// separators and gray entries there are not left hidden.
func (b *Bar) first() int {
	n, rows := len(b.items()), b.rows()
	if rows >= n {
		return 0
	}
	top := min(max(b.top, 0), n-rows)
	switch {
	case b.sel < 0:
	case b.sel == b.nextSelectable(-1, 1):
		top = 0
	case b.sel == b.nextSelectable(n, -1):
		top = n - rows
	case b.sel < top:
		top = b.sel
	case b.sel >= top+rows:
		top = b.sel - rows + 1
	}
	return top
}

// follow scrolls the drop-down to keep the highlighted entry in view.
func (b *Bar) follow() { b.top = b.first() }

// Items returns the entries of the selected menu, or nil when the bar is
// closed.
func (b *Bar) Items() []Item { return b.items() }

func (b *Bar) items() []Item {
	if !b.open || b.cur < 0 || b.cur >= len(b.menus) {
		return nil
	}
	return b.menus[b.cur].Items
}

// nextSelectable returns the first selectable item after from in direction
// dir (1 or -1), wrapping around, or -1 when there is none.
func (b *Bar) nextSelectable(from, dir int) int {
	items := b.items()
	n := len(items)
	if n == 0 {
		return -1
	}
	i := from
	for range n {
		i = (i + dir + n) % n
		if items[i].Selectable() {
			return i
		}
	}
	return -1
}

// HandleKey processes a key while the bar is open. Every key is consumed.
// The returned command is the result of the item that ran, if any.
func (b *Bar) HandleKey(msg tea.KeyPressMsg) tea.Cmd {
	defer b.follow()
	return b.handleKey(msg)
}

func (b *Bar) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if !b.open {
		return nil
	}
	n := len(b.menus)
	if !b.dropped {
		switch msg.String() {
		case "esc", "f9", "f10", "ctrl+c", "ctrl+g":
			b.Close()
		case "left", "shift+tab":
			b.selectMenu((b.cur - 1 + n) % n)
		case "right", "tab":
			b.selectMenu((b.cur + 1) % n)
		case "down", "enter", "space":
			b.dropped = true
		default:
			if i := b.menuByHotkey(msg); i >= 0 {
				b.selectMenu(i)
				b.dropped = true
			}
		}
		return nil
	}
	switch msg.String() {
	case "esc", "f9", "f10", "ctrl+c", "ctrl+g":
		b.Close()
	case "left", "shift+tab":
		b.selectMenu((b.cur - 1 + n) % n)
	case "right", "tab":
		b.selectMenu((b.cur + 1) % n)
	case "up":
		b.sel = b.nextSelectable(b.sel, -1)
	case "down":
		b.sel = b.nextSelectable(b.sel, 1)
	case "home", "pgup":
		b.sel = b.nextSelectable(-1, 1)
	case "end", "pgdown":
		b.sel = b.nextSelectable(len(b.items()), -1)
	case "enter", "space":
		return b.run(b.sel)
	default:
		return b.hotkey(msg)
	}
	return nil
}

// hotkey picks an item of the dropped-down menu by its hotkey and runs it;
// failing that, or with Meta held, it drops down the menu with that title
// hotkey.
func (b *Bar) hotkey(msg tea.KeyPressMsg) tea.Cmd {
	want, alt := keyLetter(msg)
	if want == 0 {
		return nil
	}
	if !alt {
		for i, it := range b.items() {
			if it.Selectable() && it.Hotkey() == want {
				return b.run(i)
			}
		}
	}
	if i := b.menuByHotkey(msg); i >= 0 {
		b.selectMenu(i)
	}
	return nil
}

// menuByHotkey returns the menu whose title hotkey the key is, or -1.
func (b *Bar) menuByHotkey(msg tea.KeyPressMsg) int {
	want, _ := keyLetter(msg)
	if want == 0 {
		return -1
	}
	for i, m := range b.menus {
		if m.Hotkey() == want {
			return i
		}
	}
	return -1
}

// keyLetter returns the lower-cased character of a plain, shifted or Meta
// key, and whether Meta was held; 0 for other keys.
func keyLetter(msg tea.KeyPressMsg) (rune, bool) {
	key := msg.Key()
	if key.Mod&^(tea.ModShift|tea.ModAlt) != 0 {
		return 0, false
	}
	r := key.Code
	if rs := []rune(key.Text); len(rs) == 1 {
		r = rs[0]
	} else if key.Text != "" {
		return 0, false
	}
	if !unicode.IsPrint(r) || unicode.IsSpace(r) {
		return 0, false
	}
	return unicode.ToLower(r), key.Mod&tea.ModAlt != 0
}

// run closes the bar and runs item i when it can be chosen.
func (b *Bar) run(i int) tea.Cmd {
	items := b.items()
	if i < 0 || i >= len(items) || !items[i].Selectable() {
		return nil
	}
	it := items[i]
	b.Close()
	return it.Run()
}

// HandleMouse processes a mouse event while the bar is open. Every event is
// consumed: a click on a title drops that menu down, a click on an item runs
// it when the button is released over it, and a click anywhere else closes
// the bar. The wheel over the drop-down moves the highlight (see wheel).
func (b *Bar) HandleMouse(msg tea.MouseMsg) tea.Cmd {
	defer b.follow()
	return b.handleMouse(msg)
}

func (b *Bar) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if !b.open {
		return nil
	}
	m := msg.Mouse()
	if _, wheel := msg.(tea.MouseWheelMsg); wheel {
		b.wheel(m)
		return nil
	}
	if m.Button != tea.MouseLeft {
		return nil
	}
	switch msg.(type) {
	case tea.MouseClickMsg:
		if m.Y == 0 {
			if i := b.TitleAt(m.X); i >= 0 {
				if i == b.cur && b.dropped && b.anchor == 0 {
					b.Close()
				} else {
					b.selectMenu(i)
					b.dropped = true
				}
				return nil
			}
			b.Close()
			return nil
		}
		if i := b.ItemAt(m.X, m.Y); i >= 0 {
			if b.items()[i].Selectable() {
				b.sel = i
				b.pressed = i
			}
			return nil
		}
		if x, y, w, h := b.DropdownBounds(); m.X >= x && m.X < x+w && m.Y >= y && m.Y < y+h {
			// The frame or a separator: keep the menu open.
			return nil
		}
		b.Close()
	case tea.MouseReleaseMsg:
		pressed := b.pressed
		b.pressed = -1
		if i := b.ItemAt(m.X, m.Y); i >= 0 && i == pressed {
			return b.run(i)
		}
	}
	return nil
}

// wheel moves the highlight of the dropped-down menu one selectable item up
// or down, skipping separators and disabled items, as Up and Down do. It
// stops at the first and last item instead of wrapping, so spinning the
// wheel does not cycle the menu. Only the pointer over the drop-down counts;
// the wheel never runs an item, and it drops a pending press so that the
// release that follows does not run the item the highlight left.
func (b *Bar) wheel(m tea.Mouse) {
	var dir int
	switch m.Button {
	case tea.MouseWheelUp:
		dir = -1
	case tea.MouseWheelDown:
		dir = 1
	default:
		return
	}
	x, y, w, h := b.DropdownBounds()
	if !b.Dropped() || m.X < x || m.X >= x+w || m.Y < y || m.Y >= y+h {
		return
	}
	b.pressed = -1
	items := b.items()
	for i := b.sel + dir; i >= 0 && i < len(items); i += dir {
		if items[i].Selectable() {
			b.sel = i
			return
		}
	}
}

// Layout of the bar, as in mc: titles start at column 1, each drawn as
// " Title " with three columns between them.
const (
	barStartX = 1
	barGap    = 3
)

// titleCell returns the start column and width of the cell of title i.
func (b *Bar) titleCell(i int) (x, width int) {
	x = barStartX
	for j := range i {
		x += titleWidth(b.menus[j].Title) + barGap
	}
	return x, titleWidth(b.menus[i].Title)
}

func titleWidth(title string) int {
	text, _ := splitLabel(title)
	return ansi.StringWidth(text) + 2
}

// TitleAt returns the index of the menu title under column x on the bar
// row, or -1.
func (b *Bar) TitleAt(x int) int {
	for i := range b.menus {
		start, w := b.titleCell(i)
		if x >= start && x < start+w {
			return i
		}
	}
	return -1
}

// dropdownSize returns the outer width and height of the drop-down of the
// current menu, frame included.
func (b *Bar) dropdownSize() (w, h, shortW int) {
	items := b.items()
	labelW := 0
	for _, it := range items {
		labelW = max(labelW, ansi.StringWidth(it.Text()))
		shortW = max(shortW, ansi.StringWidth(it.Shortcut))
	}
	gap := 0
	if shortW > 0 {
		gap = 2
	}
	// mark column + label + gap + shortcut + right pad
	inner := 1 + labelW + gap + shortW + 1
	return inner + 2, b.rows() + 2, shortW
}

// DropdownBounds returns the screen rectangle of the drop-down, frame
// included. The drop-down hangs under its title, or ends at the anchor
// column of OpenAnchored, and is shifted left when it would run past the
// right edge of the screen.
//
//revive:disable-next-line:function-result-limit a rectangle is four named coordinates
func (b *Bar) DropdownBounds() (x, y, w, h int) {
	if !b.Dropped() || len(b.menus) == 0 {
		return 0, 0, 0, 0
	}
	w, h, _ = b.dropdownSize()
	if b.anchor > 0 {
		x = b.anchor - w
	} else {
		x, _ = b.titleCell(b.cur)
		x--
	}
	if b.width > 0 && x+w > b.width {
		x = b.width - w
	}
	return max(0, x), dropdownY, w, h
}

// ItemAt returns the index of the drop-down item under (x, y), or -1. Frame
// cells do not count; separators do.
func (b *Bar) ItemAt(x, y int) int {
	if !b.Dropped() {
		return -1
	}
	bx, by, w, h := b.DropdownBounds()
	if x <= bx || x >= bx+w-1 || y <= by || y >= by+h-1 {
		return -1
	}
	return b.first() + y - by - 1
}

// hotkey returns the lower-cased letter after the first single '&'.
func hotkey(label string) rune {
	_, i := splitLabel(label)
	if i < 0 {
		return 0
	}
	text, _ := splitLabel(label)
	return unicode.ToLower([]rune(text)[i])
}

// splitLabel removes the hotkey marks from label and returns the plain
// text and the rune index of the hotkey letter in it, or -1.
func splitLabel(label string) (string, int) {
	var b strings.Builder
	hot := -1
	runes := []rune(label)
	n := 0
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '&' && i+1 < len(runes) {
			i++
			r = runes[i]
			if r != '&' && hot < 0 {
				hot = n
			}
		}
		b.WriteRune(r)
		n++
	}
	return b.String(), hot
}
