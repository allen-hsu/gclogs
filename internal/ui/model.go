package ui

import (
	"context"
	"strings"
	"time"

	"github.com/allenhsu/gclogs/internal/gcp"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	fetchLimit      = 200
	olderFetchLimit = 200
	maxEntries      = 3000
	sidebarWidth    = 34
)

type focusArea int

const (
	focusSidebar focusArea = iota
	focusLogs
	focusSearch
)

var severityCycle = []struct {
	val   string
	label string
}{
	{"", "All"},
	{"INFO", "Info+"},
	{"WARNING", "Warn+"},
	{"ERROR", "Error+"},
}

var sinceCycle = []struct {
	val   time.Duration
	label string // short label for the status chip
	long  string // descriptive label for the picker menu
}{
	{5 * time.Minute, "5m", "Last 5 minutes"},
	{15 * time.Minute, "15m", "Last 15 minutes"},
	{30 * time.Minute, "30m", "Last 30 minutes"},
	{time.Hour, "1h", "Last 1 hour"},
	{3 * time.Hour, "3h", "Last 3 hours"},
	{6 * time.Hour, "6h", "Last 6 hours"},
	{12 * time.Hour, "12h", "Last 12 hours"},
	{24 * time.Hour, "24h", "Last 24 hours (1 day)"},
	{3 * 24 * time.Hour, "3d", "Last 3 days"},
	{7 * 24 * time.Hour, "7d", "Last 7 days"},
	{30 * 24 * time.Hour, "30d", "Last 30 days"},
}

const (
	defaultSinceIdx = 3 // Last 1 hour
	errorSevIdx     = 3 // index of "Error+" in severityCycle
)

// Model is the root Bubble Tea model.
type Model struct {
	width, height int
	ready         bool
	quitting      bool
	help          bool

	projectID string
	client    *gcp.LogClient

	demo    bool // synthetic data mode (no GCP); for demos/recording
	demoSeq int

	// sidebar
	tab        gcp.ResourceKind
	runRes     []gcp.Resource
	gceRes     []gcp.Resource
	cursor     int
	loadingRun bool
	loadingGCE bool
	runErr     error
	gceErr     error
	selected   *gcp.Resource

	// logs
	vp          viewport.Model
	entries     []gcp.Entry
	loadingLogs bool
	logErr      error
	verbose     bool
	rawColors   bool // show the app's original ANSI colors instead of ours

	// filters
	sevIdx     int
	sinceIdx   int
	search     textinput.Model
	searchTerm string

	// tail
	following  bool
	tailCtx    context.Context
	tailCancel context.CancelFunc
	tailCh     chan gcp.Entry
	tailErrCh  chan error

	// project picker
	pickingProject  bool
	projects        []gcp.Project
	projCursor      int
	loadingProjects bool
	projErr         error

	// time picker
	pickingTime bool
	timeCursor  int

	// debounced sidebar auto-load
	loadGen int

	// dynamic backward paging
	loadingOlder bool
	noMoreOlder  bool

	// animation
	frame   int
	ticking bool // whether the heartbeat loop is currently running

	// transient one-line notice (e.g. "exported to …"), cleared on next key
	notice string

	focus focusArea
}

// New builds the initial model for the given default project.
func New(projectID string) Model {
	ti := textinput.New()
	ti.Placeholder = "search text…"
	ti.Prompt = "🔍 "
	ti.CharLimit = 200

	return Model{
		projectID: projectID,
		tab:       gcp.KindCloudRun,
		search:    ti,
		focus:     focusSidebar,
		sinceIdx:  defaultSinceIdx,
	}
}

// NewDemo builds a model that runs on synthetic data, with no GCP access.
func NewDemo() Model {
	m := New("demo-project")
	m.demo = true
	return m
}

func (m Model) Init() tea.Cmd {
	if m.demo {
		return tea.Batch(demoResourcesCmd(gcp.KindCloudRun), demoResourcesCmd(gcp.KindGCE))
	}
	return initClientCmd(m.projectID)
}

// animating reports whether anything needs the redraw heartbeat running.
func (m Model) animating() bool {
	return m.loadingLogs || m.following || m.loadingOlder
}

// ---- helpers ----

func (m Model) currentList() []gcp.Resource {
	if m.tab == gcp.KindCloudRun {
		return m.runRes
	}
	return m.gceRes
}

func (m Model) currentQuery() (gcp.Query, bool) {
	if m.selected == nil {
		return gcp.Query{}, false
	}
	// Note: severity and searchTerm are intentionally NOT sent to the server.
	// Both are instant client-side filters (see visibleEntries) so they stay
	// consistent with the inferred severity colors — GCP only knows the raw
	// severity, which is DEFAULT for most plain-text app logs.
	return gcp.Query{
		Kind:        m.selected.Kind,
		ResourceVal: m.selected.FilterID,
		Since:       sinceCycle[m.sinceIdx].val,
	}, true
}

// visibleEntries returns the entries to display after applying the client-side
// severity and search filters.
func (m Model) visibleEntries() []gcp.Entry {
	term := strings.TrimSpace(strings.ToLower(m.searchTerm))
	minRank := gcp.SeverityRank(severityCycle[m.sevIdx].val) // 0 for "All"

	if term == "" && minRank == 0 {
		return m.entries
	}
	out := make([]gcp.Entry, 0, len(m.entries))
	for _, e := range m.entries {
		if minRank > 0 && gcp.SeverityRank(e.Severity) < minRank {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(e.Message), term) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (m *Model) stopTail() {
	if m.tailCancel != nil {
		m.tailCancel()
		m.tailCancel = nil
	}
	m.following = false
}

// refreshLogs returns a command to (re)load logs for the current selection,
// restarting the tail stream if we are in follow mode.
func (m *Model) refreshLogs() tea.Cmd {
	q, ok := m.currentQuery()
	if !ok {
		return nil
	}
	m.noMoreOlder = false
	m.loadingOlder = false

	if m.demo {
		if m.following {
			m.entries = nil
			return tea.Batch(demoFetchCmd(q, time.Now()), demoTailTickCmd())
		}
		m.loadingLogs = true
		m.logErr = nil
		return demoFetchCmd(q, time.Now())
	}

	if m.following {
		// restart tail with new filter
		m.stopTail()
		m.entries = nil
		ctx, cancel := context.WithCancel(context.Background())
		m.tailCtx = ctx
		m.tailCancel = cancel
		m.following = true
		m.tailCh = make(chan gcp.Entry, 64)
		m.tailErrCh = make(chan error, 1)
		m.loadingLogs = false
		// seed with a quick fetch so the view isn't empty, then stream.
		return tea.Batch(
			fetchLogsCmd(m.client, q, 100),
			startTailCmd(ctx, m.client, q, m.tailCh, m.tailErrCh),
		)
	}
	m.loadingLogs = true
	m.logErr = nil
	return fetchLogsCmd(m.client, q, fetchLimit)
}

// prependEntries adds older entries (returned newest-first) to the front of the
// buffer in chronological order, keeping the oldest when over the cap.
func (m *Model) prependEntries(newestFirst []gcp.Entry) {
	chrono := make([]gcp.Entry, len(newestFirst))
	for i, e := range newestFirst {
		chrono[len(newestFirst)-1-i] = e
	}
	m.entries = append(chrono, m.entries...)
	if len(m.entries) > maxEntries {
		m.entries = m.entries[:maxEntries]
	}
}

func (m *Model) appendEntries(newest []gcp.Entry, chronological bool) {
	if !chronological {
		// newest-first -> reverse to oldest-first
		for i, j := 0, len(newest)-1; i < j; i, j = i+1, j-1 {
			newest[i], newest[j] = newest[j], newest[i]
		}
	}
	m.entries = append(m.entries, newest...)
	if len(m.entries) > maxEntries {
		m.entries = m.entries[len(m.entries)-maxEntries:]
	}
}

func (m *Model) layout() {
	if !m.ready {
		m.vp = viewport.New(m.logInnerWidth(), m.logInnerHeight())
		m.ready = true
	} else {
		m.vp.Width = m.logInnerWidth()
		m.vp.Height = m.logInnerHeight()
	}
}

func (m Model) logPaneWidth() int  { return m.width - sidebarWidth }
func (m Model) logInnerWidth() int { return max(10, m.logPaneWidth()-4) }
func (m Model) paneHeight() int    { return max(3, m.height-2) } // title + status
func (m Model) logInnerHeight() int {
	h := m.paneHeight() - 2 // borders
	h--                     // log header line (always shown)
	if m.focus == focusSearch || m.search.Value() != "" {
		h-- // room for search line
	}
	return max(1, h)
}
