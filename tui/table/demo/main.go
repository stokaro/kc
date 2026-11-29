// Command demo shows two tables over the same 1,000 rows of made-up data,
// side by side, with a status column that changes every second. It needs
// nothing but a terminal.
//
// Usage, from the tui module:
//
//	go run ./table/demo [slice|linked]
//
// The argument picks the List: a SliceList (the default) or a LinkedList.
// Tab moves the focus to the other table, which takes the table keys
// (arrows, PgUp, PgDn, Home, End, Insert). m switches between ModeScroll
// and ModeFit, b turns the column separators on and off, i inserts a row
// after the cursor, d or Delete removes the row under it, t swaps the
// List type, and q or C-c quits.
package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	table "github.com/stokaro/kc/tui/table"
)

type app struct {
	left    table.BigTable
	right   table.BigTable
	focus   int // 0=left, 1=right
	bstateL int
	bstateR int
}

func newApp(provider string) app {
	cols := make([]table.Column, 10)
	for c := range 10 {
		// No fixed widths in the demo; BigTable computes widths from visible data in ModeScroll.
		cols[c] = table.Column{Title: fmt.Sprintf("Col%02d", c+1)}
	}
	// Build a demo List provider with ASCII cells and per-cell styles.
	base := makeBaseRows(1000, 20) // ASCII text only
	colStyles := []*lipgloss.Style{
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#93C5FD"))), // ID
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF"))), // Status (value-specific override below)
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#A78BFA"))),
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#60A5FA"))),
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#34D399"))),
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#FBBF24"))),
		new(lipgloss.NewStyle().Foreground(lipgloss.Color("#F472B6"))),
	}
	rows := make([]table.Row, 0, len(base))
	for i := range base {
		cells := base[i]
		// Build styles per cell; override status column based on value.
		styles := make([]*lipgloss.Style, len(cells))
		for c := range cells {
			var st *lipgloss.Style
			if c < len(colStyles) {
				st = colStyles[c]
			}
			if c == 1 { // status column override
				switch cells[c] {
				case "ERROR":
					st = new(lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444")))
				case "WARN":
					st = new(lipgloss.NewStyle().Foreground(lipgloss.Color("#EAB308")))
				case "OK":
					st = new(lipgloss.NewStyle().Foreground(lipgloss.Color("#22C55E")))
				}
			}
			if st == nil {
				s := lipgloss.NewStyle()
				st = &s
			}
			styles[c] = st
		}
		rows = append(rows, &table.SimpleRow{ID: fmt.Sprintf("id-%04d", i+1), Cells: cells, Styles: styles})
	}
	var list table.List
	switch strings.ToLower(provider) {
	case "linked", "ll", "dll":
		list = table.NewLinkedList(rows)
	default:
		list = table.NewSliceList(rows)
	}
	ctx := context.Background()
	left := table.NewBigTable(cols, list, 100, 28)
	right := table.NewBigTable(cols, list, 100, 28)
	// Apply Norton Commander-inspired color scheme (table only)
	st := table.DefaultStyles()
	// Classic NC inside the table: light gray text, cyan selection, yellow headers
	st.Cell = st.Cell.Foreground(lipgloss.Color("#C0C0C0")).Background(lipgloss.Color("#0000AA"))
	st.Header = st.Header.Foreground(lipgloss.Color("#FFFF00")).Background(lipgloss.Color("#0000AA"))
	st.Selector = lipgloss.NewStyle().Background(lipgloss.Color("#00AAAA")).Foreground(lipgloss.Color("#000000"))
	left.SetStyles(st)
	right.SetStyles(st)
	// start with no inner separators (no outside borders are ever rendered)
	left.BorderVertical(ctx, false)
	right.BorderVertical(ctx, false)
	left.Focus(ctx)
	right.Blur(ctx)
	return app{left: left, right: right, focus: 0, bstateL: 0, bstateR: 0}
}

func (a app) Init() tea.Cmd {
	// Kick off a 1s tick to drive periodic row updates.
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return t })
}

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	ctx := context.Background()
	switch v := msg.(type) {
	case tea.KeyMsg:
		if cmd, ok := a.handleKey(ctx, v.String()); ok {
			return a, cmd
		}
	case tea.WindowSizeMsg:
		// Reserve one line for the demo help header
		totalW := v.Width
		bodyH := v.Height - 1
		sep := 1
		lw := (totalW - sep) / 2
		rw := totalW - sep - lw
		a.left.SetSize(ctx, lw, bodyH)
		a.right.SetSize(ctx, rw, bodyH)
		// keep ticking once per second
		return a, tea.Tick(time.Second, func(t time.Time) tea.Msg { return t })
	}
	var cmds []tea.Cmd
	// Handle 1s tick by time.Time message
	if _, ok := msg.(time.Time); ok {
		// Randomly update ~10% of rows' Col02 status on each table.
		a.randomlyUpdateStatuses(&a.left, 0.10)
		a.randomlyUpdateStatuses(&a.right, 0.10)
		// Schedule next tick
		cmds = append(cmds, tea.Tick(time.Second, func(t time.Time) tea.Msg { return t }))
	}
	if a.focus == 0 {
		if c1, c2 := a.left.Update(msg); c1 != nil || c2 != nil {
			cmds = append(cmds, c1, c2)
		}
	} else {
		if c1, c2 := a.right.Update(msg); c1 != nil || c2 != nil {
			cmds = append(cmds, c1, c2)
		}
	}
	return a, tea.Batch(cmds...)
}

// handleKey runs a demo key. It reports whether the key was one.
func (a *app) handleKey(ctx context.Context, key string) (tea.Cmd, bool) {
	cur := &a.left
	if a.focus == 1 {
		cur = &a.right
	}
	switch key {
	case "q", "ctrl+c":
		return tea.Quit, true
	case "m":
		cur.ToggleMode(ctx)
	case "i":
		insertRow(ctx, cur)
	case "d", "delete":
		removeRow(ctx, cur)
	case "t":
		toggleProvider(ctx, cur)
	case "b":
		a.cycleBorder(ctx)
	case "tab":
		a.switchFocus(ctx)
	default:
		return nil, false
	}
	return nil, true
}

// insertRow inserts a new row after the current one.
func insertRow(ctx context.Context, cur *table.BigTable) {
	id, ok := cur.CurrentID(ctx)
	if !ok {
		return
	}
	nr := table.SimpleRow{ID: fmt.Sprintf("id-%d", time.Now().UnixNano()%1_000_000_000)}
	nr.SetColumn(0, nr.ID, nil)
	nr.SetColumn(1, "OK", nil)
	nr.SetColumn(2, "inserted row", nil)
	switch l := cur.GetList().(type) {
	case *table.SliceList:
		l.InsertAfter(id, nr)
		cur.SetList(ctx, l)
	case *table.LinkedList:
		l.InsertAfterID(id, nr)
		cur.SetList(ctx, l)
	}
}

// removeRow removes the current row.
func removeRow(ctx context.Context, cur *table.BigTable) {
	id, ok := cur.CurrentID(ctx)
	if !ok {
		return
	}
	switch l := cur.GetList().(type) {
	case *table.SliceList:
		l.RemoveIDs(id)
		cur.SetList(ctx, l)
	case *table.LinkedList:
		l.RemoveIDs(id)
		cur.SetList(ctx, l)
	}
}

// toggleProvider switches the list between the slice and the linked list
// implementation.
func toggleProvider(ctx context.Context, cur *table.BigTable) {
	list := cur.GetList()
	src := table.LinesToRows(list.Lines(ctx, 0, list.Len(ctx)))
	if _, isSlice := cur.GetList().(*table.SliceList); isSlice {
		cur.SetList(ctx, table.NewLinkedList(src))
	} else {
		cur.SetList(ctx, table.NewSliceList(src))
	}
}

// cycleBorder cycles the inner border presets of the focused table only (no
// outside frame, no underline): 0 none, 1 verticals.
func (a *app) cycleBorder(ctx context.Context) {
	if a.focus == 0 {
		a.bstateL = (a.bstateL + 1) % 2
		a.left.BorderVertical(ctx, a.bstateL == 1)
	} else {
		a.bstateR = (a.bstateR + 1) % 2
		a.right.BorderVertical(ctx, a.bstateR == 1)
	}
}

// switchFocus moves the focus between the left and the right table; the
// outer model routes the keys.
func (a *app) switchFocus(ctx context.Context) {
	if a.focus == 0 {
		a.focus = 1
		a.left.Blur(ctx)
		a.right.Focus(ctx)
	} else {
		a.focus = 0
		a.right.Blur(ctx)
		a.left.Focus(ctx)
	}
}

func (a app) View() tea.View {
	modes := []string{"none", "verticals"}
	cur := modes[a.bstateL]
	if a.focus == 1 {
		cur = modes[a.bstateR]
	}
	help := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A8FF60")).Render(
		fmt.Sprintf("Tab: switch | Left/Right | Up/Down | PgUp/PgDn | Home/End | m: mode(Auto/Fit) | b: borders(%s) | i: insert | d/Del: delete | t: provider", cur),
	)
	// Join table views side by side with a space separator.
	leftView := a.left.View()
	rightView := a.right.View()
	body := joinSideBySide(viewString(leftView), viewString(rightView), " ")
	view := tea.NewView(strings.Join([]string{help, body}, "\n"))
	view.AltScreen = true
	return view
}

// joinSideBySide merges two multi-line strings with a separator between columns.
func joinSideBySide(aStr, bStr, sep string) string {
	aLines := strings.Split(strings.TrimRight(aStr, "\n"), "\n")
	bLines := strings.Split(strings.TrimRight(bStr, "\n"), "\n")
	n := max(len(bLines), len(aLines))
	out := make([]string, n)
	for i := range n {
		var l, r string
		if i < len(aLines) {
			l = aLines[i]
		}
		if i < len(bLines) {
			r = bLines[i]
		}
		out[i] = l + sep + r
	}
	return strings.Join(out, "\n")
}

func viewString(view tea.View) string {
	return view.Content
}

func main() {
	provider := ""
	if len(os.Args) > 1 {
		provider = os.Args[1]
	}
	if _, err := tea.NewProgram(newApp(provider)).Run(); err != nil {
		fmt.Println("error:", err)
	}
}

// randomlyUpdateStatuses updates approx p fraction of rows' status (Col02) to a random value.
// It mutates the underlying SimpleRow in place and refreshes the table view without touching the list.
func (a app) randomlyUpdateStatuses(bt *table.BigTable, p float64) {
	list := bt.GetList()
	ctx := context.Background()
	n := list.Len(ctx)
	if n == 0 || p <= 0 {
		bt.Refresh(ctx)
		return
	}
	count := max(int(float64(n)*p), 1)
	statuses := []string{"OK", "WARN", "ERROR"}
	for range count {
		idx := rand.IntN(n) // #nosec G404 -- demo data, not a secret
		rows := list.Lines(ctx, idx, 1)
		if len(rows) != 1 {
			continue
		}
		if r, ok := rows[0].(*table.SimpleRow); ok {
			val := statuses[rand.IntN(len(statuses))] // #nosec G404 -- demo data, not a secret
			// Optional: color-code style similar to initial demo setup
			var st *lipgloss.Style
			switch val {
			case "ERROR":
				st = new(lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444")))
			case "WARN":
				st = new(lipgloss.NewStyle().Foreground(lipgloss.Color("#EAB308")))
			case "OK":
				st = new(lipgloss.NewStyle().Foreground(lipgloss.Color("#22C55E")))
			}
			r.SetColumn(1, val, st)
		}
	}
	bt.Refresh(ctx)
}

func makeBaseRows(nRows, nCols int) [][]string {
	rows := make([][]string, nRows)
	for r := range nRows {
		row := make([]string, nCols)
		for c := range nCols {
			switch c {
			case 0:
				row[c] = fmt.Sprintf("id-%04d", r+1)
			case 1:
				switch {
				case r%15 == 0:
					row[c] = "ERROR"
				case r%5 == 0:
					row[c] = "WARN"
				default:
					row[c] = "OK"
				}
			default:
				row[c] = fmt.Sprintf("row=%04d col=%02d sample colored content that is fairly long", r+1, c+1)
			}
		}
		rows[r] = row
	}
	return rows
}
