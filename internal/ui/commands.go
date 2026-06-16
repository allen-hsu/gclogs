package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/allenhsu/gclogs/internal/gcp"
	tea "github.com/charmbracelet/bubbletea"
)

// ---- Messages ----

type clientReadyMsg struct {
	projectID string
	client    *gcp.LogClient
	err       error
}

type resourcesMsg struct {
	kind  gcp.ResourceKind
	items []gcp.Resource
	err   error
}

type logsMsg struct {
	forResource string // FilterID this result belongs to (race guard)
	entries     []gcp.Entry
	err         error
}

type olderLogsMsg struct {
	forResource string
	entries     []gcp.Entry
	err         error
}

type exportDoneMsg struct {
	path  string
	count int
	err   error
}

// tickMsg drives all animation (loading spinner, LIVE pulse).
type tickMsg struct{}

// exportLogsCmd writes the currently visible entries to a plain-text file in the
// working directory, so the user can hand them off to a developer.
func exportLogsCmd(entries []gcp.Entry, name string) tea.Cmd {
	return func() tea.Msg {
		safe := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				return r
			}
			return '-'
		}, name)
		if safe == "" {
			safe = "logs"
		}
		fname := fmt.Sprintf("gclogs-%s-%s.log", safe, time.Now().Format("20060102-150405"))
		var b strings.Builder
		for _, e := range entries {
			b.WriteString(e.Timestamp.Local().Format("2006-01-02 15:04:05"))
			b.WriteByte('\t')
			b.WriteString(e.Severity)
			b.WriteByte('\t')
			b.WriteString(e.Message)
			b.WriteByte('\n')
		}
		if err := os.WriteFile(fname, []byte(b.String()), 0o644); err != nil {
			return exportDoneMsg{err: err}
		}
		abs, err := filepath.Abs(fname)
		if err != nil {
			abs = fname
		}
		return exportDoneMsg{path: abs, count: len(entries)}
	}
}

func heartbeatCmd() tea.Cmd {
	return tea.Tick(450*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

type projectsMsg struct {
	items []gcp.Project
	err   error
}

type tailEntryMsg gcp.Entry
type tailErrMsg struct{ err error }
type tailStoppedMsg struct{}

// loadDebounceMsg fires after the user stops moving the sidebar cursor.
type loadDebounceMsg struct{ gen int }

const debounceDelay = 180 * time.Millisecond

func debounceLoadCmd(gen int) tea.Cmd {
	return tea.Tick(debounceDelay, func(time.Time) tea.Msg {
		return loadDebounceMsg{gen: gen}
	})
}

// ---- Commands ----

func initClientCmd(projectID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c, err := gcp.NewLogClient(ctx, projectID)
		return clientReadyMsg{projectID: projectID, client: c, err: err}
	}
}

func loadResourcesCmd(projectID string, kind gcp.ResourceKind) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var (
			items []gcp.Resource
			err   error
		)
		if kind == gcp.KindCloudRun {
			items, err = gcp.ListCloudRun(ctx, projectID)
		} else {
			items, err = gcp.ListGCE(ctx, projectID)
		}
		return resourcesMsg{kind: kind, items: items, err: err}
	}
}

func fetchLogsCmd(c *gcp.LogClient, q gcp.Query, limit int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		entries, err := c.Fetch(ctx, q, limit)
		return logsMsg{forResource: q.ResourceVal, entries: entries, err: err}
	}
}

// fetchOlderCmd pages backwards: entries strictly older than `before`.
func fetchOlderCmd(c *gcp.LogClient, q gcp.Query, before time.Time, limit int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		q.Before = before
		entries, err := c.Fetch(ctx, q, limit)
		return olderLogsMsg{forResource: q.ResourceVal, entries: entries, err: err}
	}
}

func loadProjectsCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items, err := gcp.ListProjects(ctx)
		return projectsMsg{items: items, err: err}
	}
}

// startTailCmd launches the streaming goroutine and returns the first wait cmd.
func startTailCmd(ctx context.Context, c *gcp.LogClient, q gcp.Query, out chan gcp.Entry, errc chan error) tea.Cmd {
	go c.Tail(ctx, q, out, errc)
	return waitTailCmd(ctx, out, errc)
}

// waitTailCmd blocks for the next streamed entry / error / cancellation.
func waitTailCmd(ctx context.Context, out chan gcp.Entry, errc chan error) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return tailStoppedMsg{}
		case e := <-out:
			return tailEntryMsg(e)
		case err := <-errc:
			return tailErrMsg{err: err}
		}
	}
}
