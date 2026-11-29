package list

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	models "github.com/stokaro/kc/internal/models"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
	"github.com/stokaro/kc/tui/panel"
	uistyles "github.com/stokaro/kc/tui/styles"
	table "github.com/stokaro/kc/tui/table"
)

// Widget implements the list mode content for panels.
type Widget struct {
	deps panelcontent.WidgetDeps

	width  int
	height int

	items []Item
	// selected and scroll are the cursor and the first row shown of a plain
	// item list. A folder list keeps both in its table (see folderTable).
	selected int
	scroll   int

	tableMode       table.GridMode
	columnsMode     string
	objOrder        string
	groupNamespaces bool
	resShowNonEmpty bool
	resOrder        string

	useFolder     bool
	folder        models.Folder
	folderHasBack bool
	folderHandler func(back bool, selID string, next models.Folder)

	// notice is what the list says while it shows no folder and has no
	// items (SetNotice).
	notice Notice

	bt *table.BigTable
	// marksGen counts the tables the widget built; see MarksGeneration.
	marksGen      uint64
	lastColTitles []string
	lastHeader    []string // lastColTitles with the sort mark

	positionMemory map[string]PositionInfo

	// folderGen counts SetFolder and ClearFolder calls, so the status
	// line knows when the folder changed.
	folderGen uint64
	footer    footerHeight
}

// maxFooterLines is the most lines the status line wraps to.
const maxFooterLines = 3

// footerHeight keeps the height of the status line stable while the
// cursor moves: it grows to the lines the longest text seen in the folder
// needs and keeps them until the folder or the width changes.
type footerHeight struct {
	folder uint64 // folderGen the height belongs to
	width  int
	lines  int // the most lines a text needed so far, up to the limit
	// shown is the number of lines the last Footer returned; budget is
	// the content rows plus shown as of the last frame, the rows the
	// list and its status line share.
	shown, budget int
}

func displayNameFromItem(it models.Item) string {
	if it == nil {
		return ""
	}
	_, cells, _, ok := it.Columns()
	if !ok || len(cells) == 0 {
		return ""
	}
	return strings.TrimPrefix(cells[0], "/")
}

// New creates a list widget with the provided dependencies.
func New(deps panelcontent.WidgetDeps) *Widget {
	return &Widget{
		deps:            deps,
		items:           make([]Item, 0),
		tableMode:       table.ModeScroll,
		columnsMode:     "normal",
		objOrder:        "name",
		groupNamespaces: true,
		resOrder:        "favorites",
		positionMemory:  make(map[string]PositionInfo),
	}
}

func (w *Widget) Init(context.Context) tea.Cmd { return nil }

func (w *Widget) Update(ctx context.Context, msg tea.Msg) (tea.Cmd, bool) {
	prev := w.CurrentSelectionID(ctx)
	var cmd tea.Cmd
	var handled bool
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		w.width = m.Width
		w.height = m.Height
		w.footer.budget = m.Height + w.footer.shown
		if w.bt != nil {
			w.bt.SetSize(ctx, max(1, m.Width), max(1, m.Height))
		}
		return nil, true
	case tea.KeyMsg:
		cmd, handled = w.handleKey(ctx, m)
	case panelcontent.MouseMsg:
		cmd, handled = w.handleMouse(ctx, m)
	}
	if !handled {
		return nil, false
	}
	return w.selectionCmd(ctx, prev, cmd), true
}

func (w *Widget) View(ctx context.Context, frame panelcontent.Frame) tea.View {
	w.width = frame.Size.Width
	w.height = frame.Size.Height
	w.footer.budget = frame.Size.Height + w.footer.shown
	return tea.NewView(w.render(ctx, frame.Focused))
}

func (w *Widget) SetFocus(ctx context.Context, focused bool) {
	if w.bt != nil {
		w.bt.SetFocused(ctx, focused)
	}
}

func (w *Widget) Teardown(context.Context) {}

func (w *Widget) Items() []Item {
	cp := make([]Item, len(w.items))
	copy(cp, w.items)
	return cp
}

func (w *Widget) SelectedItems(ctx context.Context) []Item {
	if w.useFolder && w.folder != nil && w.bt != nil {
		ids := w.bt.SelectedIDs()
		if len(ids) == 0 {
			return nil
		}
		// The table keeps marks in a set; report them in the order the
		// panel shows them, so commands see a stable, visible order.
		type marked struct {
			index int
			id    string
			item  Item
		}
		rows := make([]marked, 0, len(ids))
		for _, id := range ids {
			item, ok := w.folder.ItemByID(ctx, id)
			if !ok || item == nil {
				continue
			}
			index, _, found := w.folder.Find(ctx, id)
			if !found {
				index = math.MaxInt
			}
			name := displayNameFromItem(item)
			rows = append(rows, marked{index: index, id: id, item: Item{Item: item, Name: name, Selected: true}})
		}
		slices.SortFunc(rows, func(a, b marked) int {
			return cmp.Or(cmp.Compare(a.index, b.index), strings.Compare(a.id, b.id))
		})
		selected := make([]Item, 0, len(rows))
		for _, r := range rows {
			selected = append(selected, r.item)
		}
		return selected
	}
	items := w.Items()
	selected := make([]Item, 0, len(items))
	for _, item := range items {
		if item.Selected {
			selected = append(selected, item)
		}
	}
	return selected
}

func (w *Widget) ColumnTitles() []string {
	return append([]string(nil), w.lastColTitles...)
}

func (w *Widget) CurrentItem(context.Context) *Item {
	cur := w.cursor()
	if cur < 0 || cur >= len(w.items) {
		return nil
	}
	item := w.items[cur]
	return &item
}

// folderTable returns the table of the shown folder, or nil. The table
// owns the cursor of a folder list: it keeps it on the same row ID when the
// rows change, and the status line, the frame and Enter read it from there
// (ADR 0391).
func (w *Widget) folderTable() *table.BigTable {
	if !w.useFolder || w.folder == nil {
		return nil
	}
	return w.bt
}

// cursor returns the index of the row under the cursor.
func (w *Widget) cursor() int {
	if bt := w.folderTable(); bt != nil {
		return bt.Cursor()
	}
	return w.selected
}

// viewport returns the cursor, the index of the first row shown and the
// number of rows shown.
func (w *Widget) viewport() (cursor, top, rows int) {
	if bt := w.folderTable(); bt != nil {
		top, rows := bt.Viewport()
		// The table has room for at least five rows; a shorter panel
		// shows the rows under the header that fit.
		if w.height > tableHeaderLines {
			rows = min(rows, w.height-tableHeaderLines)
		}
		return bt.Cursor(), top, rows
	}
	return w.selected, w.scroll, w.visibleHeight()
}

func (w *Widget) Status() string {
	if len(w.items) == 0 {
		return "Empty"
	}
	return fmt.Sprintf("%d items", len(w.items))
}

func (w *Widget) Footer(ctx context.Context, width int) string {
	var footerText string
	if current := w.CurrentItem(ctx); current != nil {
		footerText = w.itemFooter(ctx, current)
	} else {
		selectedCount := 0
		for _, item := range w.items {
			if item.Selected {
				selectedCount++
			}
		}
		footerText = fmt.Sprintf("%d/%d items", selectedCount, len(w.items))
	}
	lines := w.footerLines(footerText, width)
	w.footer.shown = len(lines)
	style := uistyles.PanelFooterStyle.Width(max(0, width)).Height(1).Align(lipgloss.Left)
	for i, l := range lines {
		lines[i] = style.Render(l)
	}
	return strings.Join(lines, "\n")
}

// wrapWords wraps text to width at spaces. Unlike ansi.Wrap it does not
// break at hyphens, so an object name stays whole on its line; only a
// word wider than the line is broken.
func wrapWords(text string, width int) []string {
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(text) {
		for ansi.StringWidth(word) > width {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			lines = append(lines, ansi.Truncate(word, width, ""))
			word = ansi.TruncateLeft(word, width, "")
		}
		switch {
		case word == "":
		case line == "":
			line = word
		case ansi.StringWidth(line)+1+ansi.StringWidth(word) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

// footerLines wraps the status line text to width. A text that does not
// fit takes up to maxFooterLines lines, fewer in a short panel, and the
// last one ends in "…" when even those are too few. The height only grows
// while the folder and the width stay, so moving the cursor to a shorter
// text keeps the list where it is: the spare lines stay blank.
func (w *Widget) footerLines(text string, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	if w.footer.folder != w.folderGen || w.footer.width != width {
		w.footer = footerHeight{folder: w.folderGen, width: width, lines: 1, shown: w.footer.shown, budget: w.footer.budget}
	}
	limit := min(maxFooterLines, max(1, w.footer.budget/5))
	lines := wrapWords(text, width)
	w.footer.lines = min(max(w.footer.lines, len(lines)), maxFooterLines)
	n := min(w.footer.lines, limit)
	if len(lines) > n {
		rest := strings.Join(lines[n-1:], " ")
		lines = append(lines[:n-1], ansi.Truncate(rest, width, "…"))
	}
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines
}

// itemFooter is the footer text for the current item: the details of the
// selected folder row, else the details of the item, else its name.
func (w *Widget) itemFooter(ctx context.Context, current *Item) string {
	if d := w.folderRowDetails(ctx); d != "" {
		return d
	}
	if current.Item != nil {
		if d := current.Details(); d != "" {
			return d
		}
	}
	name := current.Name
	if name == "" && current.Item != nil {
		if _, cells, _, ok := current.Columns(); ok && len(cells) > 0 {
			name = cells[0]
		}
	}
	return name
}

// folderRowDetails returns the details of the selected folder row, or "".
func (w *Widget) folderRowDetails(ctx context.Context) string {
	if !w.useFolder || w.folder == nil {
		return ""
	}
	cur := w.cursor()
	if cur < 0 {
		return ""
	}
	rows := w.folderLines(ctx, cur, 1)
	if len(rows) == 0 {
		return ""
	}
	if id, _, _, ok := rows[0].Columns(); !ok || id == panel.BackID {
		return ""
	}
	if detailer, ok := rows[0].(interface{ Details() string }); ok {
		return detailer.Details()
	}
	return ""
}

func (w *Widget) FrameInfo(ctx context.Context, req panelcontent.FrameInfoRequest) panelcontent.FrameInfo {
	info := panelcontent.FrameInfo{
		TopIndicator:    "─",
		BottomIndicator: "─",
	}
	if w.useFolder && w.folder != nil {
		if since, err := staleOf(w.folder); !since.IsZero() {
			info.Alert = staleAlert(since, err)
		}
	}
	if len(w.items) == 0 {
		return info
	}
	ordinals := make([]int, len(w.items))
	totalReal := 0
	for i := range w.items {
		if isBackItem(w.items[i]) {
			continue
		}
		totalReal++
		ordinals[i] = totalReal
	}
	if totalReal == 0 {
		return info
	}
	cur, top, rows := w.viewport()
	current := 0
	if cur >= 0 && cur < len(ordinals) {
		current = ordinals[cur]
	}
	visibleStart := min(max(top, 0), len(ordinals))
	visibleEnd := min(visibleStart+rows, len(ordinals))
	bottomOrdinal := current
	for i := visibleStart; i < visibleEnd; i++ {
		if ordinals[i] > bottomOrdinal {
			bottomOrdinal = ordinals[i]
		}
	}
	percent := 0
	if totalReal > 0 {
		percent = min(max(int(math.Round(float64(bottomOrdinal)*100/float64(totalReal))), 0), 100)
	}
	topMore := false
	for i := range visibleStart {
		if ordinals[i] > 0 {
			topMore = true
			break
		}
	}
	bottomMore := false
	for i := visibleEnd; i < len(ordinals); i++ {
		if ordinals[i] > 0 {
			bottomMore = true
			break
		}
	}
	if topMore {
		info.TopIndicator = "^"
	}
	if bottomMore {
		info.BottomIndicator = "v"
	}
	info.FooterStatus = fmt.Sprintf("%d/%d • %d%%", current, totalReal, percent)
	// The count comes first, so a status cut in a narrow panel still
	// says that F8 and the other set actions take the marked rows.
	if n := w.MarkedCount(ctx); n > 0 {
		info.FooterStatus = fmt.Sprintf("%d marked • %s", n, info.FooterStatus)
	}
	return info
}

func (w *Widget) CurrentSelectionID(ctx context.Context) string {
	if id := w.selectedRowID(ctx); id != "" {
		return id
	}
	if item := w.CurrentItem(ctx); item != nil {
		if item.Item != nil {
			if rid, _, _, ok := item.Item.Columns(); ok && rid != "" {
				return rid
			}
		}
		if item.Name != "" {
			return item.Name
		}
	}
	return ""
}

func (w *Widget) SelectedNavItem(ctx context.Context) (models.Item, bool) {
	if !w.useFolder || w.folder == nil {
		if current := w.CurrentItem(ctx); current != nil && current.Item != nil {
			if back, ok := current.Item.(models.Back); ok && back.IsBack() {
				return nil, false
			}
			if current.Item != nil {
				return current.Item, true
			}
		}
		return nil, false
	}
	w.syncFromFolder(ctx)
	id := w.selectedRowID(ctx)
	if id == "" {
		return nil, false
	}
	item, ok := w.folderItemByID(ctx, id)
	if !ok || item == nil {
		return nil, false
	}
	if back, ok := item.(models.Back); ok && back.IsBack() {
		return nil, false
	}
	return item, true
}

// Folder exposes the current backing folder when folder mode is active.
func (w *Widget) Folder() models.Folder {
	return w.folder
}

// Enter triggers folder navigation for the current selection when applicable.
func (w *Widget) Enter(ctx context.Context) tea.Cmd {
	return w.enterItem(ctx)
}

func (w *Widget) SetFolder(ctx context.Context, f models.Folder, hasBack bool) {
	w.folder = f
	w.folderGen++
	w.folderHasBack = hasBack
	w.applyObjectOrderToFolder()
	if w.useFolder && w.folder != nil {
		w.ensureBigTable(ctx)
	} else {
		w.bt = nil
	}
	w.syncFromFolder(ctx)
}

func (w *Widget) SetFolderNavHandler(h func(back bool, selID string, next models.Folder)) {
	w.folderHandler = h
}

func (w *Widget) UseFolder(on bool) {
	w.useFolder = on
	if !on {
		w.bt = nil
		return
	}
	w.applyObjectOrderToFolder()
}

func (w *Widget) ClearFolder() {
	w.folder = nil
	w.folderGen++
	w.folderHasBack = false
	w.useFolder = false
	w.bt = nil
}

func (w *Widget) RefreshFolder(ctx context.Context) {
	if !w.useFolder || w.folder == nil {
		return
	}
	if w.bt == nil {
		w.ensureBigTable(ctx)
		return
	}
	_ = w.folderLen(ctx)
	// The list goes first: SetList finds the cursor's place among the rows
	// the table showed, and redrawing for new columns would read the new
	// rows into that window first.
	w.bt.SetList(ctx, newDisplayList(w.folder))
	rawCols := w.folder.Columns()
	newCols := headerColumns(w.folder, rawCols)
	header := columnsToTitles(newCols)
	if !slices.Equal(header, w.lastHeader) {
		// New columns (usage columns arriving, a sort mark moving) keep the
		// cursor and the marks.
		w.bt.SetColumns(ctx, newCols)
		w.lastColTitles = columnsToTitles(rawCols)
		w.lastHeader = header
	}
	w.bt.Refresh(ctx)
	w.syncFromFolder(ctx)
}

func (w *Widget) SetResourceViewOptions(showNonEmpty bool, order string) {
	w.resShowNonEmpty = showNonEmpty
	switch order {
	case "alpha", "group", "favorites":
		w.resOrder = order
	default:
		w.resOrder = "favorites"
	}
}

func (w *Widget) ResourceViewOptions() (bool, string) {
	return w.resShowNonEmpty, w.resOrder
}

func (w *Widget) SetTableMode(ctx context.Context, mode string) {
	switch strings.ToLower(mode) {
	case "fit":
		w.tableMode = table.ModeFit
	default:
		w.tableMode = table.ModeScroll
	}
	if w.bt != nil {
		w.bt.SetMode(ctx, w.tableMode)
	}
}

func (w *Widget) TableMode() string {
	if w.tableMode == table.ModeFit {
		return "fit"
	}
	return "scroll"
}

func (w *Widget) SetColumnsMode(ctx context.Context, mode string) {
	if strings.EqualFold(mode, "wide") {
		w.columnsMode = "wide"
	} else {
		w.columnsMode = "normal"
	}
	w.applyObjectOrderToFolder()
	w.RefreshFolder(ctx)
}

func (w *Widget) ColumnsMode() string { return w.columnsMode }

func (w *Widget) SetObjectOrder(ctx context.Context, order string) {
	w.objOrder = models.NormalizeObjectOrder(order)
	w.applyObjectOrderToFolder()
	w.RefreshFolder(ctx)
}

// ObjectOrder returns the order the panel asks object lists for.
func (w *Widget) ObjectOrder() string { return w.objOrder }

// SetNamespaceGrouping groups lists across namespaces by namespace (on) or
// sorts all their rows as one list.
func (w *Widget) SetNamespaceGrouping(ctx context.Context, on bool) {
	w.groupNamespaces = on
	w.applyObjectOrderToFolder()
	w.RefreshFolder(ctx)
}

// NamespaceGrouping returns the grouping the panel asks lists for, and
// whether the shown folder spans namespaces, so the grouping applies to it.
func (w *Widget) NamespaceGrouping() (on, applies bool) {
	if !w.useFolder || w.folder == nil {
		return w.groupNamespaces, false
	}
	g, ok := w.folder.(models.NamespaceGroupingConfigurable)
	if !ok {
		return w.groupNamespaces, false
	}
	_, applies = g.NamespaceGrouping()
	return w.groupNamespaces, applies
}

// SortState describes the sort of an object list.
type SortState struct {
	// Keys are the order keys of the columns, Titles their titles.
	Keys   []string
	Titles []string
	// Applied is the order the rows are sorted by.
	Applied string
}

// SortState returns the shown folder's sort. ok is false when the folder
// cannot sort by column.
func (w *Widget) SortState() (SortState, bool) {
	if !w.useFolder || w.folder == nil {
		return SortState{}, false
	}
	sortable, ok := w.folder.(models.ObjectSortable)
	if !ok {
		return SortState{}, false
	}
	st := SortState{Keys: sortable.SortKeys(), Applied: sortable.ObjectOrder()}
	cols := w.folder.Columns()
	st.Titles = make([]string, len(st.Keys))
	for i, k := range st.Keys {
		st.Titles[i] = k
		// A load between the two reads can change the columns.
		if len(cols) == len(st.Keys) {
			st.Titles[i] = strings.TrimSpace(cols[i].Title)
		}
	}
	return st, true
}

func (w *Widget) applyObjectOrderToFolder() {
	if !w.useFolder || w.folder == nil {
		return
	}
	if configurable, ok := w.folder.(models.ObjectOrderConfigurable); ok {
		configurable.ApplyObjectOrder(w.objOrder)
	}
	if c, ok := w.folder.(models.ColumnsModeConfigurable); ok {
		c.ApplyColumnsMode(w.columnsMode)
	}
	if g, ok := w.folder.(models.NamespaceGroupingConfigurable); ok {
		g.ApplyNamespaceGrouping(w.groupNamespaces)
	}
}

func (w *Widget) ToggleColumnsMode(ctx context.Context) tea.Cmd {
	if w.columnsMode == "wide" {
		w.SetColumnsMode(ctx, "normal")
	} else {
		w.SetColumnsMode(ctx, "wide")
	}
	return nil
}

func (w *Widget) SelectByRowID(ctx context.Context, id string) {
	if !w.useFolder || w.folder == nil || id == "" {
		w.ResetSelection(ctx)
		return
	}
	w.syncFromFolder(ctx)
	if w.bt == nil {
		w.ensureBigTable(ctx)
	}
	if w.bt == nil || !w.bt.Select(ctx, id) {
		w.ResetSelection(ctx)
		return
	}
	w.saveCurrentPosition()
}

// SelectRowIDs marks multiple row IDs as selected, focusing the first match.
func (w *Widget) SelectRowIDs(ctx context.Context, ids []string) {
	clean := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		w.ResetSelection(ctx)
		return
	}
	if !w.useFolder || w.folder == nil {
		return
	}
	w.syncFromFolder(ctx)
	if w.bt == nil {
		w.ensureBigTable(ctx)
	}
	rowCount := w.folderLen(ctx)
	rows := w.folderLines(ctx, 0, rowCount)
	firstIdx := -1
	firstID := ""
	matches := make(map[string]struct{}, len(clean))
	for _, id := range clean {
		matches[id] = struct{}{}
	}
	rowIDs := make([]string, len(rows))
	if w.bt != nil {
		w.bt.ClearMarks()
	}
	for idx := range rows {
		rowID, _, _, ok := rows[idx].Columns()
		if !ok || rowID == "" {
			continue
		}
		rowIDs[idx] = rowID
		if _, ok := matches[rowID]; ok {
			if idx < len(w.items) {
				w.items[idx].Selected = true
			}
			if firstIdx == -1 {
				firstIdx = idx
				firstID = rowID
			}
			w.toggleBigTableSelection(ctx, rowID, true)
		} else if idx < len(w.items) {
			w.items[idx].Selected = false
		}
	}
	if firstIdx == -1 {
		w.ResetSelection(ctx)
		return
	}
	if w.bt != nil {
		w.bt.Select(ctx, firstID)
	}
	w.saveCurrentPosition()
}

func (w *Widget) toggleBigTableSelection(ctx context.Context, id string, add bool) bool {
	if w.bt == nil || id == "" {
		return false
	}
	if add {
		return w.bt.Mark(ctx, id, true)
	}
	return w.bt.Mark(ctx, id, false)
}

func (w *Widget) ResetSelection(ctx context.Context) {
	w.selected = 0
	w.scroll = 0
	if w.useFolder && w.folder != nil && w.bt != nil {
		if id, ok := w.firstRowID(ctx); ok {
			w.bt.Select(ctx, id)
		}
	}
	w.saveCurrentPosition()
}

// firstRowID returns the ID of the first folder row: the back row when the
// folder has one.
func (w *Widget) firstRowID(ctx context.Context) (string, bool) {
	if w.folderHasBack {
		return panel.BackID, true
	}
	rows := w.folderLines(ctx, 0, 1)
	if len(rows) == 0 {
		return "", false
	}
	id, _, _, ok := rows[0].Columns()
	return id, ok
}

func (w *Widget) RestorePosition() {
	path := w.currentPath()
	pos, ok := w.positionMemory[path]
	if path == "" || !ok {
		w.selected = 0
		w.scroll = 0
		return
	}
	w.selected = pos.Selected
	w.scroll = pos.ScrollTop
	visible := w.visibleHeight()
	if w.selected >= len(w.items) {
		w.selected = len(w.items) - 1
	}
	w.selected = max(w.selected, 0)
	maxScroll := 0
	if len(w.items) > visible {
		maxScroll = len(w.items) - visible
	}
	w.scroll = min(max(w.scroll, 0), maxScroll)
	if w.selected < w.scroll {
		w.scroll = w.selected
	} else if w.selected >= w.scroll+visible {
		w.scroll = max(w.selected-visible+1, 0)
	}
}

func (w *Widget) ClearPositionMemory() {
	w.positionMemory = make(map[string]PositionInfo)
}

func (w *Widget) CurrentItems() []Item { return w.Items() }

// --- input handling --------------------------------------------------------

// functionKeyActions maps the function keys to the panel actions they invoke.
// F2 is the user menu, as in mc; F9 opens the menu bar.
var functionKeyActions = map[string]panelcontent.Action{
	"f1": panelcontent.ActionHelp,
	"f2": panelcontent.ActionMenu,
	"f3": panelcontent.ActionView,
	"f4": panelcontent.ActionEdit,
	"f7": panelcontent.ActionCreate,
	"f8": panelcontent.ActionDelete,
}

func (w *Widget) handleKey(ctx context.Context, m tea.KeyMsg) (tea.Cmd, bool) {
	key := m.String()
	if w.handleTableKey(ctx, m, key) {
		return nil, true
	}
	if action, ok := functionKeyActions[key]; ok {
		return w.invoke(ctx, action), true
	}
	switch key {
	case "up", "left":
		w.moveUp()
	case "down", "right":
		w.moveDown()
	case "home":
		w.moveToTop()
	case "end":
		w.moveToBottom()
	case "pgup":
		w.pageUp()
	case "pgdown":
		w.pageDown()
	case "enter":
		return w.enterItem(ctx), true
	case "ctrl+t", "insert":
		w.toggleSelection()
	case "ctrl+a":
		w.selectAll(ctx)
	case "ctrl+w":
		return w.ToggleColumnsMode(ctx), true
	case "*":
		w.invertSelection(ctx)
	case "+", "-":
		return requestMarkGroup(key == "+"), true
	default:
		return nil, false
	}
	w.saveCurrentPosition()
	return nil, true
}

// handleTableKey passes the navigation and mark keys to the BigTable of a
// folder and moves the selection to its cursor. It reports whether it
// handled the key.
func (w *Widget) handleTableKey(ctx context.Context, m tea.KeyMsg, key string) bool {
	if !w.useFolder || w.folder == nil || w.bt == nil {
		return false
	}
	switch key {
	case "up", "down", "left", "right", "home", "end", "pgup", "pgdown", "ctrl+t", "insert":
	default:
		return false
	}
	_, _ = w.bt.UpdateWithContext(ctx, m)
	// The table moved its cursor; CurrentItem reads it against the items.
	w.syncFromFolder(ctx)
	w.saveCurrentPosition()
	return true
}

func (w *Widget) handleMouse(ctx context.Context, msg panelcontent.MouseMsg) (tea.Cmd, bool) {
	switch msg.Intent {
	case panelcontent.MouseIntentWheel:
		if bt := w.folderTable(); bt != nil {
			// The wheel moves the cursor as the arrow keys do.
			switch {
			case msg.DeltaY < 0:
				_, _ = bt.UpdateWithContext(ctx, tea.KeyPressMsg{Code: tea.KeyUp})
			case msg.DeltaY > 0:
				_, _ = bt.UpdateWithContext(ctx, tea.KeyPressMsg{Code: tea.KeyDown})
			}
			w.syncFromFolder(ctx)
		} else if msg.DeltaY < 0 {
			w.moveUp()
		} else if msg.DeltaY > 0 {
			w.moveDown()
		}
		w.saveCurrentPosition()
		return nil, true
	case panelcontent.MouseIntentClick:
		return w.selectByVisibleRow(ctx, msg.Row, msg.Button), true
	default:
		return nil, false
	}
}

// --- rendering -------------------------------------------------------------

func (w *Widget) render(ctx context.Context, focused bool) string {
	if w.useFolder && w.folder != nil {
		w.syncFromFolder(ctx)
		if w.bt == nil {
			w.ensureBigTable(ctx)
		}
		if w.bt == nil {
			return uistyles.PanelContentStyle.
				Width(w.width).
				Height(w.height).
				Align(lipgloss.Center).
				Render("Loading...")
		}
		w.bt.SetSize(ctx, max(1, w.width), max(1, w.height))
		w.bt.SetFocused(ctx, focused)
		tableView := viewString(w.bt.View())
		if n := w.folderNotice(); n.Problem != "" {
			tableView = w.withNotice(tableView, n)
		}
		return lipgloss.NewStyle().
			Background(uistyles.Current().Background).
			Width(w.width).
			Height(w.height).
			Render(tableView)
	}

	if len(w.items) == 0 {
		if lines := noticeLines(w.notice, w.width); len(lines) > 0 {
			return uistyles.PanelContentStyle.
				Width(w.width).
				Height(w.height).
				Render(strings.Join(lines[:min(len(lines), max(1, w.height))], "\n"))
		}
		return uistyles.PanelContentStyle.
			Width(w.width).
			Height(w.height).
			Align(lipgloss.Center).
			Render("No items")
	}

	visibleHeight := max(0, w.height-1)
	start := w.scroll
	end := min(start+visibleHeight, len(w.items))
	lines := make([]string, 0, visibleHeight)
	for i := start; i < end; i++ {
		lines = append(lines, w.renderItem(w.items[i], i == w.selected && focused))
	}
	for len(lines) < w.height {
		lines = append(lines, uistyles.PanelContentStyle.Width(w.width).Render(""))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (w *Widget) renderItem(item Item, selected bool) string {
	name := item.Name
	if name == "" && item.Item != nil {
		if _, cells, _, ok := item.Columns(); ok && len(cells) > 0 {
			name = cells[0]
		}
	}
	prefix := " "
	if item.Item != nil {
		if back, ok := item.Item.(models.Back); ok && back.IsBack() {
			prefix = "/"
			name = ".."
		} else if _, ok := item.Item.(models.Enterable); ok {
			prefix = "/"
		}
	}
	text := prefix + name
	if len(text) > w.width {
		text = text[:w.width]
	}
	style := uistyles.PanelItemStyle.Width(w.width)
	if selected {
		style = uistyles.PanelItemSelectedStyle.Width(w.width)
	}
	if item.Selected {
		style = style.Foreground(uistyles.Current().Marked).Bold(true)
	}
	return style.Render(text)
}

// --- selection helpers -----------------------------------------------------

// tableHeaderLines is the column header the table draws above its rows.
const tableHeaderLines = 1

func (w *Widget) selectByVisibleRow(ctx context.Context, row int, button tea.MouseButton) tea.Cmd {
	if row < 0 {
		return nil
	}
	if w.useFolder && w.folder != nil && w.bt != nil {
		// row counts from the table's header line; VisibleRowID counts
		// data rows only.
		if id, ok := w.bt.VisibleRowID(row - tableHeaderLines); ok {
			w.SelectByRowID(ctx, id)
			if button == tea.MouseRight {
				return w.invoke(ctx, panelcontent.ActionMenu)
			}
		}
		return nil
	}
	idx := w.scroll + row
	if idx >= 0 && idx < len(w.items) {
		w.selected = idx
		w.adjustScroll()
		w.saveCurrentPosition()
		if button == tea.MouseRight {
			return w.invoke(ctx, panelcontent.ActionMenu)
		}
	}
	return nil
}

func (w *Widget) toggleSelection() {
	if len(w.items) == 0 || w.selected < 0 || w.selected >= len(w.items) {
		return
	}
	w.items[w.selected].Selected = !w.items[w.selected].Selected
	if w.items[w.selected].Selected && w.selected < len(w.items)-1 {
		w.selected++
		w.adjustScroll()
	}
}

func (w *Widget) moveUp() {
	if w.selected > 0 {
		w.selected--
		w.adjustScroll()
	}
}

func (w *Widget) moveDown() {
	if w.selected < len(w.items)-1 {
		w.selected++
		w.adjustScroll()
	}
}

func (w *Widget) moveToTop() {
	w.selected = 0
	w.scroll = 0
}

func (w *Widget) moveToBottom() {
	if len(w.items) > 0 {
		w.selected = len(w.items) - 1
		w.scroll = max(0, len(w.items)-w.visibleHeight())
	}
}

func (w *Widget) pageUp() {
	pageSize := w.visibleHeight()
	w.selected = max(0, w.selected-pageSize)
	w.scroll = max(0, w.scroll-pageSize)
}

func (w *Widget) pageDown() {
	pageSize := w.visibleHeight()
	w.selected = min(len(w.items)-1, w.selected+pageSize)
	w.scroll = min(max(0, len(w.items)-w.visibleHeight()), w.scroll+pageSize)
}

func (w *Widget) enterItem(ctx context.Context) tea.Cmd {
	if !w.useFolder || w.folder == nil || w.folderHandler == nil {
		return nil
	}
	w.syncFromFolder(ctx)
	if len(w.items) == 0 {
		return nil
	}
	rows := w.folderLines(ctx, min(max(w.cursor(), 0), len(w.items)-1), 1)
	if len(rows) == 0 {
		return nil
	}
	row := rows[0]
	id, _, _, _ := row.Columns()
	if back, ok := row.(models.Back); ok && back.IsBack() {
		w.folderHandler(true, id, nil)
		return nil
	}
	if action, ok := row.(models.ConfirmedAction); ok {
		return func() tea.Msg { return models.ConfirmRequest{Action: action} }
	}
	if mr, ok := row.(models.MessageRow); ok {
		msg := mr.EnterMessage()
		return func() tea.Msg { return msg }
	}
	if launcher, ok := row.(models.ExecLauncher); ok {
		if item, ok := row.(models.Item); ok {
			mode := launcher.ExecMode()
			return func() tea.Msg { return models.ExecRequest{Item: item, Mode: mode} }
		}
	}
	if link, ok := row.(models.ObjectLink); ok {
		return func() tea.Msg { return models.OpenObjectRequest{Link: link} }
	}
	enterable, ok := row.(models.Enterable)
	if !ok {
		// A leaf row opens like F3 does, as mc's Enter opens a file: a
		// logs row streams its log, a key or file shows its content. The
		// panel does nothing where F3 is not offered.
		return w.invoke(ctx, panelcontent.ActionView)
	}
	next, err := enterable.Enter()
	if err != nil || next == nil {
		return nil
	}
	w.folderHandler(false, id, next)
	return nil
}

// Namespace reports the active namespace when the backing folder exposes one.
func (w *Widget) Namespace() string {
	if w.folder == nil {
		return ""
	}
	if ns, ok := w.folder.(interface{ Namespace() string }); ok {
		return ns.Namespace()
	}
	return ""
}

func (w *Widget) adjustScroll() {
	visible := w.visibleHeight()
	if w.selected < w.scroll {
		w.scroll = w.selected
	} else if w.selected >= w.scroll+visible {
		w.scroll = max(w.selected-visible+1, 0)
	}
}

func (w *Widget) visibleHeight() int {
	return max(1, w.height-2)
}

func (w *Widget) saveCurrentPosition() {
	path := w.currentPath()
	if path == "" {
		return
	}
	cur, top, _ := w.viewport()
	w.positionMemory[path] = PositionInfo{
		Selected:  cur,
		ScrollTop: top,
	}
}

func (w *Widget) currentPath() string {
	if w.deps.Path == nil {
		return ""
	}
	return w.deps.Path()
}

func isBackItem(it Item) bool {
	if it.Name == ".." {
		return true
	}
	if it.Item != nil {
		if back, ok := it.Item.(models.Back); ok {
			return back.IsBack()
		}
	}
	return false
}

// --- folder helpers --------------------------------------------------------

func (w *Widget) syncFromFolder(ctx context.Context) {
	if !w.useFolder || w.folder == nil {
		return
	}
	rowCount := w.folderLen(ctx)
	rows := w.folderLines(ctx, 0, rowCount)
	items := make([]Item, 0, len(rows)+1)
	for _, row := range rows {
		if back, ok := row.(models.Back); ok && back.IsBack() {
			if itemRow, ok := row.(models.Item); ok {
				items = append(items, Item{Item: itemRow, Name: ".."})
			} else {
				items = append(items, Item{Name: ".."})
			}
			continue
		}
		itemRow, ok := row.(models.Item)
		if !ok {
			continue
		}
		_, rcells, _, _ := itemRow.Columns()
		displayName := ""
		if len(rcells) > 0 {
			displayName = rcells[0]
			if after, ok0 := strings.CutPrefix(displayName, "/"); ok0 {
				displayName = after
			}
		}
		items = append(items, Item{Item: itemRow, Name: displayName})
	}
	w.items = items
}

func (w *Widget) folderLen(ctx context.Context) int {
	if !w.useFolder || w.folder == nil {
		return 0
	}
	return w.folder.Len(ctx)
}

func (w *Widget) folderLines(ctx context.Context, top, num int) []table.Row {
	if !w.useFolder || w.folder == nil {
		return nil
	}
	return w.folder.Lines(ctx, top, num)
}

func (w *Widget) folderItemByID(ctx context.Context, id string) (models.Item, bool) {
	if !w.useFolder || w.folder == nil {
		return nil, false
	}
	return w.folder.ItemByID(ctx, id)
}

func (w *Widget) selectedRowID(ctx context.Context) string {
	if !w.useFolder || w.folder == nil {
		return ""
	}
	if w.bt != nil {
		if id, ok := w.bt.CurrentID(ctx); ok {
			return id
		}
		return ""
	}
	limit := w.folderLen(ctx)
	if w.selected < 0 || w.selected >= limit {
		return ""
	}
	rows := w.folderLines(ctx, w.selected, 1)
	if len(rows) == 0 {
		return ""
	}
	id, _, _, ok := rows[0].Columns()
	if !ok {
		return ""
	}
	return id
}

func (w *Widget) ensureBigTable(ctx context.Context) {
	if w.folder == nil {
		return
	}
	_ = w.folderLen(ctx)
	rawCols := w.folder.Columns()
	cols := headerColumns(w.folder, rawCols)
	w.lastColTitles = columnsToTitles(rawCols)
	w.lastHeader = columnsToTitles(cols)
	bt := table.NewBigTable(cols, newDisplayList(w.folder), max(1, w.width), max(1, w.height))
	bt.SetMode(ctx, w.tableMode)
	w.decorateBigTable(ctx, &bt)
	w.bt = &bt
	w.marksGen++
}

func (w *Widget) decorateBigTable(ctx context.Context, bt *table.BigTable) {
	st := table.DefaultStyles()
	st.Header = uistyles.PanelTableHeaderStyle
	st.Cell = uistyles.PanelItemStyle
	st.Selector = uistyles.PanelItemSelectedStyle
	pal := uistyles.Current()
	st.Marked = lipgloss.NewStyle().Foreground(pal.Marked).Bold(true)
	st.Border = lipgloss.NewStyle().
		Foreground(pal.Frame).
		Background(pal.Background).
		BorderForeground(pal.Frame).
		BorderBackground(pal.Background)
	bt.SetStyles(st)
	bt.BorderVertical(ctx, true)
}

// --- helpers ----------------------------------------------------------------

func (w *Widget) invoke(ctx context.Context, action panelcontent.Action) tea.Cmd {
	if w.deps.InvokeAction == nil {
		return nil
	}
	return w.deps.InvokeAction(ctx, action)
}

func (w *Widget) selectionCmd(ctx context.Context, prev string, cmds ...tea.Cmd) tea.Cmd {
	if w.deps.SelectionChanged != nil {
		cmds = append(cmds, w.deps.SelectionChanged(ctx, w.selectionSnapshot(ctx)))
	}
	return tea.Batch(cmds...)
}

func (w *Widget) selectionSnapshot(ctx context.Context) panelcontent.Selection {
	selection := panelcontent.Selection{}
	if w.deps.Path != nil {
		selection.Path = w.deps.Path()
	}
	selection.ID = w.CurrentSelectionID(ctx)
	if current := w.CurrentItem(ctx); current != nil && current.Item != nil {
		selection.Item = current.Item
	}
	return selection
}

// Sort marks after the title of the sorted column: ascending and descending
// by value, the signs mc's UTF-8 skins use.
const (
	sortMarkAsc  = "↑"
	sortMarkDesc = "↓"
)

// headerColumns returns cols with the sort mark on the sorted column.
func headerColumns(f models.Folder, cols []table.Column) []table.Column {
	sortable, ok := f.(models.ObjectSortable)
	if !ok {
		return cols
	}
	mark, ok := sortable.SortMark()
	if !ok || mark.Column < 0 || mark.Column >= len(cols) {
		return cols
	}
	out := append([]table.Column(nil), cols...)
	sign := sortMarkAsc
	if mark.Desc {
		sign = sortMarkDesc
	}
	out[mark.Column].Title = strings.TrimRight(out[mark.Column].Title, " ") + sign
	return out
}

func columnsToTitles(cols []table.Column) []string {
	out := make([]string, len(cols))
	for i := range cols {
		out[i] = cols[i].Title
	}
	return out
}

func viewString(view tea.View) string {
	return view.Content
}

// QuickSearch selects the first row whose name starts with prefix, ignoring
// case, like mc's quick search. It looks from the selection on (after it,
// when next) and wraps around. It reports whether a row matched.
func (w *Widget) QuickSearch(ctx context.Context, prefix string, next bool) bool {
	if prefix == "" || !w.useFolder || w.folder == nil {
		return false
	}
	w.syncFromFolder(ctx)
	n := len(w.items)
	if n == 0 {
		return false
	}
	start := max(0, w.cursor())
	if next {
		start++
	}
	q := strings.ToLower(prefix)
	for k := range n {
		it := w.items[(start+k)%n]
		if it.Item == nil {
			continue
		}
		if back, ok := it.Item.(models.Back); ok && back.IsBack() {
			continue
		}
		name := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(it.Name), "/"))
		if !strings.HasPrefix(name, q) {
			continue
		}
		id, _, _, _ := it.Item.Columns()
		w.SelectByRowID(ctx, id)
		w.saveCurrentPosition()
		return true
	}
	return false
}
