package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/tuklu/nZlauncher/internal/action"
)

// The screen is made of lines: the header, the search box, the results with
// the preview beside or below them, and the footer, in a frame if there is
// one. Everything but the results has a fixed height, the results get the rest.

// inner is the width inside the frame and margins.
func (m *tuiModel) inner() int {
	w := m.width - 2*m.theme.Margin
	if m.framed() {
		w -= 2
	}
	return max(w, 12)
}

func (m *tuiModel) framed() bool {
	_, ok := borders[m.theme.Frame]
	return ok
}

func (m *tuiModel) boxHeight() int {
	switch m.theme.Box {
	case "none":
		return 1
	case "line":
		return 2
	}
	return 3
}

func (m *tuiModel) headerLines() []string {
	lines := strings.Split(strings.Trim(m.theme.Header, "\n"), "\n")
	if m.theme.Header == "" || m.height-len(lines) < 14 {
		return nil // or it leaves no room for results
	}
	return lines
}

// bodyHeight is how many lines the results and the preview share.
func (m *tuiModel) bodyHeight() int {
	h := m.height - m.boxHeight() - len(m.headerLines())
	if m.framed() {
		h -= 2
	}
	if m.footer() != "" {
		h -= 2 // with an empty line before it
	}
	return max(h, 1)
}

// paneAt is where the preview goes now, "" for nowhere.
func (m *tuiModel) paneAt() string {
	if m.cursor >= len(m.actions) || m.actions[m.cursor].Preview == "" {
		return ""
	}
	switch at := m.theme.Preview; at {
	case "right", "left":
		if w := m.inner(); m.width >= m.theme.PreviewFrom && w-w*m.theme.PreviewSize/100 > 20 {
			return at
		}
	case "bottom":
		if m.bodyHeight() >= 8 {
			return at
		}
	}
	return ""
}

// listHeight is how many lines the results have.
func (m *tuiModel) listHeight() int {
	h := m.bodyHeight()
	if m.paneAt() == "bottom" {
		h -= max(h*m.theme.PreviewSize/100, 3)
	}
	return max(h, 1)
}

func (m *tuiModel) halves(a action.Action) bool {
	return m.theme.Convert && a.From != "" && m.listHeight() >= 5
}

// rowHeight is the lines a result takes, with the space after it.
func (m *tuiModel) rowHeight(i int) int {
	if m.halves(m.actions[i]) {
		return 4 + m.theme.Spacing
	}
	return 1 + m.theme.Spacing
}

// end is the result after the last one that fits, starting from offset.
func (m *tuiModel) end() int {
	room, i := m.listHeight()+m.theme.Spacing, m.offset
	for i < len(m.actions) && m.rowHeight(i) <= room {
		room -= m.rowHeight(i)
		i++
	}
	return max(i, min(m.offset+1, len(m.actions)))
}

func (m *tuiModel) clamp() {
	m.offset = min(m.offset, m.cursor)
	for m.cursor >= m.end() && m.offset < m.cursor {
		m.offset++
	}
}

func (m *tuiModel) View() string {
	t, w := m.theme, m.inner()
	var lines []string
	for _, l := range m.headerLines() {
		lines = append(lines, color(t.Accent).Render(cut(l, w)))
	}
	box, body := m.searchBox(w), m.body(w)
	if t.bottom() {
		lines = append(append(lines, body...), box...)
	} else {
		lines = append(append(lines, box...), body...)
	}
	if foot := m.footer(); foot != "" {
		lines = append(lines, "", m.fill(foot, w, map[string]string{"count": m.count(), "more": m.moreHint()}, color(t.Muted).Render))
	}
	return m.frame(lines, w)
}

func (m *tuiModel) footer() string {
	if m.problem != "" {
		return m.problem
	}
	if m.height < 10 {
		return ""
	}
	return m.theme.Footer
}

// moreHint says how to see what else the result can do, when there is more.
func (m *tuiModel) moreHint() string {
	keys := m.theme.Keys["more"]
	switch {
	case len(keys) == 0:
		return ""
	case m.results != nil:
		return keys[0] + " back   "
	case m.cursor < len(m.actions) && len(m.actions[m.cursor].Actions) > 0:
		return keys[0] + " more   "
	}
	return ""
}

func (m *tuiModel) count() string {
	if len(m.actions) == 1 {
		return "1 result"
	}
	return fmt.Sprintf("%d results", len(m.actions))
}

func (m *tuiModel) searchBox(w int) []string {
	t := m.theme
	accent := color(t.Accent)
	icon := ""
	if t.PromptIcon != "" {
		icon = accent.Render(t.PromptIcon) + "  "
	}
	room := max(w-4-lipgloss.Width(icon)-lipgloss.Width(t.Cursor), 1)
	query := color(t.Text).Render(shortenLeft(m.query, room)) + accent.Render(t.Cursor)
	if m.query == "" {
		query = accent.Render(t.Cursor) + " " + color(t.Muted).Render(cut(t.PlaceholderText, room-1))
	}
	switch border, ok := borders[t.Box]; {
	case ok:
		return strings.Split(boxed(border, t.Border).Padding(0, 1).Width(w-2).Render(icon+query), "\n")
	case t.Box == "line":
		return []string{" " + icon + query, color(t.Border).Render(strings.Repeat("─", w))}
	}
	return []string{" " + icon + query}
}

func boxed(b lipgloss.Border, c string) lipgloss.Style {
	s := lipgloss.NewStyle().Border(b)
	if c != "" {
		s = s.BorderForeground(lipgloss.Color(c))
	}
	return s
}

// border is the kind the panes have: the search box's, or square when that
// is not one that goes round.
func (t tuiTheme) border() lipgloss.Border {
	if b, ok := borders[t.Box]; ok {
		return b
	}
	return borders["square"]
}

// body is the results and the preview, exactly bodyHeight lines.
func (m *tuiModel) body(w int) []string {
	at, height := m.paneAt(), m.bodyHeight()
	if at == "" {
		return m.list(w, height)
	}
	if path := m.actions[m.cursor].Preview; m.preview.path != path {
		m.preview = loadPreview(path)
	}
	if at == "bottom" {
		rows := m.listHeight()
		pane := strings.Split(m.preview.render(m.theme, w, height-rows), "\n")
		return append(m.list(w, rows), pane...)
	}
	side := w * m.theme.PreviewSize / 100
	list := strings.Join(m.list(w-side-1, height), "\n")
	pane := m.preview.render(m.theme, side, height)
	if at == "left" {
		list, pane = pane, list
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, list, " ", pane), "\n")
}

// list is the results in w by height. With the box at the bottom the first
// is the last line, next to it.
func (m *tuiModel) list(w, height int) []string {
	var lines []string
	add := func(block ...string) {
		if m.theme.bottom() {
			lines = append(block, lines...)
			return
		}
		lines = append(lines, block...)
	}
	for i := m.offset; i < m.end(); i++ {
		if i > m.offset {
			for range m.theme.Spacing {
				add("")
			}
		}
		if m.halves(m.actions[i]) {
			add(m.conversion(i, w)...)
		} else {
			add(lipgloss.NewStyle().MaxWidth(w).Render(m.row(i, w)))
		}
	}
	if len(m.actions) == 0 {
		add("", "  "+color(m.theme.Muted).Render(cut(m.theme.Empty, w-2)))
	}
	blank := strings.Repeat(" ", w)
	for len(lines) < height {
		if m.theme.bottom() {
			lines = append([]string{blank}, lines...)
		} else {
			lines = append(lines, blank)
		}
	}
	return lines[:height]
}

func (m *tuiModel) row(i, w int) string {
	t, a := m.theme, m.actions[i]
	marker := strings.Repeat(" ", lipgloss.Width(t.Marker))
	kind := t.Group[a.Group].Color
	iconColor, badgeColor := t.Icon, t.Muted
	if kind != "" {
		iconColor, badgeColor = kind, kind
	}
	icon := a.Icon
	if icon == "" {
		icon = " "
	}
	values := map[string]string{"n": strconv.Itoa(i + 1), "icon": icon, "name": a.Name, "badge": a.Badge()}
	if i == m.cursor {
		values["marker"] = t.Marker
		sel := t.selected()
		styled := map[string]lipgloss.Style{"marker": color(t.Accent).Bold(true)}
		return m.fillStyled(t.Row, w, values, sel, styled)
	}
	values["marker"] = marker
	return m.fillStyled(t.Row, w, values, color(t.Text), map[string]lipgloss.Style{
		"icon": color(iconColor), "badge": color(badgeColor), "n": color(t.Muted),
	})
}

// conversion is a result with two sides, each in a box, and where the
// numbers are from below.
func (m *tuiModel) conversion(i, w int) []string {
	t, a := m.theme, m.actions[i]
	line := t.Border
	if i == m.cursor {
		line = t.Accent
	}
	half := (w - 5) / 2
	side := func(text string, s lipgloss.Style) string {
		return boxed(t.border(), line).Width(half - 2).Align(lipgloss.Center).Render(s.Render(cut(text, half-4)))
	}
	arrow := "\n" + color(t.Accent).Render("  →  ")
	sides := lipgloss.JoinHorizontal(lipgloss.Top,
		side(a.From, color(t.Text)), arrow, side(a.To, color(t.Accent).Bold(true)))
	return append(strings.Split(sides, "\n"),
		lipgloss.PlaceHorizontal(w, lipgloss.Center, color(t.Muted).Render(cut(a.Source(), w))))
}

// fill puts values into a template. The {gap}s share the room left in w.
func (m *tuiModel) fill(template string, w int, values map[string]string, render func(...string) string) string {
	all := parts(template)
	left, gaps := w, 0
	for _, p := range all {
		if p.name == "gap" {
			gaps++
		} else {
			left -= lipgloss.Width(p.value(values))
		}
	}
	var b strings.Builder
	for _, p := range all {
		if p.name != "gap" {
			b.WriteString(p.value(values))
			continue
		}
		share := max(left, 0) / gaps
		b.WriteString(strings.Repeat(" ", share))
		left, gaps = left-share, gaps-1
	}
	return render(cut(b.String(), w))
}

// fillStyled is fill with a style for each value and base for the rest. The
// name wins the room: a long badge (a deep folder) gives way from its left.
func (m *tuiModel) fillStyled(template string, w int, values map[string]string, base lipgloss.Style, styles map[string]lipgloss.Style) string {
	if badge := values["badge"]; badge != "" {
		values["badge"] = shortenLeft(badge, max(w*2/5, 12))
	}
	all := parts(template)
	used := 0
	for _, p := range all {
		if p.name != "gap" && p.name != "name" {
			used += lipgloss.Width(p.value(values))
		}
	}
	values["name"] = cut(values["name"], w-used-1)
	left := w - used - lipgloss.Width(values["name"])
	var b strings.Builder
	for _, p := range all {
		if p.name == "gap" {
			b.WriteString(base.Render(strings.Repeat(" ", max(left, 1))))
			left = 0
			continue
		}
		style, ok := styles[p.name]
		if !ok {
			style = base
		}
		if text := p.value(values); text != "" {
			b.WriteString(style.Render(text))
		}
	}
	if left > 0 { // no {gap}
		b.WriteString(base.Render(strings.Repeat(" ", left)))
	}
	return b.String()
}

// part is a {name} of a template, or the text between two.
type part struct{ name, text string }

func (p part) value(values map[string]string) string {
	if v, ok := values[p.name]; ok {
		return v
	}
	return p.text
}

func parts(template string) []part {
	var out []part
	for template != "" {
		open := strings.IndexByte(template, '{')
		end := strings.IndexByte(template, '}')
		if open < 0 || end < open {
			return append(out, part{text: template})
		}
		if open > 0 {
			out = append(out, part{text: template[:open]})
		}
		out = append(out, part{name: template[open+1 : end], text: template[open : end+1]})
		template = template[end+1:]
	}
	return out
}

// frame puts the margins, the border and the background round the lines.
func (m *tuiModel) frame(lines []string, w int) string {
	t := m.theme
	margin := strings.Repeat(" ", t.Margin)
	line := color(t.Border)
	border, framed := borders[t.Frame]
	for i, l := range lines {
		l = margin + l + strings.Repeat(" ", max(w-lipgloss.Width(l), 0)) + margin
		if framed {
			l = line.Render(border.Left) + l + line.Render(border.Right)
		}
		lines[i] = l
	}
	if framed {
		across := w + 2*t.Margin
		title := cut(t.Title, across-2)
		top := line.Render(border.TopLeft+border.Top) + color(t.Accent).Render(title) +
			line.Render(strings.Repeat(border.Top, max(across-1-lipgloss.Width(title), 0))+border.TopRight)
		bottom := line.Render(border.BottomLeft + strings.Repeat(border.Bottom, across) + border.BottomRight)
		lines = append(append([]string{top}, lines...), bottom)
	}
	if t.Background != "" {
		// every reset inside a line would end the background, so it starts again
		start, _, _ := strings.Cut(lipgloss.NewStyle().Background(lipgloss.Color(t.Background)).Render(" "), " ")
		for i, l := range lines {
			lines[i] = start + strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+start) + "\x1b[0m"
		}
	}
	return strings.Join(lines, "\n")
}

// cut keeps the start of s within width.
func cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[:len(r)-1]
	}
	if width < 1 {
		return ""
	}
	return string(r) + "…"
}

// shortenLeft keeps the end of s within width: "…/Screenshots · 4d · 545 KiB".
func shortenLeft(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[1:]
	}
	return "…" + string(r)
}
