package ui

import (
	"fmt"
	"time"

	"github.com/allenhsu/gclogs/internal/gcp"
	tea "github.com/charmbracelet/bubbletea"
)

// Demo mode serves synthetic data so the UI can be shown (and recorded) without
// any GCP credentials — and without leaking real internal logs.

var demoRun = []gcp.Resource{
	{Kind: gcp.KindCloudRun, Name: "checkout-api", FilterID: "checkout-api", Detail: "asia-east1"},
	{Kind: gcp.KindCloudRun, Name: "payments-worker", FilterID: "payments-worker", Detail: "asia-east1"},
	{Kind: gcp.KindCloudRun, Name: "web-frontend", FilterID: "web-frontend", Detail: "asia-east1"},
	{Kind: gcp.KindCloudRun, Name: "image-resizer", FilterID: "image-resizer", Detail: "us-central1"},
	{Kind: gcp.KindCloudRun, Name: "notification-svc", FilterID: "notification-svc", Detail: "us-central1"},
}

var demoGCE = []gcp.Resource{
	{Kind: gcp.KindGCE, Name: "db-primary", FilterID: "1001", Detail: "asia-east1-b · running"},
	{Kind: gcp.KindGCE, Name: "cache-node-1", FilterID: "1002", Detail: "asia-east1-b · running"},
	{Kind: gcp.KindGCE, Name: "batch-runner", FilterID: "1003", Detail: "us-central1-a · terminated"},
	{Kind: gcp.KindGCE, Name: "bastion", FilterID: "1004", Detail: "asia-east1-a · running"},
}

func demoResourcesCmd(kind gcp.ResourceKind) tea.Cmd {
	return func() tea.Msg {
		if kind == gcp.KindCloudRun {
			return resourcesMsg{kind: kind, items: demoRun}
		}
		return resourcesMsg{kind: kind, items: demoGCE}
	}
}

func demoFetchCmd(q gcp.Query, end time.Time) tea.Cmd {
	return func() tea.Msg {
		return logsMsg{forResource: q.ResourceVal, entries: demoEntries(q.ResourceVal, 70, end)}
	}
}

func demoOlderCmd(q gcp.Query, before time.Time) tea.Cmd {
	return func() tea.Msg {
		return olderLogsMsg{forResource: q.ResourceVal, entries: demoEntriesNewestFirst(q.ResourceVal, 40, before)}
	}
}

type demoTailMsg struct{}

func demoTailTickCmd() tea.Cmd {
	return tea.Tick(1100*time.Millisecond, func(time.Time) tea.Msg { return demoTailMsg{} })
}

// demoTemplates is a small pool of representative log events. An event may be
// several entries (a multi-line block) sharing one timestamp.
var demoTemplates = []func(name string) []gcp.Entry{
	func(n string) []gcp.Entry { return []gcp.Entry{{Severity: "INFO", Message: "GET /api/health → 200"}} },
	func(n string) []gcp.Entry { return []gcp.Entry{{Severity: "INFO", Message: "POST /api/checkout → 201"}} },
	func(n string) []gcp.Entry { return []gcp.Entry{{Severity: "DEFAULT", Message: "worker: processed job id=4821 in 38ms"}} },
	func(n string) []gcp.Entry { return []gcp.Entry{{Severity: "DEBUG", Message: "cache hit key=user:1042 ttl=300s"}} },
	func(n string) []gcp.Entry {
		return []gcp.Entry{{Severity: "WARNING", Message: "slow query took=812ms table=orders rows=15234"}}
	},
	func(n string) []gcp.Entry { return []gcp.Entry{{Severity: "INFO", Message: "GET /api/products?page=2 → 200"}} },
	func(n string) []gcp.Entry { return []gcp.Entry{{Severity: "NOTICE", Message: "config reloaded from secret manager"}} },
	func(n string) []gcp.Entry {
		fields := map[string]interface{}{"error": "Service Unavailable", "statusCode": 503, "upstream": n}
		return []gcp.Entry{
			{Severity: "ERROR", Message: "UpstreamError: payment provider timeout", Fields: fields},
			{Severity: "DEFAULT", Message: "    at PaymentClient.charge (app/payments.js:88)"},
			{Severity: "DEFAULT", Message: "    at processQueue (app/worker.js:142)"},
		}
	},
}

func eventAt(name string, t time.Time, i int) []gcp.Entry {
	out := demoTemplates[i%len(demoTemplates)](name)
	for k := range out {
		out[k].Timestamp = t
		if out[k].Raw == "" {
			out[k].Raw = out[k].Message
		}
		out[k].Resource = name
	}
	return out
}

func reverseEntries(s []gcp.Entry) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

// demoEntries returns synthetic entries ending at `end`, NEWEST-FIRST to match
// the real read API contract (the handler reverses them to chronological).
func demoEntries(name string, events int, end time.Time) []gcp.Entry {
	step := 25 * time.Second
	var out []gcp.Entry // build chronological…
	for i := 0; i < events; i++ {
		t := end.Add(-step * time.Duration(events-i))
		out = append(out, eventAt(name, t, i)...)
	}
	reverseEntries(out) // …then flip to newest-first
	return out
}

// demoEntriesNewestFirst returns older synthetic entries (newest-first) for
// backward paging, all strictly older than `before`.
func demoEntriesNewestFirst(name string, events int, before time.Time) []gcp.Entry {
	step := 25 * time.Second
	var out []gcp.Entry // chronological, ending just before `before`
	for i := 0; i < events; i++ {
		t := before.Add(-step * time.Duration(events-i))
		out = append(out, eventAt(name, t, i+3)...)
	}
	reverseEntries(out)
	return out
}

// demoOneEntry produces a single fresh entry for the live-tail simulation.
func demoOneEntry(name string, t time.Time, seq int) gcp.Entry {
	ev := eventAt(name, t, seq)
	e := ev[len(ev)-1]
	e.Message = fmt.Sprintf("%s seq=%d", e.Message, seq)
	e.Raw = e.Message
	return e
}
