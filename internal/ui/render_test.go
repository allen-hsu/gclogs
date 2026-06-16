package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/allenhsu/gclogs/internal/gcp"
)

func testModel(t *testing.T, entries []gcp.Entry) Model {
	t.Helper()
	m := New("test-project")
	m.width, m.height = 100, 30
	m.layout() // initializes the viewport
	sel := gcp.Resource{Kind: gcp.KindCloudRun, Name: "svc", FilterID: "svc"}
	m.selected = &sel
	m.entries = entries
	m.renderLogs()
	return m
}

func mkEntry(sec int, sev, msg string) gcp.Entry {
	// Local zone so the rendered .Local() timestamp matches our assertions.
	base := time.Date(2026, 6, 16, 11, 48, sec, 0, time.Local)
	return gcp.Entry{Timestamp: base, Severity: sev, Message: msg}
}

// A multi-line JSON event emitted as several same-second entries should render
// with a single timestamp prefix and the whole block colored by its worst
// severity (ERROR here).
func TestGroupingCollapsesPrefixAndUsesWorstSeverity(t *testing.T) {
	entries := []gcp.Entry{
		mkEntry(10, "DEFAULT", "response: {"),
		mkEntry(10, "ERROR", "error: 'Service Unavailable',"),
		mkEntry(10, "DEFAULT", "statusCode: 503"),
		mkEntry(10, "DEFAULT", "}"),
	}
	m := testModel(t, entries)
	out := m.vp.View()

	if n := strings.Count(out, "11:48:10"); n != 1 {
		t.Errorf("expected timestamp to appear once for the second-group, got %d\n%s", n, out)
	}
	if !strings.Contains(out, "ERR") {
		t.Errorf("expected ERROR badge on the group block, got:\n%s", out)
	}
	for _, want := range []string{"response: {", "error: 'Service Unavailable',", "statusCode: 503"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing message line %q in:\n%s", want, out)
		}
	}
}

// Entries in different seconds each keep their own timestamp prefix.
func TestDifferentSecondsKeepOwnPrefix(t *testing.T) {
	entries := []gcp.Entry{
		mkEntry(10, "INFO", "first"),
		mkEntry(11, "INFO", "second"),
	}
	m := testModel(t, entries)
	out := m.vp.View()
	if !strings.Contains(out, "11:48:10") || !strings.Contains(out, "11:48:11") {
		t.Errorf("expected both timestamps, got:\n%s", out)
	}
}

// Older pages arrive newest-first and must be prepended in chronological order.
func TestPrependEntriesOrder(t *testing.T) {
	m := New("p")
	m.entries = []gcp.Entry{mkEntry(20, "INFO", "current-a"), mkEntry(21, "INFO", "current-b")}
	// Older batch as returned by the API (newest-first).
	m.prependEntries([]gcp.Entry{mkEntry(12, "INFO", "older-newer"), mkEntry(10, "INFO", "older-oldest")})
	want := []string{"older-oldest", "older-newer", "current-a", "current-b"}
	for i, w := range want {
		if m.entries[i].Message != w {
			t.Errorf("entries[%d] = %q, want %q", i, m.entries[i].Message, w)
		}
	}
}

// The header must make the live/static state unmistakable.
func TestHeaderShowsLiveState(t *testing.T) {
	m := testModel(t, []gcp.Entry{mkEntry(10, "INFO", "x")})
	if h := m.buildLogHeader(120); !strings.Contains(h, "static") {
		t.Errorf("expected static indicator in header, got: %q", h)
	}
	m.following = true
	if h := m.buildLogHeader(120); !strings.Contains(h, "LIVE") {
		t.Errorf("expected LIVE indicator in header, got: %q", h)
	}
}

// The c toggle switches the displayed message between our clean version and the
// app's original ANSI-colored version.
func TestRawColorsToggle(t *testing.T) {
	e := mkEntry(10, "INFO", "clean-message")
	e.Raw = "\x1b[32mcolored-message\x1b[0m"
	m := testModel(t, []gcp.Entry{e})

	if out := m.vp.View(); !strings.Contains(out, "clean-message") {
		t.Errorf("default view should show the clean message, got:\n%s", out)
	}

	m.rawColors = true
	m.renderLogs()
	if out := m.vp.View(); !strings.Contains(out, "colored-message") {
		t.Errorf("raw mode should show the raw message, got:\n%s", out)
	}
}

// Search must filter the loaded buffer instantly (client-side), not via refetch.
func TestVisibleEntriesFiltersBySearchTerm(t *testing.T) {
	m := New("p")
	m.entries = []gcp.Entry{
		mkEntry(10, "INFO", "user logged in"),
		mkEntry(11, "ERROR", "database timeout"),
		mkEntry(12, "INFO", "user logged out"),
	}
	m.searchTerm = "user"
	got := m.visibleEntries()
	if len(got) != 2 {
		t.Fatalf("expected 2 matches for 'user', got %d", len(got))
	}

	m.searchTerm = "TIMEOUT" // case-insensitive
	if got := m.visibleEntries(); len(got) != 1 {
		t.Fatalf("expected 1 case-insensitive match for 'TIMEOUT', got %d", len(got))
	}
}
