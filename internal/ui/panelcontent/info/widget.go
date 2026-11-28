// Package info is the Info panel mode, after mc's Info panel (C-x i): bars
// for CPU, memory, pods and disk of what the other panel shows, a sparkline
// of the measured usage, and the pods that use the most memory.
package info

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/investigation"
	models "github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/internal/ui/kittygfx"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
	uistyles "github.com/stokaro/kc/internal/ui/styles"
)

const (
	// DefaultInterval is how often the widget reads the summary again. The
	// summary is cheap (the overview engine recomputes in the background);
	// reading it also keeps the engine running.
	DefaultInterval = time.Second
	labelWidth      = 7
	// maxBarCells keeps a bar readable at any pane width: its percentage
	// follows it instead of the pane's right edge, and the room after it
	// takes the first line under the bar (ADR 0176).
	maxBarCells = 40
	// minBarCells is the narrowest bar; a narrower pane moves the
	// percentage and the marks to the next line instead of cutting them.
	minBarCells = 4
	// readableBarCells is the shortest bar that keeps the attention marks
	// on its line; below it the marks move to the next line.
	readableBarCells = 10
	// compactWidth is the pane width below which Info uses its compact
	// layout: lines under a bar start two cells in, the lines under a bar
	// that need no attention are left out, and a top pod's name goes on
	// its own line when it does not fit after the numbers.
	compactWidth = 48
)

// Summarizer is the data behind the widget: models.OverviewInfo.
type Summarizer interface {
	Summary(focus models.InfoFocus) models.InfoSummary
	Close()
}

// Target is what the other panel shows. Resolve builds it on the UI
// goroutine; it must not do I/O.
type Target struct {
	// Key identifies the scope (context and namespace). A new key opens a
	// new Summarizer and starts a new history.
	Key string
	// Cluster identifies the connection without the namespace. The bars
	// of the scope and of a node cover every namespace, so their history
	// is kept per Cluster: a namespace switch does not restart it. Empty
	// uses Key.
	Cluster string
	// Label is the scope as the frame shows it.
	Label string
	// Node narrows the summary to one node when the other panel's cursor
	// is on a node.
	Node string
	// Workload narrows the summary to one workload when the other panel's
	// cursor is on a Deployment, StatefulSet, DaemonSet, ReplicaSet, Job or
	// CronJob. It wins over Node.
	Workload *models.InfoWorkload
	// PromHistory reads the past usage of Workload from a metrics backend. Nil
	// when no backend is configured for the context, no workload is
	// selected, or the row is a finding (Finding wins).
	PromHistory *PromHistorySource
	// Finding replaces the summary when the other panel's cursor is on an
	// overview finding. Resolve builds it from the overview's latest report,
	// so it is never older than the row it describes.
	Finding *models.FindingPreview
	// Open creates the Summarizer for Key.
	Open func() Summarizer
	// Hint replaces the summary when Open is nil (no cluster yet).
	Hint string
}

// Options configure a widget.
type Options struct {
	Resolve  func(context.Context) Target
	Interval time.Duration
	Now      func() time.Time
	// Window returns the investigation window and the time zone of its
	// label; nil or an off window shows nothing about it.
	Window func() (investigation.Window, *time.Location)
	// Images draws the bars and the usage history as images; nil draws
	// text. Each Info panel has its own, with image IDs no other panel or
	// the dashboard uses.
	Images *kittygfx.Images
	// Tick starts the timer that ends the settling of a resize; nil is
	// tea.Tick.
	Tick func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
}

// tickMsg re-reads the summary. It is a BackgroundMsg, so it reaches the
// widget behind a dialog too.
type tickMsg struct {
	w   *Widget
	gen int
}

func (tickMsg) WidgetBackground() {}

// Widget renders the summary of the other panel's scope.
type Widget struct {
	deps panelcontent.WidgetDeps
	opts Options

	active bool
	gen    int

	target  Target
	src     Summarizer
	summary models.InfoSummary
	history map[string]*history
	prom    promHistoryState

	// width and height are the last content size; offset is the first
	// line shown. focus is the namespace/name of the selected top pod, ""
	// for none: a live update keeps it while the pod is listed.
	width, height int
	offset        int
	focus         string

	pics pictureState
}

// New returns an Info widget.
func New(deps panelcontent.WidgetDeps, opts Options) *Widget {
	if opts.Interval <= 0 {
		opts.Interval = DefaultInterval
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Widget{deps: deps, opts: opts, history: make(map[string]*history)}
}

// Init reads the summary at once and starts the ticks.
func (w *Widget) Init(ctx context.Context) tea.Cmd {
	if !w.active {
		return nil
	}
	w.refresh(ctx)
	return tea.Batch(w.tick(), w.promHistoryCmd(), w.startPictures())
}

func (w *Widget) tick() tea.Cmd {
	msg := tickMsg{w: w, gen: w.gen}
	return tea.Tick(w.opts.Interval, func(time.Time) tea.Msg { return msg })
}

// Update handles the widget's own ticks, its size, and the keys and mouse
// events that scroll it and select a top pod.
func (w *Widget) Update(ctx context.Context, msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case promHistoryMsg:
		if m.w != w {
			return nil, false
		}
		w.takePromHistory(m)
		return nil, true
	case tickMsg:
		if m.w != w {
			return nil, false
		}
		if m.gen != w.gen || !w.active {
			return nil, true
		}
		w.refresh(ctx)
		return tea.Batch(w.tick(), w.promHistoryCmd(), w.syncPictures()), true
	case pictureMsg:
		if m.w != w {
			return nil, false
		}
		return w.takePicture(m), true
	case settledMsg:
		if m.w != w {
			return nil, false
		}
		return w.settled(m), true
	case panelcontent.TerminalMsg:
		return w.takeTerminal(m)
	case tea.WindowSizeMsg:
		w.width, w.height = m.Width, m.Height
		return w.syncPictures(), true
	case tea.KeyMsg:
		return w.handleKey(m.String())
	case panelcontent.MouseMsg:
		return w.handleMouse(m)
	}
	return nil, false
}

// SetFocus starts the widget when its panel enters Info mode and stops the
// engine behind it when the panel leaves the mode.
func (w *Widget) SetFocus(_ context.Context, focused bool) {
	if focused == w.active {
		return
	}
	w.active = focused
	w.gen++
	if !focused {
		w.closeSource()
	}
}

// Teardown stops the engine.
func (w *Widget) Teardown(context.Context) {
	w.active = false
	w.gen++
	w.closeSource()
}

func (w *Widget) closeSource() {
	if w.src != nil {
		w.src.Close()
		w.src = nil
	}
	w.stopPromHistory()
	w.target = Target{}
}

// OnSelectionChanged follows the other panel: a new scope or node shows at
// once instead of on the next tick.
func (w *Widget) OnSelectionChanged(ctx context.Context, _ panelcontent.Selection) tea.Cmd {
	if !w.active {
		return nil
	}
	w.refresh(ctx)
	return tea.Batch(w.promHistoryCmd(), w.syncPictures())
}

// rereader is a Summarizer that can recompute its summary on request;
// models.OverviewInfo is one.
type rereader interface {
	Reread()
}

// Reread reads the summary now (C-r) instead of on the next tick, asks the
// source to recompute, and starts the tick period over. The recomputed
// summary shows within a tick.
func (w *Widget) Reread(ctx context.Context) tea.Cmd {
	if !w.active {
		return nil
	}
	w.refresh(ctx)
	if r, ok := w.src.(rereader); ok {
		r.Reread()
	}
	w.gen++ // the pending tick is stale; the new one starts the period over
	var err error
	if w.summary.Err != "" {
		err = errors.New(w.summary.Err)
	}
	return tea.Batch(w.tick(), w.promHistoryCmd(), w.syncPictures(), panelcontent.RereadDone(err, ""))
}

// refresh resolves the target, swaps the source when the scope changed and
// reads the summary.
func (w *Widget) refresh(ctx context.Context) {
	var t Target
	if w.opts.Resolve != nil {
		t = w.opts.Resolve(ctx)
	}
	if t.Key != w.target.Key || w.src == nil {
		if w.src != nil {
			w.src.Close()
			w.src = nil
		}
		if t.Open != nil {
			w.src = t.Open()
		}
	}
	if !sameScope(t, w.target) {
		// Another scope, node or workload starts at the top, unselected.
		w.offset, w.focus = 0, ""
	}
	w.target = t
	if w.src == nil {
		w.summary = models.InfoSummary{}
		w.focus = ""
		return
	}
	w.summary = w.src.Summary(models.InfoFocus{Node: t.Node, Workload: t.Workload})
	if w.focusIndex() < 0 {
		w.focus = ""
	}
	w.record()
}

// sameScope reports whether a and b show the same scope, node, workload
// and overview finding.
func sameScope(a, b Target) bool {
	if a.Key != b.Key || a.Node != b.Node || (a.Workload == nil) != (b.Workload == nil) || findingID(a) != findingID(b) {
		return false
	}
	return a.Workload == nil || *a.Workload == *b.Workload
}

// findingID is the overview finding a target previews, or "".
func findingID(t Target) string {
	if t.Finding == nil {
		return ""
	}
	return t.Finding.ID
}

// historyKey separates the samples of the cluster, each node and each
// workload. A workload key carries its full GVR. The cluster and node bars
// sum every namespace, so their key leaves the namespace out.
func (w *Widget) historyKey() string {
	if wl := w.target.Workload; wl != nil {
		return w.target.Key + "|" + wl.GVR.String() + "|" + wl.Namespace + "/" + wl.Name
	}
	cluster := w.target.Cluster
	if cluster == "" {
		cluster = w.target.Key
	}
	return cluster + "|" + w.target.Node
}

// record adds a sample when the usage was measured again. Without a
// measurement time it dates the sample by the read.
func (w *Widget) record() {
	at := w.summary.UsageAt
	if at.IsZero() {
		at = w.summary.UsageReadAt
	}
	if at.IsZero() {
		return
	}
	cpu, mem := usagePercents(w.summary)
	if cpu == nil && mem == nil {
		return
	}
	h := w.history[w.historyKey()]
	if h == nil {
		h = &history{}
		w.history[w.historyKey()] = h
	}
	h.add(at, cpu, mem)
}

// usagePercents returns the CPU and the memory bar that show usage, each
// nil when its bar does not. A measurement that is not available adds no
// sample, never a zero, and does not keep the other one out.
func usagePercents(s models.InfoSummary) (cpu, mem *usageSample) {
	for _, b := range s.Bars {
		if !b.Known || !b.Usage {
			continue
		}
		switch b.Label {
		case "CPU":
			cpu = &usageSample{percent: b.Percent, base: b.Base}
		case "Memory":
			mem = &usageSample{percent: b.Percent, base: b.Base}
		}
	}
	return cpu, mem
}

// View renders the visible part of the bars, sparklines and top pods.
// With images on, a bar or a sparkline whose picture the terminal has is
// drawn as that picture.
func (w *Widget) View(_ context.Context, frame panelcontent.Frame) tea.View {
	w.width, w.height = frame.Size.Width, frame.Size.Height
	return tea.NewView(strings.Join(w.render(frame.Size.Width, frame.Size.Height, true), "\n"))
}

// TextView is View with every picture as its text: a still picture of
// the panel (C-x f) must not show images the widget goes on replacing.
func (w *Widget) TextView(_ context.Context, frame panelcontent.Frame) tea.View {
	w.width, w.height = frame.Size.Width, frame.Size.Height
	return tea.NewView(strings.Join(w.render(frame.Size.Width, frame.Size.Height, false), "\n"))
}

// lines are the height lines of the content from the scroll offset, which
// they clamp, with the selected top pod highlighted.
func (w *Widget) lines(width, height int) []string { return w.render(width, height, false) }

// render is lines, with the pictures placed when pictures is set.
func (w *Widget) render(width, height int, pictures bool) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	all := w.content(width)
	w.offset = clampOffset(w.offset, len(all), height)
	end := min(len(all), w.offset+height)
	focus := w.focusIndex()
	out := make([]string, 0, end-w.offset)
	for _, l := range all[w.offset:end] {
		s := l.text
		if pictures {
			s = w.placePicture(l)
		}
		if focus >= 0 && l.consumer == focus {
			s = uistyles.PanelItemSelectedStyle.Width(width).Render(ansi.Strip(s))
		} else {
			s = uistyles.KeepPanelColors(s)
		}
		out = append(out, s)
	}
	return out
}

// infoLine is one line of the content. consumer is the index of the top
// pod it shows, or -1. pic, when set, is a picture over some of its cells.
type infoLine struct {
	text     string
	consumer int
	pic      *picSlot
}

// content is every line at width. Long lines wrap with their indent
// instead of being cut, so no state word, unit or reason is lost.
func (w *Widget) content(width int) []infoLine {
	lines, _ := w.layout(width)
	return lines
}

// layout is content with the pictures its lines show when images are on.
func (w *Widget) layout(width int) ([]infoLine, []wanted) {
	if width <= 0 {
		return nil, nil
	}
	var out []infoLine
	var pics []wanted
	add := func(s string) { out = append(out, infoLine{text: ansi.Truncate(s, width, ""), consumer: -1}) }
	para := func(indent, s string) {
		for _, part := range wrapText(s, width-len(indent)) {
			add(indent + part)
		}
	}
	if p := w.target.Finding; p != nil {
		for _, line := range findingLines(*p, width) {
			add(line)
		}
		return out, nil
	}
	switch {
	case w.src == nil:
		hint := w.target.Hint
		if hint == "" {
			hint = "No cluster to show."
		}
		para(" ", hint)
		return out, nil
	case w.summary.Err != "" || w.summary.Loading:
		// The history comes from another source and still shows: a user
		// without cluster-wide reads may read Prometheus.
		if w.summary.Err != "" {
			para(" ", "Overview unavailable: "+w.summary.Err)
		} else {
			add(" Loading...")
		}
		for _, line := range w.promHistoryLines(width) {
			para(leadingSpaces(line), strings.TrimLeft(line, " "))
		}
		return out, nil
	}
	h := w.history[w.historyKey()]
	for _, line := range w.headLines(h) {
		for _, part := range wrapText(line.text, width-1) {
			add(" " + styled(part, line.health))
		}
	}
	add("")
	for _, p := range w.barsHead() {
		para(p.indent, p.text)
	}
	cells := barCells(w.summary.Bars, width)
	for _, b := range w.summary.Bars {
		lines, bp := barLines(b, h, w.opts.Now(), width, cells, w.images() != nil)
		for _, l := range lines {
			l.text = ansi.Truncate(l.text, width, "")
			out = append(out, l)
		}
		pics = append(pics, bp...)
	}
	for _, line := range w.promHistoryLines(width) {
		para(leadingSpaces(line), strings.TrimLeft(line, " "))
	}
	add("")
	para(" ", w.topTitle())
	if len(w.summary.Top) == 0 {
		para("   ", w.summary.TopNote)
	}
	cols := consumerColumns(w.summary.Top)
	for i, c := range w.summary.Top {
		for _, line := range consumerLines(c, w.summary.TopNamespace, cols, width) {
			out = append(out, infoLine{text: ansi.Truncate(line, width, ""), consumer: i})
		}
	}
	return out, pics
}

// barsHead is the title of the bars and, when there are none, the note
// that says why, once.
func (w *Widget) barsHead() []struct{ indent, text string } {
	var out []struct{ indent, text string }
	if t := w.summary.BarsTitle; t != "" {
		out = append(out, struct{ indent, text string }{" ", t})
	}
	if n := w.summary.BarsNote; n != "" {
		out = append(out, struct{ indent, text string }{"   ", n})
	}
	return out
}

// scopeText names what the summary is about: the workload or node under
// the other panel's cursor, or its scope.
func (w *Widget) scopeText() string {
	switch {
	case w.target.Workload != nil:
		return w.target.Workload.String()
	case w.target.Node != "":
		return "node " + w.target.Node
	}
	return w.target.Label
}

// usageText is usageAge as plain text with its state, so it wraps like
// the other lines and keeps its color on every line.
func (w *Widget) usageText() (string, models.RowHealth) {
	s := usageAge(w.summary, w.opts.Now())
	if plain := ansi.Strip(s); plain != s {
		return plain, models.RowHealthNotReady
	}
	return s, models.RowHealthUnknown
}

// topTitle heads the top pods.
func (w *Widget) topTitle() string {
	if w.summary.TopTitle != "" {
		return w.summary.TopTitle
	}
	return "Top pods by memory"
}

// consumerLines renders a top pod as "  2048Mi   120m  db/postgres-0".
// A long name wraps under itself; in a very narrow pane the whole entry
// wraps.
func consumerLines(c models.InfoConsumer, namespace string, cols [2]int, width int) []string {
	if width < compactWidth {
		return compactConsumerLines(c, namespace, cols, width)
	}
	prefix := fmt.Sprintf("   %8s %6s  ", c.Memory, c.CPU)
	name := c.Namespace + "/" + c.Name
	n := width - len(prefix)
	if n < 12 {
		var out []string
		for _, part := range wrapText(strings.TrimSpace(prefix)+"  "+name, width-3) {
			out = append(out, "   "+part)
		}
		return out
	}
	parts := wrapText(name, n)
	out := []string{prefix + parts[0]}
	for _, part := range parts[1:] {
		out = append(out, strings.Repeat(" ", len(prefix))+part)
	}
	return out
}

// leadingSpaces is the indent of line, which its wrapped lines keep.
func leadingSpaces(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " "))]
}

// wrapText splits plain text into lines of at most width cells, at spaces
// and, for longer words, inside them. Empty text is one empty line.
func wrapText(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	return strings.Split(ansi.Wrap(s, max(width, 1), ""), "\n")
}

// detailIndent is the indent of the lines under a bar: under the bar
// itself, or two cells in a compact pane.
func detailIndent(width int) string {
	if width < compactWidth {
		return "  "
	}
	return strings.Repeat(" ", labelWidth+1)
}

// barBlock is one bar with the lines under it, each in its own state, and
// the sparkline of its usage samples in h (nil when none) with the line
// that says what the sparkline covers. When the bar leaves room on its
// line, the first line under it moves up next to it.
func barBlock(b models.InfoBar, h *history, now time.Time, width, cells int) []string {
	lines, _ := barLines(b, h, now, width, cells, false)
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.text
	}
	return out
}

// barLines is barBlock, with pictures when gfx is set: the bar as a
// gauge over the cells of the text bar, and the sparkline as a picture
// of sparkRows rows over its frame, with the scale and the span after
// it, one per row.
func barLines(b models.InfoBar, h *history, now time.Time, width, cells int, gfx bool) ([]infoLine, []wanted) {
	lb := lineBuf{indent: detailIndent(width), width: width}
	pics := barHead(&lb, b, width, cells, gfx)
	if pic, ok := historyLines(&lb, b, h, now, width, gfx); ok {
		pics = append(pics, pic)
	}
	return lb.out, pics
}

// lineBuf collects the lines of a bar block.
type lineBuf struct {
	out    []infoLine
	indent string
	width  int
}

func (lb *lineBuf) text(s string) { lb.out = append(lb.out, infoLine{text: s, consumer: -1}) }

// para wraps s under the bar, in the color of health.
func (lb *lineBuf) para(s string, health models.RowHealth) {
	for _, part := range wrapText(s, lb.width-len(lb.indent)) {
		lb.text(lb.indent + styled(part, health))
	}
}

// barHead adds the bar line and the lines under it, and returns the gauge
// picture that covers the text bar when gfx is set.
func barHead(lb *lineBuf, b models.InfoBar, width, cells int, gfx bool) []wanted {
	line, spill := barLine(b, width, cells)
	lb.text(line)
	first := len(lb.out) - 1
	var pics []wanted
	if key, ok := gaugeKey(b.Label); gfx && ok && b.Known {
		label, _, _ := barParts(b)
		if x := ansi.StringWidth(label); x+cells <= width {
			lb.out[first].pic = &picSlot{key: key, x: x, cols: cells, rows: 1}
			pics = append(pics, wanted{key: key, cols: cells, rows: 1, draw: gaugeOf(b)})
		}
	}
	if spill != "" {
		lb.text(lb.indent + spill)
	}
	if spill == "" && b.Detail != "" && width-ansi.StringWidth(line) >= 2+ansi.StringWidth(b.Detail) {
		lb.out[first].text = line + "  " + styled(b.Detail, b.DetailHealth)
	} else {
		lb.para(b.Detail, b.DetailHealth)
	}
	for i, line := range b.More {
		health := models.RowHealthUnknown
		if i < len(b.MoreHealth) {
			health = b.MoreHealth[i]
		}
		// A compact pane keeps the lines that need attention and those that
		// say why a value is n/a; the others wrap into a column of fragments
		// that pushes the next bars out of view.
		if width < compactWidth && health <= models.RowHealthOK && !strings.Contains(line, "n/a") {
			continue
		}
		lb.para(line, health)
	}
	return pics
}

// historyLines adds the sparkline of the usage samples of b in h, with
// the line that says what it covers, and returns its picture when gfx is
// set.
func historyLines(lb *lineBuf, b models.InfoBar, h *history, now time.Time, width int, gfx bool) (wanted, bool) {
	if h == nil {
		return wanted{}, false
	}
	var s series
	switch b.Label {
	case "CPU":
		s = h.cpu
	case "Memory":
		s = h.mem
	default:
		return wanted{}, false
	}
	key, _ := sparkKey(b.Label)
	// The frame marks both ends of the line and the mark after it says
	// how much of the window the line spans and what a full cell is. The
	// room for the longest mark is kept always, so the cell width does
	// not change as the line grows. A picture puts the scale and the span
	// on rows of their own, so only the longer of them needs room.
	longest := len(sparkMark(historyWindow-time.Minute, 10))
	if gfx {
		scale, span := splitSparkMark(historyWindow-time.Minute, 100)
		longest = max(len(scale), len(span))
	}
	view, ok := s.render(now, width-len(lb.indent)-1-2-longest)
	if !ok {
		return wanted{}, false
	}
	// "collecting, 1 sample" says only that a line is on its way; a
	// compact pane leaves it out until there is a line to label.
	if view.line == "" && width < compactWidth {
		lb.text("")
		return wanted{}, false
	}
	lb.para(view.label, models.RowHealthUnknown)
	frame := "▕" + view.line + "▏"
	var pic wanted
	switch {
	case view.line == "":
	case gfx:
		cols := ansi.StringWidth(frame)
		scale, span := splitSparkMark(view.span, view.top)
		slot := picSlot{key: key, x: len(lb.indent), cols: cols, rows: sparkRows}
		for row := range sparkRows {
			sl := slot
			sl.row = row
			l := infoLine{text: lb.indent + strings.Repeat(" ", cols), consumer: -1, pic: &sl}
			switch row {
			case 0:
				// While the picture is on its way, the text sparkline.
				l.text = lb.indent + frame + scale
			case sparkRows - 1:
				l.text += span
			}
			lb.out = append(lb.out, l)
		}
		pic = wanted{key: key, cols: cols, rows: sparkRows, draw: sparkOf(s, view, levelColor(b.Health))}
	default:
		lb.text(lb.indent + frame + sparkMark(view.span, view.top))
	}
	// A blank line ends the block, so the label does not read as the
	// heading of the next bar.
	lb.text("")
	return pic, pic.draw != nil
}

// sparkMark follows a sparkline: the time its frame spans, the window
// while it spans less than that, and the top of its scale when that is
// not 100%.
func sparkMark(span time.Duration, top float64) string {
	mark := " " + shortAge(historyWindow)
	if span < historyWindow {
		mark = " " + shortAge(span) + " of " + shortAge(historyWindow)
	}
	if top < 100 {
		mark += fmt.Sprintf(", top %g%%", top)
	}
	return mark
}

// styled renders s like a row of an object list in state h; ok and unknown
// lines stay plain.
func styled(s string, h models.RowHealth) string {
	if style := models.RowHealthStyle(h, nil); style != nil && s != "" {
		return style.Render(s)
	}
	return s
}

// barParts are the label, the percentage with its state word, and the
// attention mark of a bar, as barLine prints them.
func barParts(b models.InfoBar) (label, tail, attention string) {
	label = fmt.Sprintf(" %-*s", labelWidth, b.Label)
	// Truncated, as kubectl describe node prints a percentage.
	tail = fmt.Sprintf(" %3.0f%%", math.Floor(b.Percent))
	if b.Flag != "" && b.Flag != "ok" {
		tail += " " + b.Flag
	}
	if b.AttentionText != "" {
		attention = " " + b.AttentionText
	}
	return label, tail, attention
}

// barCells is the width of every bar at width: at most maxBarCells, and
// narrow enough that each bar's percentage and attention mark fit after
// it. The bars share it so their lengths compare. When the marks would
// leave less than readableBarCells, the marks move to the next line
// instead, and only the percentages must fit.
func barCells(bars []models.InfoBar, width int) int {
	withMarks, withoutMarks := maxBarCells, maxBarCells
	for _, b := range bars {
		if !b.Known {
			continue
		}
		label, tail, attention := barParts(b)
		rest := width - ansi.StringWidth(label) - ansi.StringWidth(tail)
		withoutMarks = min(withoutMarks, rest)
		withMarks = min(withMarks, rest-ansi.StringWidth(attention))
	}
	if withMarks >= readableBarCells {
		return withMarks
	}
	return max(withoutMarks, minBarCells)
}

// barLine renders "CPU     ████▌      55% under-req ! lim" with a bar of
// cells. The bar and its percentage are colored by the state of what the
// bar shows; the attention mark names another line that needs attention,
// in that line's color, so the warning stays readable without color. What
// does not fit after the bar moves to the next line, spill: the mark, or
// in a very narrow pane the percentage too. Nothing is cut.
func barLine(b models.InfoBar, width, cells int) (line, spill string) {
	label, tail, attention := barParts(b)
	if !b.Known {
		return label + "n/a", ""
	}
	lw, tw, aw := ansi.StringWidth(label), ansi.StringWidth(tail), ansi.StringWidth(attention)
	bar := label + styled(renderBar(b.Percent, cells), b.Health)
	switch {
	case lw+cells+tw+aw <= width:
		return bar + styled(tail, b.Health) + styled(attention, b.Attention), ""
	case lw+cells+tw <= width:
		return bar + styled(tail, b.Health), styled(strings.TrimSpace(attention), b.Attention)
	default:
		return bar, styled(strings.TrimSpace(tail), b.Health) + styled(attention, b.Attention)
	}
}

// eighths are the partial block characters, from one eighth to seven.
var eighths = []rune("▏▎▍▌▋▊▉")

// renderBar fills width cells to pct percent (capped at 100) in eighths of
// a cell, padding the rest with a light shade.
func renderBar(pct float64, width int) string {
	if width <= 0 {
		return ""
	}
	pct = math.Max(0, math.Min(pct, 100))
	units := int(math.Round(pct / 100 * float64(width*8)))
	full, part := units/8, units%8
	var b strings.Builder
	b.WriteString(strings.Repeat("█", full))
	cells := full
	if part > 0 {
		b.WriteRune(eighths[part-1])
		cells++
	}
	b.WriteString(strings.Repeat("░", width-cells))
	return b.String()
}

// usageAge says how old the usage is: when metrics-server measured it, over
// which window, and when kc read it. The measurement can be much older than
// the read, so the two are never merged into one age.
func usageAge(s models.InfoSummary, now time.Time) string {
	switch {
	case !s.UsageAt.IsZero():
		age := now.Sub(s.UsageAt)
		read := ""
		if !s.UsageReadAt.IsZero() {
			read = fmt.Sprintf(", read %s ago", shortAge(now.Sub(s.UsageReadAt)))
		}
		if age >= models.UsageStaleAfter {
			return styled(fmt.Sprintf("usage measured %s ago: stale, metrics-server returns old samples%s", shortAge(age), read), models.RowHealthNotReady)
		}
		over := ""
		if s.UsageWindow > 0 {
			over = " over " + shortAge(s.UsageWindow)
		}
		return fmt.Sprintf("usage measured %s ago%s%s", shortAge(age), over, read)
	case !s.UsageReadAt.IsZero():
		return fmt.Sprintf("usage read %s ago, measurement time not reported", shortAge(now.Sub(s.UsageReadAt)))
	}
	return "usage not measured"
}

func shortAge(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

// FrameInfo names the scope in the frame. When the content is taller than
// the pane, the frame marks the hidden lines above and below and shows
// which lines are visible; it says which key selects or opens a top pod.
func (w *Widget) FrameInfo(_ context.Context, req panelcontent.FrameInfoRequest) panelcontent.FrameInfo {
	info := panelcontent.FrameInfo{SuppressFooter: true, TopIndicator: "─", BottomIndicator: "─", Breadcrumb: "Info"}
	if w.target.Label != "" {
		info.Breadcrumb = "Info: " + w.target.Label
	}
	if w.src != nil && w.summary.Loading {
		info.HeaderStatus = panelcontent.LoadingStatus
	}
	var status []string
	switch {
	case w.focusIndex() >= 0:
		status = append(status, "Enter opens the pod")
	case len(w.summary.Top) > 0 && w.src != nil && w.target.Finding == nil:
		status = append(status, "Down selects a pod")
	}
	width := req.Width
	if width <= 0 {
		width = w.width
	}
	if total := len(w.content(width)); w.height > 0 && total > w.height {
		offset := clampOffset(w.offset, total, w.height)
		if offset > 0 {
			info.TopIndicator = "^"
		}
		if offset+w.height < total {
			info.BottomIndicator = "v"
		}
		status = append(status, fmt.Sprintf("%d-%d/%d", offset+1, min(offset+w.height, total), total))
	}
	info.FooterStatus = strings.Join(status, " • ")
	return info
}

// headLine is one line of the head as plain text with its state, so it
// wraps like the rest of Info and keeps its color on every wrapped line.
type headLine struct {
	text   string
	health models.RowHealth
}

// headLines name what the panel shows, when its usage was measured and
// how much of the investigation window the session history covers.
func (w *Widget) headLines(h *history) []headLine {
	usage, health := w.usageText()
	out := []headLine{{text: w.scopeText(), health: models.RowHealthUnknown}, {text: usage, health: health}}
	if line := w.windowCoverage(h); line != "" {
		out = append(out, headLine{text: line, health: models.RowHealthUnknown})
	}
	return out
}

// windowCoverage says how much of the investigation window the usage
// history covers. The sparklines always show the last historyWindow of
// this session; Info cannot show usage from before kc measured it.
func (w *Widget) windowCoverage(h *history) string {
	if w.opts.Window == nil {
		return ""
	}
	win, loc := w.opts.Window()
	now := w.opts.Now()
	start, end, ok := win.Bounds(now)
	if !ok {
		return ""
	}
	if loc == nil {
		loc = time.Local
	}
	to := end
	if to.IsZero() || to.After(now) {
		to = now
	}
	// CPU and memory are judged apart: one may have restarted after its
	// percentage base changed, or have no samples at all.
	var cpu, mem seriesCoverage
	if h != nil {
		cpu, mem = h.cpu.coverage(start, to, now), h.mem.coverage(start, to, now)
	}
	return "window " + win.Label(loc) + ": " + coverageText(cpu, mem, loc)
}

// consumerColumns is the width of the memory and the CPU column of the
// top pods: their widest value, so a narrow pane spends no cells on
// padding.
func consumerColumns(top []models.InfoConsumer) [2]int {
	var cols [2]int
	for _, c := range top {
		cols[0] = max(cols[0], ansi.StringWidth(c.Memory))
		cols[1] = max(cols[1], ansi.StringWidth(c.CPU))
	}
	return cols
}

// compactConsumerLines shows a top pod in a narrow pane: the numbers in
// columns of cols cells with the name after them when it fits, else the
// name on the lines under them. The namespace is left out when the title
// names it.
func compactConsumerLines(c models.InfoConsumer, namespace string, cols [2]int, width int) []string {
	name := c.Name
	if namespace == "" || c.Namespace != namespace {
		name = c.Namespace + "/" + c.Name
	}
	prefix := fmt.Sprintf(" %*s %*s ", cols[0], c.Memory, cols[1], c.CPU)
	if ansi.StringWidth(prefix)+ansi.StringWidth(name) <= width {
		return []string{prefix + name}
	}
	out := []string{strings.TrimRight(prefix, " ")}
	for _, part := range wrapText(name, width-3) {
		out = append(out, "   "+part)
	}
	return out
}
