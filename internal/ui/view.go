package ui

import (
	"fmt"
	"strings"

	"github.com/allenhsu/gclogs/internal/gcp"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wordwrap"
)

func textinputBlink() tea.Cmd { return textinput.Blink }

// View renders the whole screen.
func (m Model) View() string {
	if m.quitting {
		return ""
	}
	if !m.ready || m.width == 0 {
		return "  starting gclogs…"
	}
	if m.pickingProject {
		return m.viewProjectPicker()
	}

	top := m.viewTitle()
	left := m.viewSidebar()
	if m.pickingTime {
		left = m.viewTimePicker() // replaces the sidebar; log pane stays visible
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, m.viewLogPane())
	status := m.viewStatus()
	return lipgloss.JoinVertical(lipgloss.Left, top, body, status)
}

// viewTimePicker renders the time-range menu in the left column, the same size
// as the sidebar, so the log pane on the right is never covered.
func (m Model) viewTimePicker() string {
	innerH := m.paneHeight() - 2
	lines := []string{titleStyle.Render("Time range"), detailStyle.Render("How far back to load"), ""}
	for i, opt := range sinceCycle {
		num := fmt.Sprintf("%2d ", i+1)
		label := opt.long
		switch {
		case i == m.timeCursor:
			lines = append(lines, lipgloss.NewStyle().Foreground(colorAccent).Render("▸"+num)+selectedItemStyle.Render(label))
		case i == m.sinceIdx:
			lines = append(lines, lipgloss.NewStyle().Foreground(colorOK).Render("✓"+num)+itemStyle.Render(label))
		default:
			lines = append(lines, detailStyle.Render(" "+num)+itemStyle.Render(label))
		}
	}
	lines = append(lines, "", helpStyle.Render("↑↓ move"), helpStyle.Render("number = pick"), helpStyle.Render("Enter apply · Esc cancel"))
	content := strings.Join(lines, "\n")
	return sidebarFocusedStyle.Width(sidebarWidth - 2).Height(innerH).MaxHeight(m.paneHeight()).Render(content)
}

func (m Model) viewTitle() string {
	left := logo() + detailStyle.Render("  ·  GCP log viewer")
	proj := lipgloss.NewStyle().Foreground(colorAccent2).Bold(true).Render(m.projectID)
	right := detailStyle.Render("☁ ") + proj + detailStyle.Render("  ·  p change · ? help ")
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return " " + left + strings.Repeat(" ", gap) + right
}

func (m Model) viewSidebar() string {
	style := sidebarStyle
	if m.focus == focusSidebar {
		style = sidebarFocusedStyle
	}
	innerH := m.paneHeight() - 2

	// Tabs
	runTab, gceTab := tabInactiveStyle, tabInactiveStyle
	if m.tab == gcp.KindCloudRun {
		runTab = tabActiveStyle
	} else {
		gceTab = tabActiveStyle
	}
	tabs := lipgloss.JoinHorizontal(lipgloss.Top,
		runTab.Render("1 Cloud Run"), " ", gceTab.Render("2 GCE"))

	lines := []string{tabs, ""}

	list := m.currentList()
	loading := m.loadingRun
	var listErr error = m.runErr
	if m.tab == gcp.KindGCE {
		loading = m.loadingGCE
		listErr = m.gceErr
	}

	contentW := sidebarWidth - 4
	switch {
	case loading:
		lines = append(lines, detailStyle.Render("loading…"))
	case listErr != nil:
		lines = append(lines, lipgloss.NewStyle().Foreground(sevError).Render("⚠ cannot load"))
		for _, l := range strings.Split(gcp.FriendlyError(listErr), "\n") {
			lines = append(lines, detailStyle.Render(truncate(l, contentW)))
		}
	case len(list) == 0:
		lines = append(lines, detailStyle.Render("(none found)"))
	default:
		// scroll window around cursor
		visible := innerH - len(lines)
		if visible < 1 {
			visible = 1
		}
		start := 0
		if m.cursor >= visible {
			start = m.cursor - visible + 1
		}
		end := min(start+visible, len(list))
		for i := start; i < end; i++ {
			lines = append(lines, m.renderSidebarItem(list[i], i == m.cursor, contentW))
		}
	}

	content := strings.Join(lines, "\n")
	return style.Width(sidebarWidth - 2).Height(innerH).MaxHeight(m.paneHeight()).Render(content)
}

func (m Model) renderSidebarItem(r gcp.Resource, selected bool, w int) string {
	// Status dot for GCE instances (green running / red stopped).
	dot := ""
	if r.Kind == gcp.KindGCE {
		c := colorFaint
		switch {
		case strings.Contains(r.Detail, "running"):
			c = colorOK
		case strings.Contains(r.Detail, "terminated"), strings.Contains(r.Detail, "stopp"), strings.Contains(r.Detail, "suspend"):
			c = sevError
		}
		dot = lipgloss.NewStyle().Foreground(c).Render("● ")
	}

	prefix := "  "
	nameStyle := itemStyle
	if selected {
		prefix = lipgloss.NewStyle().Foreground(colorAccent).Render("▎ ")
		nameStyle = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	}
	name := truncate(r.Name, w-4)
	detail := truncate(r.Detail, w-4)
	return prefix + dot + nameStyle.Render(name) + "\n    " + detailStyle.Render(detail)
}

func (m Model) viewLogPane() string {
	style := logPaneStyle
	if m.focus == focusLogs {
		style = logPaneFocusedStyle
	}
	w := m.logInnerWidth()
	parts := []string{m.buildLogHeader(w)}
	if m.focus == focusSearch || m.search.Value() != "" {
		parts = append(parts, m.search.View())
	}
	parts = append(parts, m.vp.View())
	inner := strings.Join(parts, "\n")
	return style.Width(m.logPaneWidth() - 2).Height(m.paneHeight() - 2).Render(inner)
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m Model) spinner() string {
	return spinnerFrames[m.frame%len(spinnerFrames)]
}

// buildLogHeader renders the always-visible context bar above the logs:
// resource · filters · count   ·····   live/static state · scroll position.
func (m Model) buildLogHeader(width int) string {
	name := "—"
	if m.selected != nil {
		name = m.selected.Name
	}
	left := titleStyle.Render(name)

	var chips []string
	if m.sevIdx > 0 {
		chips = append(chips, filterChipStyle.Render("≥"+severityCycle[m.sevIdx].label))
	}
	chips = append(chips, filterChipStyle.Render(sinceCycle[m.sinceIdx].label))
	if m.rawColors {
		chips = append(chips, detailStyle.Render("raw"))
	}
	if len(chips) > 0 {
		left += "  " + strings.Join(chips, " ")
	}
	total := len(m.entries)
	shown := len(m.visibleEntries())
	countStr := fmt.Sprintf("%d lines", total)
	if shown != total {
		countStr = fmt.Sprintf("%d/%d lines", shown, total)
	}
	left += "  " + detailStyle.Render(countStr)

	// Right side: live/static state + scroll position.
	var state string
	switch {
	case m.loadingLogs:
		state = lipgloss.NewStyle().Foreground(colorAccent).Render(m.spinner() + " loading")
	case m.following:
		dot := "●"
		if m.frame%2 == 0 {
			dot = "○" // pulse so it's visibly alive even with no new logs
		}
		state = followOnStyle.Render(dot + " LIVE")
		if !m.vp.AtBottom() {
			state += " " + lipgloss.NewStyle().Foreground(sevWarning).Render("⏸ scroll paused")
		}
	default:
		state = helpStyle.Render("⏸ static · f = live")
	}
	right := state + "  " + detailStyle.Render(m.scrollIndicator())

	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		// Too narrow: the state matters most; clip the left part (ANSI-aware).
		clipped := lipgloss.NewStyle().MaxWidth(max(0, width-lipgloss.Width(right)-1)).Render(left)
		return clipped + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) scrollIndicator() string {
	if m.loadingOlder {
		return m.spinner() + " loading older"
	}
	if len(m.entries) == 0 {
		return ""
	}
	switch {
	case m.vp.AtBottom() && m.vp.AtTop():
		return "all"
	case m.vp.AtBottom():
		return "↓ bottom"
	case m.vp.AtTop():
		if m.noMoreOlder {
			return "↑ earliest"
		}
		return "↑ top"
	default:
		return fmt.Sprintf("%d%%", int(m.vp.ScrollPercent()*100))
	}
}

func (m Model) viewStatus() string {
	bar := lipgloss.NewStyle().Background(barBg).Width(m.width)

	if m.notice != "" {
		return bar.Foreground(colorOK).Bold(true).Render(" " + truncate(m.notice, m.width-1))
	}
	if m.help {
		return bar.Foreground(barFg).Render(
			" Tab focus · 1/2 type · ↑↓ resource · →/Enter open · ←/Esc back · g/G top/bottom · / search · s severity · e errors · t time · f live · v detail · c colors · w export · r refresh · p project · q quit")
	}
	if m.logErr != nil {
		first := strings.SplitN(gcp.FriendlyError(m.logErr), "\n", 2)[0]
		return bar.Foreground(sevError).Render(" ⚠ " + truncate(first+"   ·   r retry · ? help", m.width-2))
	}

	left := " ↑↓ resource · / search · s severity · e errors · t time · f live · w export"
	right := "? help · q quit "
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return bar.Foreground(barFg).Render(
			truncate(" ↑↓ resource · / search · s sev · t time · f live · ? help · q quit", m.width))
	}
	return bar.Foreground(barFg).Render(left + strings.Repeat(" ", gap) + right)
}

func (m Model) viewProjectPicker() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Select a project") + "\n\n")
	switch {
	case m.loadingProjects:
		b.WriteString(detailStyle.Render("loading projects…"))
	case m.projErr != nil:
		b.WriteString(lipgloss.NewStyle().Foreground(sevError).Render("error: " + m.projErr.Error()))
	case len(m.projects) == 0:
		b.WriteString(detailStyle.Render("no projects found"))
	default:
		maxShow := m.height - 6
		if maxShow < 1 {
			maxShow = 1
		}
		start := 0
		if m.projCursor >= maxShow {
			start = m.projCursor - maxShow + 1
		}
		end := min(start+maxShow, len(m.projects))
		for i := start; i < end; i++ {
			p := m.projects[i]
			label := p.ID
			if p.DisplayName != "" && p.DisplayName != p.ID {
				label = fmt.Sprintf("%s  (%s)", p.ID, p.DisplayName)
			}
			if i == m.projCursor {
				b.WriteString(lipgloss.NewStyle().Foreground(colorAccent).Render("▸ ") + selectedItemStyle.Render(label))
			} else {
				b.WriteString("  " + itemStyle.Render(label))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n\n" + helpStyle.Render("↑↓ move · enter select · esc cancel"))
	return b.String()
}

// renderLogs rebuilds the viewport content from the current entries.
func (m *Model) renderLogs() {
	if !m.ready {
		return
	}
	if m.logErr != nil && len(m.entries) == 0 {
		box := errorBoxStyle.Render(gcp.FriendlyError(m.logErr))
		m.vp.SetContent("\n" + box)
		return
	}
	entries := m.visibleEntries()
	if len(entries) == 0 && len(m.entries) > 0 {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("Loaded %d lines, but none match the current filters:\n\n", len(m.entries)))
		if m.sevIdx > 0 {
			b.WriteString(fmt.Sprintf("  · severity ≥ %s  (press [s] to relax)\n", severityCycle[m.sevIdx].label))
		}
		if m.searchTerm != "" {
			b.WriteString(fmt.Sprintf("  · search \"%s\"  (press / to edit, Esc to clear)\n", m.searchTerm))
		}
		b.WriteString("\n  Or press [t] to load a longer time range.")
		m.vp.SetContent(helpStyle.Render("\n  " + strings.ReplaceAll(b.String(), "\n", "\n  ")))
		return
	}
	if len(m.entries) == 0 {
		var msg string
		switch {
		case m.selected == nil:
			banner := "\n  " + logo() + "  " + detailStyle.Render("— a friendly GCP log viewer") + "\n\n"
			msg = "Use  ↑ ↓  to pick a service / instance on the left — its logs load automatically.\n\n" +
				"While viewing logs:\n" +
				"  /  search text       s  cycle severity     e  errors only\n" +
				"  t  time range        f  follow live (LIVE)  w  export to file\n" +
				"  v  detail (full date / JSON)   g/G  top / bottom   Tab  switch focus\n\n" +
				"  1 / 2  Cloud Run / GCE      ?  help      q  quit\n\n" +
				"Tip: scroll to the top to auto-load older logs."
			m.vp.SetContent(banner + helpStyle.Render("  "+strings.ReplaceAll(msg, "\n", "\n  ")))
			return
		case m.loadingLogs:
			msg = "Loading logs…"
		case m.selected.Kind == gcp.KindGCE:
			msg = "No logs found for this instance.\n\n" +
				"Try a longer time range with [t] first.\n\n" +
				"If it's still empty, this VM is probably not shipping logs to\n" +
				"Cloud Logging — GCE instances don't by default. Ask an admin to\n" +
				"install the Ops Agent on it. (Cloud Run logs always work.)"
		default:
			msg = "No logs for this filter.\nTry a longer time range with [t], or relax severity with [s]."
		}
		m.vp.SetContent(helpStyle.Render("\n  " + strings.ReplaceAll(msg, "\n", "\n  ")))
		return
	}
	w := m.logInnerWidth()
	var b strings.Builder
	// Group consecutive entries that share the same second. Apps often emit one
	// logical event (e.g. a multi-line JSON error) as several entries; we show a
	// single timestamp prefix per second-group and color the whole block by its
	// worst severity, so it reads as one coherent block.
	i := 0
	first := true
	for i < len(entries) {
		sec := entries[i].Timestamp.Format("15:04:05")
		j := i
		groupSev := entries[i].Severity
		for j < len(entries) && entries[j].Timestamp.Format("15:04:05") == sec {
			if gcp.SeverityRank(entries[j].Severity) > gcp.SeverityRank(groupSev) {
				groupSev = entries[j].Severity
			}
			j++
		}
		for k := i; k < j; k++ {
			if !first {
				b.WriteString("\n")
			}
			first = false
			b.WriteString(m.renderEntry(entries[k], w, k != i, groupSev))
		}
		i = j
	}
	m.vp.SetContent(b.String())
}

// renderEntry renders one entry, Android-Studio-Logcat style: a colored severity
// gutter stripe on the far left, an aligned timestamp + level column, then the
// message. grouped=true blanks the timestamp/level (continuation of the same
// second-block) but keeps the gutter, so multi-line events read as one block with
// a continuous colored edge. badgeSev is the block's worst severity.
func (m Model) renderEntry(e gcp.Entry, w int, grouped bool, badgeSev string) string {
	// Calm baseline, loud problems: INFO/DEBUG recede (faint gutter, dim level),
	// WARNING and above get the severity color on both gutter and level.
	rank := gcp.SeverityRank(badgeSev)
	loud := rank >= gcp.SeverityRank("WARNING")
	gutterColor := colorFaint
	if loud {
		gutterColor = severityColor(badgeSev)
	}
	gutter := lipgloss.NewStyle().Foreground(gutterColor).Render("▏")

	tsFmt := "15:04:05"
	if m.verbose {
		tsFmt = "2006-01-02 15:04:05.000"
	}
	ts := e.Timestamp.Local().Format(tsFmt)
	level := levelLabel(badgeSev)
	headW := lipgloss.Width(ts + " " + level) // for alignment math

	styledLevel := level
	switch {
	case strings.TrimSpace(level) == "":
		// DEFAULT: leave blank.
	case loud:
		styledLevel = lipgloss.NewStyle().Bold(true).Foreground(severityColor(badgeSev)).Render(level)
	default:
		styledLevel = detailStyle.Render(level) // INFO/DEBUG: quiet
	}
	head := timestampStyle.Render(ts) + " " + styledLevel

	indent := 2 + headW + 1 // "▌ " + head + " "
	contPrefix := gutter + " " + strings.Repeat(" ", headW) + " "
	firstPrefix := contPrefix
	if !grouped {
		firstPrefix = gutter + " " + head + " "
	}

	msgW := max(10, w-indent)
	body := e.Message
	if m.rawColors {
		body = e.Raw // the app's own ANSI colors
	}
	if body == "" {
		body = "(no message)"
	}
	msg := highlight(body, m.searchTerm) // subtle; applied in both modes
	lines := strings.Split(wordwrap.String(msg, msgW), "\n")

	var b strings.Builder
	for i, ln := range lines {
		if i == 0 {
			b.WriteString(firstPrefix + ln)
		} else {
			b.WriteString(contPrefix + ln)
		}
		b.WriteString("\n")
	}

	if m.verbose && len(e.Fields) > 0 {
		js := wordwrap.String(e.PrettyJSON(), msgW)
		for _, ln := range strings.Split(js, "\n") {
			b.WriteString(contPrefix + detailStyle.Render(ln) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// highlight wraps case-insensitive matches of term in the highlight style.
func highlight(text, term string) string {
	term = strings.TrimSpace(term)
	if term == "" {
		return text
	}
	lowerText := strings.ToLower(text)
	lowerTerm := strings.ToLower(term)
	var b strings.Builder
	i := 0
	for {
		idx := strings.Index(lowerText[i:], lowerTerm)
		if idx < 0 {
			b.WriteString(text[i:])
			break
		}
		start := i + idx
		b.WriteString(text[i:start])
		b.WriteString(highlightStyle.Render(text[start : start+len(term)]))
		i = start + len(term)
	}
	return b.String()
}

// truncate shortens a plain string to n display columns with an ellipsis.
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}
