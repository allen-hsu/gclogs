package gcp

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ResourceKind distinguishes the two resource types we support.
type ResourceKind int

const (
	KindCloudRun ResourceKind = iota
	KindGCE
)

func (k ResourceKind) String() string {
	if k == KindCloudRun {
		return "Cloud Run"
	}
	return "GCE"
}

// Query is a plain-English description of "what logs do I want", which we
// translate into a Cloud Logging filter string so users never see the syntax.
type Query struct {
	Kind        ResourceKind
	ResourceVal string // service name (Cloud Run) or instance id (GCE)
	MinSeverity string // "" means all severities
	Since       time.Duration
	Before      time.Time // when set, fetch entries older than this (paging back)
	Text        string    // free-text search
}

// Filter renders the query as a Cloud Logging advanced filter.
// includeTime controls whether a timestamp clause is added (skipped for tail).
func (q Query) Filter(includeTime bool) string {
	var clauses []string

	switch q.Kind {
	case KindCloudRun:
		clauses = append(clauses, `resource.type="cloud_run_revision"`)
		if q.ResourceVal != "" {
			clauses = append(clauses, fmt.Sprintf(`resource.labels.service_name=%s`, quote(q.ResourceVal)))
		}
	case KindGCE:
		clauses = append(clauses, `resource.type="gce_instance"`)
		if q.ResourceVal != "" {
			clauses = append(clauses, fmt.Sprintf(`resource.labels.instance_id=%s`, quote(q.ResourceVal)))
		}
	}

	if q.MinSeverity != "" {
		clauses = append(clauses, fmt.Sprintf(`severity>=%s`, q.MinSeverity))
	}

	if includeTime {
		if !q.Before.IsZero() {
			// Paging backwards: everything strictly older than the boundary.
			clauses = append(clauses, fmt.Sprintf(`timestamp<%s`, quote(q.Before.UTC().Format(time.RFC3339Nano))))
		} else if q.Since > 0 {
			start := time.Now().Add(-q.Since).UTC().Format(time.RFC3339)
			clauses = append(clauses, fmt.Sprintf(`timestamp>=%s`, quote(start)))
		}
	}

	if t := strings.TrimSpace(q.Text); t != "" {
		// A bare quoted string does a global substring search across the payload.
		clauses = append(clauses, quote(t))
	}

	return strings.Join(clauses, "\n")
}

func quote(s string) string {
	return strconv.Quote(s)
}
