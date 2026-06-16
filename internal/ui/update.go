package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/allenhsu/gclogs/internal/gcp"
	tea "github.com/charmbracelet/bubbletea"
)

// Update wraps updateInner and drives the animation heartbeat only while
// something is actually animating (loading / live / paging). When idle the app
// renders strictly on demand — no continuous redraw.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	nm, cmd := m.updateInner(msg)
	mm, ok := nm.(Model)
	if !ok {
		return nm, cmd
	}
	if mm.animating() && !mm.ticking {
		mm.ticking = true
		return mm, tea.Batch(cmd, heartbeatCmd())
	}
	return mm, cmd
}

func (m Model) updateInner(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		m.renderLogs()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case tickMsg:
		m.frame++
		if m.animating() {
			return m, heartbeatCmd() // keep the loop alive
		}
		m.ticking = false // idle: stop the heartbeat
		return m, nil

	case clientReadyMsg:
		if msg.err != nil {
			m.logErr = msg.err
			return m, nil
		}
		if m.client != nil {
			m.client.Close()
		}
		m.client = msg.client
		m.projectID = msg.projectID
		m.loadingRun, m.loadingGCE = true, true
		return m, tea.Batch(
			loadResourcesCmd(m.projectID, gcp.KindCloudRun),
			loadResourcesCmd(m.projectID, gcp.KindGCE),
		)

	case resourcesMsg:
		if msg.kind == gcp.KindCloudRun {
			m.loadingRun = false
			m.runErr = msg.err
			m.runRes = msg.items
		} else {
			m.loadingGCE = false
			m.gceErr = msg.err
			m.gceRes = msg.items
		}
		// Auto-select the first resource of the current tab so the user sees
		// logs immediately, without an extra keypress.
		if m.selected == nil && msg.kind == m.tab && len(msg.items) > 0 {
			r := msg.items[0]
			m.selected = &r
			m.cursor = 0
			return m, m.refreshLogs()
		}
		return m, nil

	case logsMsg:
		// Ignore results for a resource we've already navigated away from.
		if m.selected == nil || msg.forResource != m.selected.FilterID {
			return m, nil
		}
		m.loadingLogs = false
		m.logErr = msg.err
		if msg.err == nil {
			if m.following {
				// seed fetch for follow mode: prepend before any streamed lines
				seeded := msg.entries
				m.appendEntries(seeded, false)
			} else {
				m.entries = nil
				m.appendEntries(msg.entries, false)
			}
			m.renderLogs()
			m.vp.GotoBottom()
		}
		return m, nil

	case tailEntryMsg:
		if m.following {
			// Don't yank the user down if they scrolled up to read history.
			stickToBottom := m.vp.AtBottom()
			m.appendEntries([]gcp.Entry{gcp.Entry(msg)}, true)
			m.renderLogs()
			if stickToBottom {
				m.vp.GotoBottom()
			}
			return m, waitTailCmd(m.tailCtx, m.tailCh, m.tailErrCh)
		}
		return m, nil

	case olderLogsMsg:
		m.loadingOlder = false
		if m.selected == nil || msg.forResource != m.selected.FilterID {
			return m, nil
		}
		if msg.err != nil {
			m.logErr = msg.err
			return m, nil
		}
		if len(msg.entries) == 0 {
			m.noMoreOlder = true
			return m, nil
		}
		// Prepend while keeping the user's current view fixed in place.
		oldTotal := m.vp.TotalLineCount()
		oldOffset := m.vp.YOffset
		m.prependEntries(msg.entries)
		if len(msg.entries) < olderFetchLimit {
			m.noMoreOlder = true
		}
		m.renderLogs()
		m.vp.SetYOffset(oldOffset + (m.vp.TotalLineCount() - oldTotal))
		return m, nil

	case demoTailMsg:
		if m.following && m.demo && m.selected != nil {
			stick := m.vp.AtBottom()
			m.demoSeq++
			m.appendEntries([]gcp.Entry{demoOneEntry(m.selected.Name, time.Now(), m.demoSeq)}, true)
			m.renderLogs()
			if stick {
				m.vp.GotoBottom()
			}
			return m, demoTailTickCmd()
		}
		return m, nil

	case tailErrMsg:
		m.logErr = msg.err
		m.stopTail()
		return m, nil

	case tailStoppedMsg:
		return m, nil

	case loadDebounceMsg:
		// Only fetch if no newer cursor move has happened since this was scheduled.
		if msg.gen == m.loadGen && m.selected != nil {
			return m, m.refreshLogs()
		}
		return m, nil

	case exportDoneMsg:
		if msg.err != nil {
			m.notice = "✗ export failed: " + msg.err.Error()
		} else {
			m.notice = fmt.Sprintf("✓ exported %d lines → %s", msg.count, msg.path)
		}
		return m, nil

	case projectsMsg:
		m.loadingProjects = false
		m.projErr = msg.err
		m.projects = msg.items
		return m, nil
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.notice = "" // any keypress dismisses a transient notice

	// Modal pickers capture all keys while open.
	if m.pickingProject {
		return m.handleProjectKey(msg)
	}
	if m.pickingTime {
		return m.handleTimeKey(msg)
	}

	// Search input mode: filter the loaded buffer live as the user types.
	if m.focus == focusSearch {
		switch msg.String() {
		case "enter":
			// Keep the filter active, hand focus back to the log pane.
			m.searchTerm = m.search.Value()
			m.focus = focusLogs
			m.search.Blur()
			m.layout()
			m.renderLogs()
			m.vp.GotoBottom()
			return m, nil
		case "esc":
			// Cancel: clear the filter entirely.
			m.search.SetValue("")
			m.searchTerm = ""
			m.focus = focusLogs
			m.search.Blur()
			m.layout()
			m.renderLogs()
			m.vp.GotoBottom()
			return m, nil
		default:
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.searchTerm = m.search.Value() // instant, client-side
			m.renderLogs()
			return m, cmd
		}
	}

	switch msg.String() {
	case "ctrl+c", "q":
		m.stopTail()
		m.quitting = true
		return m, tea.Quit

	case "?":
		m.help = !m.help
		return m, nil

	case "tab":
		if m.focus == focusSidebar {
			m.focus = focusLogs
		} else {
			m.focus = focusSidebar
		}
		return m, nil

	case "1":
		return m.switchTab(gcp.KindCloudRun)

	case "2":
		return m.switchTab(gcp.KindGCE)

	case "p":
		m.pickingProject = true
		m.projCursor = 0
		m.loadingProjects = true
		return m, loadProjectsCmd()

	case "/":
		m.focus = focusSearch
		m.search.Focus()
		m.layout()
		return m, textinputBlink()

	case "s":
		// Instant client-side severity filter (consistent with the colors).
		m.sevIdx = (m.sevIdx + 1) % len(severityCycle)
		m.renderLogs()
		m.vp.GotoBottom()
		return m, nil

	case "t":
		m.pickingTime = true
		m.timeCursor = m.sinceIdx
		return m, nil

	case "v":
		m.verbose = !m.verbose
		m.renderLogs()
		return m, nil

	case "c":
		// Toggle the app's original ANSI colors vs our normalized view.
		m.rawColors = !m.rawColors
		m.renderLogs()
		return m, nil

	case "e":
		// Quick "errors only" toggle (errors+ <-> all).
		if m.sevIdx == errorSevIdx {
			m.sevIdx = 0
		} else {
			m.sevIdx = errorSevIdx
		}
		m.renderLogs()
		m.vp.GotoBottom()
		return m, nil

	case "w":
		// Export the currently visible logs to a file.
		if m.selected != nil && len(m.entries) > 0 {
			return m, exportLogsCmd(m.visibleEntries(), m.selected.Name)
		}
		return m, nil

	case "r":
		return m, m.refreshLogs()

	case "f":
		return m.toggleFollow()
	}

	// Navigation depends on focus.
	if m.focus == focusSidebar {
		return m.handleSidebarNav(msg)
	}

	// Logs focus.
	switch msg.String() {
	case "left", "h", "esc":
		// Return to the sidebar (symmetric with right/l).
		m.focus = focusSidebar
		return m, nil
	case "G", "end":
		// Jump to the newest line; re-engages live follow-to-bottom.
		m.vp.GotoBottom()
		return m, nil
	}

	// g/Home jump to the top; everything else delegates to the viewport.
	var cmd tea.Cmd
	if s := msg.String(); s == "g" || s == "home" {
		m.vp.GotoTop()
	} else {
		m.vp, cmd = m.vp.Update(msg)
	}

	// Reaching the top auto-loads an older page (dynamic backward paging).
	if m.vp.AtTop() && !m.loadingOlder && !m.noMoreOlder && (m.client != nil || m.demo) &&
		m.selected != nil && len(m.entries) > 0 {
		if q, ok := m.currentQuery(); ok {
			m.loadingOlder = true
			oldest := m.entries[0].Timestamp
			if m.demo {
				return m, tea.Batch(cmd, demoOlderCmd(q, oldest))
			}
			return m, tea.Batch(cmd, fetchOlderCmd(m.client, q, oldest, olderFetchLimit))
		}
	}
	return m, cmd
}

// switchTab changes the resource type and auto-loads the first item of that tab.
func (m Model) switchTab(kind gcp.ResourceKind) (tea.Model, tea.Cmd) {
	m.tab = kind
	m.cursor = 0
	m.focus = focusSidebar
	list := m.currentList()
	if len(list) > 0 {
		r := list[0]
		m.selected = &r
		m.stopTail()
		return m, m.refreshLogs()
	}
	return m, nil
}

func (m Model) handleSidebarNav(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := m.currentList()
	moved := false
	switch msg.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			moved = true
		}
	case "down", "j":
		if m.cursor < len(list)-1 {
			m.cursor++
			moved = true
		}
	case "g", "home":
		if m.cursor != 0 {
			m.cursor = 0
			moved = true
		}
	case "G", "end":
		if last := len(list) - 1; last >= 0 && m.cursor != last {
			m.cursor = last
			moved = true
		}
	case "enter", "l", "right":
		// Resource is already loaded as you move; Enter just jumps to the logs.
		m.focus = focusLogs
		return m, nil
	}

	// Moving the cursor auto-loads that resource's logs (no Enter needed), but
	// debounced so holding the arrow keys doesn't fire an API call per step.
	if moved && m.cursor >= 0 && m.cursor < len(list) {
		r := list[m.cursor]
		if m.selected == nil || m.selected.FilterID != r.FilterID || m.selected.Kind != r.Kind {
			m.selected = &r
			m.stopTail() // switching resources cancels any live tail
			m.loadingLogs = true
			m.logErr = nil
			m.loadGen++
			return m, debounceLoadCmd(m.loadGen)
		}
	}
	return m, nil
}

func (m Model) handleProjectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.pickingProject = false
		return m, nil
	case "up", "k":
		if m.projCursor > 0 {
			m.projCursor--
		}
	case "down", "j":
		if m.projCursor < len(m.projects)-1 {
			m.projCursor++
		}
	case "enter":
		if m.projCursor >= 0 && m.projCursor < len(m.projects) {
			p := m.projects[m.projCursor]
			m.pickingProject = false
			m.stopTail()
			m.selected = nil
			m.entries = nil
			m.runRes, m.gceRes = nil, nil
			m.cursor = 0
			m.renderLogs()
			return m, initClientCmd(p.ID)
		}
	}
	return m, nil
}

func (m Model) handleTimeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc", "q", "t":
		m.pickingTime = false
		return m, nil
	case "up", "k":
		if m.timeCursor > 0 {
			m.timeCursor--
		}
		return m, nil
	case "down", "j":
		if m.timeCursor < len(sinceCycle)-1 {
			m.timeCursor++
		}
		return m, nil
	case "enter":
		m.pickingTime = false
		if m.timeCursor != m.sinceIdx {
			m.sinceIdx = m.timeCursor
			return m, m.refreshLogs()
		}
		return m, nil
	}
	// Number keys 1-9 jump straight to that option and apply immediately.
	if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
		idx := int(key[0] - '1')
		if idx < len(sinceCycle) {
			m.pickingTime = false
			if idx != m.sinceIdx {
				m.sinceIdx = idx
				return m, m.refreshLogs()
			}
		}
	}
	return m, nil
}

func (m Model) toggleFollow() (tea.Model, tea.Cmd) {
	if m.selected == nil {
		return m, nil
	}
	if m.following {
		m.stopTail()
		return m, nil
	}
	q, _ := m.currentQuery()

	if m.demo {
		m.following = true
		m.focus = focusLogs
		m.layout()
		return m, demoTailTickCmd()
	}

	m.following = true
	m.entries = nil
	ctx, cancel := context.WithCancel(context.Background())
	m.tailCtx = ctx
	m.tailCancel = cancel
	m.tailCh = make(chan gcp.Entry, 64)
	m.tailErrCh = make(chan error, 1)
	m.focus = focusLogs
	m.layout()
	return m, tea.Batch(
		fetchLogsCmd(m.client, q, 100),
		startTailCmd(ctx, m.client, q, m.tailCh, m.tailErrCh),
	)
}
