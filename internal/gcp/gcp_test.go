package gcp

import (
	"strings"
	"testing"
	"time"
)

func TestInferSeverity(t *testing.T) {
	cases := map[string]string{
		"[Nest] ERROR something blew up":  "ERROR",
		"a fatal problem occurred":        "ERROR",
		"unhandled exception in handler":  "ERROR",
		"WARN: disk almost full":          "WARNING",
		"this is a warning about latency": "WARNING",
		"request handled status=200":      "",
		"the error_count metric is 0":     "", // no standalone "error" word
		"terror should not match":         "", // word-boundary guard
	}
	for msg, want := range cases {
		if got := inferSeverity(msg); got != want {
			t.Errorf("inferSeverity(%q) = %q, want %q", msg, got, want)
		}
	}
}

func TestStripANSI(t *testing.T) {
	in := "\x1b[32m[Nest]\x1b[39m \x1b[38;5;3mLOG\x1b[39m hello"
	want := "[Nest] LOG hello"
	if got := stripANSI(in); got != want {
		t.Errorf("stripANSI = %q, want %q", got, want)
	}
}

func TestQueryFilterCloudRun(t *testing.T) {
	q := Query{Kind: KindCloudRun, ResourceVal: "my-svc", MinSeverity: "ERROR", Since: time.Hour}
	f := q.Filter(true)
	for _, want := range []string{
		`resource.type="cloud_run_revision"`,
		`resource.labels.service_name="my-svc"`,
		`severity>=ERROR`,
		`timestamp>=`,
	} {
		if !strings.Contains(f, want) {
			t.Errorf("filter missing %q in:\n%s", want, f)
		}
	}
	// Tail filter must not include a timestamp clause.
	if strings.Contains(q.Filter(false), "timestamp>=") {
		t.Errorf("tail filter should not include timestamp clause:\n%s", q.Filter(false))
	}
}

func TestQueryFilterGCE(t *testing.T) {
	q := Query{Kind: KindGCE, ResourceVal: "123456789"}
	f := q.Filter(false)
	if !strings.Contains(f, `resource.type="gce_instance"`) || !strings.Contains(f, `resource.labels.instance_id="123456789"`) {
		t.Errorf("unexpected GCE filter:\n%s", f)
	}
}
