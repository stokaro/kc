package panel

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	uistyles "github.com/stokaro/kc/tui/styles"
)

// View renders the panel without its frame: the header line, the widget
// and the footer.
func (p *Panel) View(ctx context.Context) tea.View {
	info := p.FrameInfo(ctx, p.width)
	header := p.renderHeader(info.Breadcrumb, info.HeaderStatus)
	content := p.Content(ctx, false).Content
	cursor := p.Cursor(ctx)
	footer := p.renderFooter(ctx, info.SuppressFooter)

	if footer == "" {
		view := tea.NewView(lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			content,
		))
		view.Cursor = cursor
		return view
	}

	view := tea.NewView(lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		content,
		footer,
	))
	view.Cursor = cursor
	return view
}

// Render draws the fully framed panel, including optional footer, using the provided dimensions.
func (p *Panel) Render(ctx context.Context, width, height int, focused bool) string {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	if p.renderCacheMatches(width, height, focused) {
		return p.cache.frame
	}
	p.frameWidth = width
	p.frameHeight = height

	size, _ := p.FrameContentSize(ctx, width, height)
	if size.Width <= 0 {
		size.Width = 1
	}
	if size.Height <= 0 {
		size.Height = 1
	}
	p.width = size.Width
	p.height = size.Height

	info := p.FrameInfo(ctx, size.Width)
	footerContent := p.renderFooterWithWidth(ctx, info.SuppressFooter, size.Width)
	footerFrame, footerHeight := p.renderFramedFooter(footerContent, width)
	if info.SuppressFooter {
		footerFrame = ""
		footerHeight = 0
	}
	if footerHeight >= height {
		footerFrame = ""
		footerHeight = 0
	}
	frameHeight := max(2, height-footerHeight)
	contentHeight := max(1, frameHeight-2)
	if contentHeight != p.height {
		p.height = contentHeight
		p.InvalidateRenderCache()
	}

	title := info.Breadcrumb
	if title == "" {
		title = p.path
	}
	contentView := p.Content(ctx, focused)
	frame := p.renderFrame(contentView.Content, info, title, width, frameHeight, focused, footerFrame != "")
	if footerFrame != "" {
		footerFrame = p.attachFooterStatus(footerFrame, info, width)
	}
	if footerFrame != "" {
		p.cache.frame = lipgloss.JoinVertical(lipgloss.Top, frame, footerFrame)
	} else {
		p.cache.frame = frame
	}
	p.cache.width = width
	p.cache.height = height
	p.cache.focused = focused
	p.cache.valid = true
	return p.cache.frame
}

// FrameInfo is the frame the panel draws at the content width: what the
// active widget asks for, changed by Hooks.Info.
func (p *Panel) FrameInfo(ctx context.Context, width int) FrameInfo {
	if p.hooks.Info != nil {
		return p.hooks.Info(ctx, func() FrameInfo { return p.WidgetFrameInfo(ctx, width) })
	}
	return p.WidgetFrameInfo(ctx, width)
}

// WidgetFrameInfo is the frame the active widget asks for, with the
// panel's path as the default title.
func (p *Panel) WidgetFrameInfo(ctx context.Context, width int) FrameInfo {
	info := FrameInfo{
		Breadcrumb: p.path,
	}
	if widget := p.ActiveWidget(ctx); widget != nil {
		if provider, ok := widget.(FrameInfoProvider); ok {
			wi := provider.FrameInfo(ctx, FrameInfoRequest{Width: width})
			if wi.Breadcrumb != "" {
				info.Breadcrumb = wi.Breadcrumb
			}
			info.HeaderStatus = wi.HeaderStatus
			info.FooterStatus = wi.FooterStatus
			info.Alert = wi.Alert
			info.TopIndicator = wi.TopIndicator
			info.BottomIndicator = wi.BottomIndicator
			if wi.SuppressFooter {
				info.SuppressFooter = true
			}
		}
	}
	return info
}

// Content renders what the panel shows inside its frame: the active
// widget's view, or what Hooks.View puts in its place.
func (p *Panel) Content(ctx context.Context, focused bool) tea.View {
	frame := Frame{
		Size:    Size{Width: p.width, Height: p.height},
		Focused: focused,
	}
	if p.hooks.View != nil {
		if view, ok := p.hooks.View(ctx, frame); ok {
			return view
		}
	}
	if widget := p.ActiveWidget(ctx); widget != nil {
		return widget.View(ctx, frame)
	}
	return tea.NewView("")
}

// FrameContentSize computes the content rectangle and footer height for the given frame.
func (p *Panel) FrameContentSize(ctx context.Context, frameWidth, frameHeight int) (Size, int) {
	if frameWidth <= 0 {
		frameWidth = 1
	}
	if frameHeight <= 0 {
		frameHeight = 1
	}
	contentWidth := max(1, frameWidth-2)
	info := p.FrameInfo(ctx, contentWidth)
	footerContent := p.renderFooterWithWidth(ctx, info.SuppressFooter, contentWidth)
	footerFrame, footerHeight := p.renderFramedFooter(footerContent, frameWidth)
	if info.SuppressFooter || footerFrame == "" {
		footerHeight = 0
	}
	contentHeight := max(1, frameHeight-footerHeight-2)
	return Size{Width: contentWidth, Height: contentHeight}, footerHeight
}

// renderHeader renders the panel header
func (p *Panel) renderHeader(breadcrumb, status string) string {
	if breadcrumb == "" {
		breadcrumb = "/"
	}
	headerStyle := uistyles.PanelHeaderStyle.
		Width(p.width).
		Height(1)

	left := ellipsizePath(breadcrumb, p.width)
	if status == "" {
		return headerStyle.Align(lipgloss.Left).Render(left)
	}

	statusWidth := lipgloss.Width(status)
	if statusWidth >= p.width {
		status = truncateToWidth(status, p.width-1)
		statusWidth = lipgloss.Width(status)
	}
	if statusWidth < 0 {
		statusWidth = 0
	}
	available := max(p.width-statusWidth-1, 0)
	left = ellipsizePath(breadcrumb, available)
	padding := max(p.width-lipgloss.Width(left)-statusWidth, 1)
	line := left + strings.Repeat(" ", padding) + status
	return headerStyle.Render(line)
}

// ellipsizePath shortens long breadcrumbs from the left by components, prefixing with "...".
func ellipsizePath(path string, width int) string {
	if len(path) <= width {
		return path
	}
	if width <= 3 {
		return "..."
	}
	parts := strings.Split(path, "/")
	// Ensure leading slash does not create empty segments
	filtered := make([]string, 0, len(parts))
	for i, seg := range parts {
		if i == 0 {
			continue
		} // skip leading empty from split
		if seg != "" {
			filtered = append(filtered, seg)
		}
	}
	// Rebuild from right until fits
	acc := ""
	for _, f := range slices.Backward(filtered) {
		candidate := "/" + f + acc
		if len(candidate)+3 > width {
			break
		}
		acc = candidate
	}
	if acc == "" {
		return "..."
	}
	return "..." + acc
}

func (p *Panel) renderFooter(ctx context.Context, suppress bool) string {
	return p.renderFooterWithWidth(ctx, suppress, p.width)
}

// renderFooterWithWidth renders the widget's footer. The footer status is
// rendered on the frame, so it is not repeated here.
func (p *Panel) renderFooterWithWidth(ctx context.Context, suppress bool, width int) string {
	if suppress {
		return ""
	}
	renderedFooter := ""
	if widget := p.ActiveWidget(ctx); widget != nil {
		if fp, ok := widget.(FooterProvider); ok {
			renderedFooter = fp.Footer(ctx, width)
		}
	}
	if p.search.active && p.search.note != nil && renderedFooter != "" {
		// The details line says what Enter opens: what quick search found
		// outside the rows, not the row under the cursor.
		renderedFooter = p.search.note.Footer
	}
	if strings.TrimSpace(renderedFooter) == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(renderedFooter, "\n"), "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}
	styled := make([]string, len(lines))
	for i, line := range lines {
		text := line
		if lipgloss.Width(text) > width {
			text = truncateToWidth(text, width)
		}
		style := uistyles.PanelFooterStyle.
			Width(width).
			Height(1)
		styled[i] = style.Align(lipgloss.Left).Render(text)
	}
	return strings.Join(styled, "\n")
}

func (p *Panel) renderFramedFooter(content string, width int) (string, int) {
	if strings.TrimSpace(content) == "" {
		return "", 0
	}
	frame := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderTop(false).
		BorderForeground(p.frameColor()).
		BorderBackground(uistyles.Current().Background).
		Background(uistyles.Current().Background).
		Foreground(uistyles.Current().Foreground).
		Width(width).
		Render(content)
	return frame, lipgloss.Height(frame)
}

// attachFooterStatus writes the status and view mode into the bottom border of
// the footer, where Midnight Commander shows its free-space summary.
func (p *Panel) attachFooterStatus(footer string, info FrameInfo, width int) string {
	lines := strings.Split(footer, "\n")
	borderStyle := lipgloss.NewStyle().
		BorderForeground(p.frameColor()).
		BorderBackground(uistyles.Current().Background)
	statusInfo := info
	statusInfo.BottomIndicator = ""
	lines[len(lines)-1] = p.composeBottomBorder(lipgloss.NormalBorder(), borderStyle, statusInfo, width, p.ModeLabel(p.mode))
	return strings.Join(lines, "\n")
}

func (p *Panel) renderFrame(content string, info FrameInfo, title string, width, height int, focused, hasFooter bool) string {
	if title == "" {
		title = "/"
	}

	pal := uistyles.Current()
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(p.frameColor()).
		BorderBackground(pal.Background).
		Background(pal.Background).
		Width(width).
		Height(height)
	if p.keysHeld {
		boxStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(uistyles.ColorDarkGrey)).
			BorderBackground(lipgloss.Color(uistyles.ColorModalBg)).
			Background(lipgloss.Color(uistyles.ColorModalBg)).
			Width(width).
			Height(height)
	}

	var labelStyle lipgloss.Style
	if focused {
		labelStyle = lipgloss.NewStyle().
			Foreground(pal.TitleForeground).
			Background(pal.TitleBackground).
			Padding(0, 1)
	} else {
		labelStyle = lipgloss.NewStyle().
			Foreground(pal.Foreground).
			Background(pal.Background).
			Padding(0, 1)
	}
	if p.keysHeld {
		labelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(uistyles.ColorBlack)).
			Background(lipgloss.Color(uistyles.ColorModalBg)).
			Padding(0, 1).
			Bold(true)
	}

	border := boxStyle.GetBorderStyle()
	topBorderStyler := lipgloss.NewStyle().
		Foreground(boxStyle.GetBorderTopForeground()).
		Background(boxStyle.GetBorderTopBackground()).
		Render

	topLeft := topBorderStyler(border.TopLeft)
	topRight := topBorderStyler(border.TopRight)

	topIndicatorGlyph := indicatorGlyph(info.TopIndicator, border.Top)
	topIndicator := topBorderStyler(topIndicatorGlyph)
	availableSpace := width - lipgloss.Width(topLeft+topRight)
	indicatorWidth := lipgloss.Width(topIndicator)
	availableForLabel := max(0, availableSpace-indicatorWidth)
	// The path keeps its width, up to a third of the border, beside an
	// alert.
	pathRoom := min(lipgloss.Width(labelStyle.Render(title))+1, availableForLabel/3)
	alert := renderFrameAlert(info.Alert, topBorderStyler(border.Top), availableForLabel-pathRoom)
	availableForLabel -= lipgloss.Width(alert)
	hint := renderHint(p.hint, topBorderStyler(border.Top), availableForLabel-pathRoom)
	availableForLabel -= lipgloss.Width(hint)
	// The mark belongs to the list the path names, so other modes leave it
	// out.
	mark := ""
	if p.mode == ModeList {
		mark = renderMark(p.mark, topBorderStyler(border.Top), availableForLabel)
		availableForLabel -= lipgloss.Width(mark)
	}
	title = ellipsizeBreadcrumbTitle(labelStyle, title, availableForLabel)
	renderedLabel := labelStyle.Render(title)
	labelWidth := lipgloss.Width(renderedLabel)
	// Like Midnight Commander, the path sits at the left edge of the top
	// border, one line glyph away from the corner.
	gapWidth := max(0, availableForLabel-labelWidth)
	leftGapWidth := min(1, gapWidth)
	rightGapWidth := gapWidth - leftGapWidth
	leftGap := topBorderStyler(strings.Repeat(border.Top, leftGapWidth))
	rightGap := topBorderStyler(strings.Repeat(border.Top, rightGapWidth))
	top := topLeft + leftGap + renderedLabel + rightGap + hint + alert + mark + topIndicator + topRight

	bottomView := boxStyle.
		BorderTop(false).
		Width(width).
		Height(height - 1).
		Render(content)

	lines := strings.Split(bottomView, "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}

	// Adjust bottom corners only when a footer is attached.
	if hasFooter {
		border.BottomLeft = "├"
		border.BottomRight = "┤"
	}

	// With a footer the status moves to the footer's bottom border (see
	// attachFooterStatus), so the separator above the footer stays a plain line.
	bottomInfo, mode := info, p.ModeLabel(p.mode)
	if hasFooter {
		bottomInfo.FooterStatus = ""
		mode = ""
	}
	lines[len(lines)-1] = p.composeBottomBorder(border, boxStyle, bottomInfo, width, mode)

	frame := top + "\n" + strings.Join(lines, "\n")

	return frame
}

func (p *Panel) composeBottomBorder(border lipgloss.Border, boxStyle lipgloss.Style, info FrameInfo, width int, mode string) string {
	borderStyle := lipgloss.NewStyle().
		Foreground(boxStyle.GetBorderBottomForeground()).
		Background(boxStyle.GetBorderBottomBackground())
	left := borderStyle.Render(border.BottomLeft)
	right := borderStyle.Render(border.BottomRight)
	connector := borderStyle.Render(border.Bottom)
	connectorWidth := lipgloss.Width(connector)
	indicator := borderStyle.Render(indicatorGlyph(info.BottomIndicator, border.Bottom))
	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	indicatorWidth := lipgloss.Width(indicator)
	contentWidth := max(width-leftWidth-rightWidth-indicatorWidth-connectorWidth, 0)
	statusText := bottomStatusText(info.FooterStatus, mode)
	// The labels go on the outermost bottom border only: the one that also
	// carries the mode label.
	if strings.TrimSpace(mode) != "" && p.search.active {
		room := contentWidth / 2
		if p.search.note != nil {
			// The reason matters more than the status while it shows.
			room = contentWidth
		}
		label := renderQuickSearch(p.search.text, p.search.note, borderStyle.Render(border.Bottom), room)
		left += label
		contentWidth -= lipgloss.Width(label)
	} else if strings.TrimSpace(mode) != "" && p.hooks.Labels != nil {
		labels := p.hooks.Labels(borderStyle.Render(border.Bottom), leftWidth, contentWidth, statusText)
		left += labels
		contentWidth -= lipgloss.Width(labels)
	}

	text := ""
	// A status cut below a few columns ("D…") says nothing; the line is
	// drawn instead.
	if statusText != "" && contentWidth >= 6 {
		text = " " + ansi.Truncate(statusText, contentWidth-2, "…") + " "
	}
	renderedText := ""
	textWidth := 0
	if text != "" {
		style := uistyles.PanelFooterStyle
		if p.keysHeld {
			style = style.
				Background(lipgloss.Color(uistyles.ColorModalBg)).
				Foreground(lipgloss.Color(uistyles.ColorBlack))
		}
		renderedText = style.Render(text)
		textWidth = lipgloss.Width(renderedText)
	}
	fillerWidth := max(contentWidth-textWidth, 0)
	filler := ""
	if fillerWidth > 0 {
		filler = borderStyle.Render(strings.Repeat(border.Bottom, fillerWidth))
	}

	return left + filler + renderedText + connector + indicator + right
}

// noteStyle draws the notes of the top border, the mark and the hint, as
// text in the namespace color: a solid block would merge with the menu
// bar right above the top border.
func noteStyle() lipgloss.Style {
	pal := uistyles.Current()
	return lipgloss.NewStyle().Background(pal.Background).Foreground(pal.Namespace).Bold(true)
}

// renderMark is the mark at the right end of the top border, followed by
// one border glyph, in room columns shared with the path. It takes at
// most half of them and is left out rather than cut: "outside W…" would
// read as something else.
func renderMark(mark, dash string, room int) string {
	if mark == "" {
		return ""
	}
	text := " " + mark + " "
	if lipgloss.Width(text)+lipgloss.Width(dash) > room/2 {
		return ""
	}
	return noteStyle().Render(text) + dash
}

// renderHint is the first form of the hint that fits in room columns of
// the top border, followed by one border glyph, in the style of the mark.
// A form is drawn whole or not at all.
func renderHint(forms []string, dash string, room int) string {
	for _, form := range forms {
		text := " " + form + " "
		if lipgloss.Width(text)+lipgloss.Width(dash) <= room {
			return noteStyle().Render(text) + dash
		}
	}
	return ""
}

// renderFrameAlert is the first of the forms of a frame's alert that fits
// in room columns at the right end of the top border, followed by one
// border glyph, in the red of the dialogs that change something. A form
// is drawn whole or not at all.
func renderFrameAlert(forms []string, dash string, room int) string {
	style := lipgloss.NewStyle().
		Background(lipgloss.Color(uistyles.ColorDangerBg)).
		Foreground(lipgloss.Color(uistyles.ColorDangerFg)).
		Bold(true)
	for _, form := range forms {
		text := " " + form + " "
		if form != "" && lipgloss.Width(text)+lipgloss.Width(dash) <= room {
			return style.Render(text) + dash
		}
	}
	return ""
}

// bottomStatusText joins the footer status and the mode label of a bottom
// border: "3/9 • 100% • List".
func bottomStatusText(status, mode string) string {
	var parts []string
	for _, s := range []string{status, mode} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " • ")
}

func indicatorGlyph(indicator, fallback string) string {
	switch strings.TrimSpace(indicator) {
	case "^":
		return "▲"
	case "v":
		return "▼"
	case "":
		return fallback
	default:
		return indicator
	}
}

func ellipsizeBreadcrumbTitle(labelStyle lipgloss.Style, title string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(labelStyle.Render(title)) <= maxWidth {
		return title
	}
	if lipgloss.Width(labelStyle.Render("...")) > maxWidth {
		return "..."
	}
	parts := strings.Split(title, "/")
	segs := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg != "" {
			segs = append(segs, seg)
		}
	}
	acc := ""
	for _, seg := range slices.Backward(segs) {
		candidate := "/" + seg + acc
		test := "..." + candidate
		if lipgloss.Width(labelStyle.Render(test)) > maxWidth {
			break
		}
		acc = candidate
	}
	if acc == "" {
		// Not even the last segment fits: cut it, or a title that is no
		// path ("Info: kind-kc-demo: shop"), at the end, so it still says
		// what the panel shows.
		room := maxWidth - lipgloss.Width(labelStyle.Render(""))
		if len(segs) > 1 || strings.HasPrefix(title, "/") {
			return "..." + ansi.Truncate("/"+segs[len(segs)-1], room-3, "…")
		}
		return ansi.Truncate(title, room, "…")
	}
	return "..." + acc
}

// truncateToWidth cuts s to maxWidth cells, rune by rune.
func truncateToWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	width := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if width+w > maxWidth {
			break
		}
		width += w
		b.WriteRune(r)
	}
	return b.String()
}
