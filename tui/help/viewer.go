package help

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/dialog"
	uistyles "github.com/stokaro/kc/tui/styles"
)

// Like mc's help window, the text wraps at a fixed width however wide the
// terminal is, and the program centers the window around it.
const (
	// MaxTextWidth is the widest the text gets.
	MaxTextWidth = 76
	// padX is the blank columns between the window's frame and the text.
	padX = 1
	// WindowWidth is the widest window the viewer needs: the text, its
	// padding and a frame of one column on each side.
	WindowWidth = MaxTextWidth + 2*padX + 2
)

// Link markers: a page's links reach glamour as their text between these
// two private-use runes, so the rendered lines say where each link went.
const (
	linkOpen  = ""
	linkClose = ""
)

// mc's help colors: a link is black on cyan, the selected link white on
// blue.
var (
	linkStyle    = lipgloss.NewStyle().Background(lipgloss.Cyan).Foreground(lipgloss.Black)
	linkSelStyle = lipgloss.NewStyle().Background(lipgloss.Blue).Foreground(lipgloss.BrightWhite)
)

// linkSpan is the part of a link on one rendered line: columns
// [start, end) of the text, padding not counted.
type linkSpan struct{ line, start, end int }

// pageLink is a link to another page; a link that wraps has a span per line.
type pageLink struct {
	target ID
	spans  []linkSpan
}

// visit is a page in the Prev history, with where the reader was. md
// holds a page that has no file, such as search results.
type visit struct {
	page   ID
	md     string
	scroll int
	focus  int
}

// Viewer shows the pages of a book in a window, as mc's help does. Tab
// moves between links, Enter follows one, F3 goes back, F2 opens the
// index, F1 the page about the help itself, F7 searches every page and
// F10 closes the window. It is a tea.Model; the program draws its View
// inside a frame and passes it the keys and mouse events while the window
// is open.
type Viewer struct {
	book *Book
	page ID
	back []visit
	md   string
	// query is the input line F7 opens on the last row of the window,
	// while searching is true. It keeps the last text, selected.
	query     dialog.Field
	searching bool
	lines     []string
	links     []pageLink
	focus     int // index into links, -1 for none
	width     int // the content area inside the frame
	height    int
	scroll    int
	wrap      int // the text width lines were rendered for
	// close hides the window; F10 calls it. Esc belongs to the window
	// around the viewer, see HandleEscape.
	close func() tea.Cmd
}

// FooterHint is a function key of the viewer's key bar and whether it
// does something now.
type FooterHint struct {
	Key     string
	Label   string
	Enabled bool
}

// NewViewer returns a viewer of book showing page, or the index when book
// has no such page.
func NewViewer(book *Book, page ID) *Viewer {
	v := &Viewer{book: book, focus: -1, query: dialog.NewInput(dialog.Normal(), "")}
	v.show(page)
	return v
}

// SetClose sets what F10 calls to close the window.
func (v *Viewer) SetClose(f func() tea.Cmd) { v.close = f }

// Init implements tea.Model.
func (v *Viewer) Init() tea.Cmd { return nil }

// Page returns the page shown.
func (v *Viewer) Page() ID { return v.page }

// Open shows page; F3 returns to the page shown before.
func (v *Viewer) Open(page ID) {
	if page == v.page {
		return
	}
	v.remember()
	v.show(page)
}

// remember puts the page shown on the Prev history.
func (v *Viewer) remember() {
	if v.page == "" {
		return
	}
	last := visit{page: v.page, scroll: v.scroll, focus: v.focus}
	if _, ok := v.book.Lookup(v.page); !ok || v.page == SearchID {
		last.md = v.md
	}
	v.back = append(v.back, last)
}

// Reset shows page with an empty history, as on a fresh F1.
func (v *Viewer) Reset(page ID) {
	v.back = nil
	v.page = ""
	v.searching = false
	v.show(page)
}

func (v *Viewer) show(page ID) {
	p, ok := v.book.Lookup(page)
	if !ok {
		p, _ = v.book.Lookup(Index)
		page = Index
	}
	v.showMarkdown(page, p.Markdown)
}

// showMarkdown shows md as the page named page.
func (v *Viewer) showMarkdown(page ID, md string) {
	v.page = page
	v.md = md
	v.scroll = 0
	v.wrap = 0
	v.render()
	v.focus = -1
	if len(v.links) > 0 {
		v.focus = 0
	}
}

// Back returns to the previous page; it reports false when there is none.
func (v *Viewer) Back() bool {
	if len(v.back) == 0 {
		return false
	}
	prev := v.back[len(v.back)-1]
	v.back = v.back[:len(v.back)-1]
	if prev.md != "" {
		v.showMarkdown(prev.page, prev.md)
	} else {
		v.show(prev.page)
	}
	v.scroll = prev.scroll
	v.focus = min(prev.focus, len(v.links)-1)
	v.clampScroll()
	return true
}

// SetDimensions applies the content area inside the frame.
func (v *Viewer) SetDimensions(w, h int) {
	v.width = max(0, w)
	v.height = max(0, h)
	v.render()
	v.clampScroll()
}

// TextWidth returns the width the text wraps at.
func (v *Viewer) TextWidth() int {
	if v.width <= 0 {
		return MaxTextWidth
	}
	return max(1, min(MaxTextWidth, v.width-2*padX))
}

func (v *Viewer) render() {
	wrap := v.TextWidth()
	if wrap == v.wrap && v.lines != nil {
		return
	}
	v.wrap = wrap
	v.lines, v.links = renderPage(v.md, wrap)
}

// glamourStyle is the light glamour style on the dialog colors, with
// no margin: the viewer pads the text itself.
func glamourStyle() gansi.StyleConfig {
	style := styles.LightStyleConfig
	bg := uistyles.ColorModalBg
	fg := uistyles.ColorModalFg
	style.Document.StylePrimitive.BackgroundColor = new(bg)
	style.Document.StylePrimitive.Color = new(fg)
	style.Document.Margin = new(uint(0))
	style.Paragraph.StylePrimitive.BackgroundColor = new(bg)
	style.Paragraph.StylePrimitive.Color = new(fg)
	style.List.StyleBlock.StylePrimitive.BackgroundColor = new(bg)
	style.List.StyleBlock.StylePrimitive.Color = new(fg)
	style.BlockQuote.StylePrimitive.BackgroundColor = new(bg)
	style.BlockQuote.StylePrimitive.Color = new(fg)
	// Section headings in bold without the "##" marks, as mc's help.
	for _, h := range []*gansi.StyleBlock{&style.H2, &style.H3, &style.H4, &style.H5, &style.H6} {
		h.StylePrimitive.Prefix = ""
		h.StylePrimitive.Bold = new(true)
		h.StylePrimitive.Color = new(uistyles.ColorModalTitle)
	}
	return style
}

// init draws one code block with the help renderer while the program
// starts. glamour registers its code block colors in chroma's style
// registry the first time it draws one, under its own lock, and the
// viewers read that registry without it; a first draw later raced with
// them.
func init() { //nolint:gochecknoinits // chroma's style registry must be complete before goroutines read it, see above
	renderPage("```\ninit\n```", MaxTextWidth)
}

// renderPage renders md at width and returns its lines and links.
func renderPage(md string, width int) ([]string, []pageLink) {
	src := markLinks(strings.TrimSpace(md))
	out := src
	renderer, err := glamour.NewTermRenderer(glamour.WithStyles(glamourStyle()), glamour.WithWordWrap(width))
	if err == nil {
		if r, rErr := renderer.Render(src); rErr == nil {
			out = r
		}
	}
	raw := strings.Split(strings.Trim(out, "\n"), "\n")
	return collectLinks(raw, md)
}

// markLinks replaces each link to a page by its text between the link
// markers, and any other link by its text. Code blocks stay as they are.
func markLinks(md string) string {
	lines := strings.Split(md, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		lines[i] = ReplaceLinks(line, func(text, dest string) string {
			if _, ok := TargetOf(dest); ok {
				return linkOpen + text + linkClose
			}
			return text
		})
	}
	return strings.Join(lines, "\n")
}

// collectLinks removes the link markers from the rendered lines and
// records where each link sits. md gives the targets, in the same order.
func collectLinks(raw []string, md string) ([]string, []pageLink) {
	var targets []ID
	for _, l := range Links(md) {
		targets = append(targets, l.Target)
	}
	lines := make([]string, len(raw))
	var links []pageLink
	open := false
	for n, line := range raw {
		plain := ansi.Strip(line)
		col := 0
		spanStart := -1
		if open {
			spanStart = len(plain) - len(strings.TrimLeft(plain, " ")) // continue after the indent
			spanStart = ansi.StringWidth(plain[:spanStart])
		}
		rest := plain
		for rest != "" {
			i := strings.IndexAny(rest, linkOpen+linkClose)
			if i < 0 {
				col += ansi.StringWidth(rest)
				break
			}
			col += ansi.StringWidth(rest[:i])
			marker := rest[i : i+len(linkOpen)]
			rest = rest[i+len(linkOpen):]
			if marker == linkOpen {
				open = true
				spanStart = col
				var target ID
				if len(links) < len(targets) {
					target = targets[len(links)]
				}
				links = append(links, pageLink{target: target})
				continue
			}
			if open && len(links) > 0 && spanStart >= 0 {
				last := &links[len(links)-1]
				last.spans = append(last.spans, linkSpan{line: n, start: spanStart, end: col})
			}
			open = false
			spanStart = -1
		}
		if open && len(links) > 0 && spanStart >= 0 && col > spanStart {
			last := &links[len(links)-1]
			last.spans = append(last.spans, linkSpan{line: n, start: spanStart, end: col})
		}
		line = strings.ReplaceAll(line, linkOpen, "")
		lines[n] = strings.ReplaceAll(line, linkClose, "")
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines, links
}

func (v *Viewer) clampScroll() {
	maxScroll := max(len(v.lines)-max(1, v.textHeight()), 0)
	v.scroll = min(max(v.scroll, 0), maxScroll)
}

// textHeight is the number of rows the page has: the last row shows the
// search text while it is typed.
func (v *Viewer) textHeight() int {
	if v.searching {
		return max(0, v.height-1)
	}
	return v.height
}

// HandleEscape ends a search and reports true. Without a search it
// reports false, and the window around the viewer handles Esc, usually by
// closing.
func (v *Viewer) HandleEscape(tea.KeyMsg) (bool, tea.Cmd) {
	if !v.searching {
		return false, nil
	}
	v.endSearch()
	return true, nil
}

// searchLabel is drawn before the search input line.
const searchLabel = " Search: "

// startSearch opens the search line with the last text selected, so a
// typed key replaces it and a cursor key keeps it for editing.
func (v *Viewer) startSearch() tea.Cmd {
	v.searching = true
	v.query.SetValue(v.query.Value())
	v.clampScroll()
	return v.query.Focus()
}

func (v *Viewer) endSearch() {
	v.searching = false
	v.query.Blur()
	v.clampScroll()
}

// searchKey handles a key or a paste while the search line is open: Enter
// shows the pages that hold the text, Esc (HandleEscape), C-c or C-g
// ends the search, F10 still closes the window, and the input line takes
// the rest.
func (v *Viewer) searchKey(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "enter":
			v.endSearch()
			if q := strings.TrimSpace(v.query.Value()); q != "" {
				v.remember()
				v.showMarkdown(SearchID, v.book.SearchPage(q))
			}
			return nil
		case "ctrl+c", "ctrl+g":
			v.endSearch()
			return nil
		case "f10":
			v.endSearch()
			if v.close != nil {
				return v.close()
			}
			return nil
		}
	}
	var cmd tea.Cmd
	v.query, cmd = v.query.Update(msg)
	return cmd
}

// Update handles the keys and the mouse.
func (v *Viewer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.KeyMsg:
		if v.searching {
			return v, v.searchKey(m)
		}
		return v, v.handleKey(m.String())
	case tea.PasteMsg:
		if v.searching {
			return v, v.searchKey(m)
		}
	case tea.MouseWheelMsg:
		switch m.Mouse().Button {
		case tea.MouseWheelUp:
			v.scrollBy(-1)
		case tea.MouseWheelDown:
			v.scrollBy(1)
		}
	case tea.MouseReleaseMsg:
		if m.Mouse().Button == tea.MouseLeft {
			mouse := m.Mouse()
			if i := v.linkAt(mouse.X-padX, mouse.Y+v.scroll); i >= 0 {
				v.focus = i
				v.follow()
			}
		}
	}
	return v, nil
}

func (v *Viewer) handleKey(key string) tea.Cmd {
	switch key {
	case "up", "k":
		v.scrollBy(-1)
	case "down", "j":
		v.scrollBy(1)
	case "pgup", "ctrl+b", "b":
		v.scrollBy(-v.pageSize())
	case "pgdown", "ctrl+f", "space", " ":
		v.scrollBy(v.pageSize())
	case "home", "g":
		v.scroll = 0
	case "end", "G":
		v.scroll = len(v.lines)
		v.clampScroll()
	case "tab":
		v.moveFocus(1)
	case "shift+tab":
		v.moveFocus(-1)
	case "enter", "right", "l":
		v.follow()
	case "f3", "backspace", "ctrl+h", "left", "h":
		v.Back()
	case "f2":
		v.Open(Index)
	case "f1":
		v.Open(Help)
	case "f7", "/":
		return v.startSearch()
	case "f10", "q":
		if v.close != nil {
			return v.close()
		}
	}
	return nil
}

func (v *Viewer) follow() {
	if v.focus < 0 || v.focus >= len(v.links) || !v.linkVisible(v.focus) {
		return
	}
	if target := v.links[v.focus].target; target != "" {
		v.Open(target)
	}
}

// moveFocus selects the next or previous link and scrolls to it.
func (v *Viewer) moveFocus(delta int) {
	if len(v.links) == 0 {
		return
	}
	switch {
	case v.focus < 0 || !v.linkVisible(v.focus):
		// Start from the first link on the screen, as mc does.
		v.focus = v.firstVisibleLink(delta)
	default:
		v.focus = (v.focus + delta + len(v.links)) % len(v.links)
	}
	first := v.links[v.focus].spans
	if len(first) == 0 {
		return
	}
	line := first[0].line
	if line < v.scroll {
		v.scroll = line
	} else if h := max(1, v.textHeight()); line >= v.scroll+h {
		v.scroll = line - h + 1
	}
	v.clampScroll()
}

func (v *Viewer) firstVisibleLink(delta int) int {
	idx := -1
	for i := range v.links {
		if v.linkVisible(i) {
			idx = i
			if delta > 0 {
				break
			}
		}
	}
	if idx >= 0 {
		return idx
	}
	// No link on the screen: the next one below it, else the first.
	for i, l := range v.links {
		if len(l.spans) > 0 && l.spans[0].line >= v.scroll {
			return i
		}
	}
	return 0
}

func (v *Viewer) linkVisible(i int) bool {
	h := v.textHeight()
	if h <= 0 {
		return true
	}
	for _, s := range v.links[i].spans {
		if s.line >= v.scroll && s.line < v.scroll+h {
			return true
		}
	}
	return false
}

// linkAt returns the link at text column x of rendered line y, or -1.
func (v *Viewer) linkAt(x, y int) int {
	for i, l := range v.links {
		for _, s := range l.spans {
			if s.line == y && x >= s.start && x < s.end {
				return i
			}
		}
	}
	return -1
}

func (v *Viewer) pageSize() int { return max(1, v.textHeight()-1) }

func (v *Viewer) scrollBy(delta int) {
	v.scroll += delta
	v.clampScroll()
}

// View renders the visible lines with the links in their colors.
func (v *Viewer) View() tea.View {
	if v.width <= 0 || v.height <= 0 {
		return tea.NewView("")
	}
	wrap := v.TextWidth()
	pad := strings.Repeat(" ", padX)
	right := max(0, v.width-wrap-padX)
	buf := make([]string, v.height)
	for i := range v.textHeight() {
		n := v.scroll + i
		line := ""
		if n < len(v.lines) {
			line = v.styleLinks(n, v.lines[n])
		}
		buf[i] = wrapWithModalColors(pad + padTo(line, wrap) + strings.Repeat(" ", right))
	}
	var cursor *tea.Cursor
	if v.searching {
		label := ansi.StringWidth(searchLabel)
		v.query.SetWidth(max(1, v.width-label-padX-1))
		line := wrapWithModalColors(searchLabel) + v.query.View()
		buf[v.height-1] = line + wrapWithModalColors(strings.Repeat(" ", max(0, v.width-ansi.StringWidth(line))))
		if c := v.query.Cursor(); c != nil {
			cursor = tea.NewCursor(label+c.X, v.height-1)
		}
	}
	view := tea.NewView(strings.Join(buf, "\n"))
	view.Cursor = cursor
	return view
}

// styleLinks paints the links on line n.
func (v *Viewer) styleLinks(n int, line string) string {
	var spans []linkSpan
	var selected []bool
	for i, l := range v.links {
		for _, s := range l.spans {
			if s.line == n {
				spans = append(spans, s)
				selected = append(selected, i == v.focus)
			}
		}
	}
	if len(spans) == 0 {
		return line
	}
	var b strings.Builder
	col := 0
	for i, s := range spans {
		if s.start < col {
			continue
		}
		b.WriteString(ansi.Cut(line, col, s.start))
		style := linkStyle
		if selected[i] {
			style = linkSelStyle
		}
		b.WriteString(style.Render(ansi.Strip(ansi.Cut(line, s.start, s.end))))
		col = s.end
	}
	b.WriteString(ansi.Cut(line, col, ansi.StringWidth(line)))
	return b.String()
}

// padTo cuts or pads an ANSI line to width columns.
func padTo(line string, width int) string {
	w := ansi.StringWidth(line)
	if w > width {
		return ansi.Cut(line, 0, width)
	}
	return line + strings.Repeat(" ", width-w)
}

// FooterHints is the viewer's own key bar, as in mc's help: F1, F2, F3,
// F7 and F10, each enabled when it does something on the page shown. The
// program draws it under the window.
func (v *Viewer) FooterHints() []FooterHint {
	return []FooterHint{
		{Key: "F1", Label: "Help", Enabled: v.page != Help},
		{Key: "F2", Label: "Index", Enabled: v.page != Index},
		{Key: "F3", Label: "Prev", Enabled: len(v.back) > 0},
		{Key: "F7", Label: "Search", Enabled: !v.searching},
		{Key: "F10", Label: "Quit", Enabled: true},
	}
}

// wrapWithModalColors draws s in the dialog colors, and puts them back
// after each reset inside s.
func wrapWithModalColors(s string) string {
	bgSeq := ansiBackgroundSeq(uistyles.ColorModalBg)
	fgSeq := ansiForegroundSeq(uistyles.ColorModalFg)
	prefix := bgSeq + fgSeq
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				j++
				seq := s[i:j]
				b.WriteString(seq)
				if seq == "\x1b[0m" || seq == "\x1b[m" {
					b.WriteString(prefix)
				}
				i = j
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

func ansiBackgroundSeq(color string) string {
	if strings.HasPrefix(color, "#") {
		if rgb, ok := parseHexColor(color); ok {
			return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2])
		}
	}
	return fmt.Sprintf("\x1b[48;5;%sm", color)
}

func ansiForegroundSeq(color string) string {
	if strings.HasPrefix(color, "#") {
		if rgb, ok := parseHexColor(color); ok {
			return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2])
		}
	}
	return fmt.Sprintf("\x1b[38;5;%sm", color)
}

func parseHexColor(hex string) ([3]int, bool) {
	var rgb [3]int
	if len(hex) != 7 {
		return rgb, false
	}
	for i := range 3 {
		val, err := strconv.ParseInt(hex[1+i*2:3+i*2], 16, 0)
		if err != nil {
			return rgb, false
		}
		rgb[i] = int(val)
	}
	return rgb, true
}
