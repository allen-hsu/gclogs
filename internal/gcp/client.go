package gcp

import (
	"context"
	"fmt"
	"strings"

	"cloud.google.com/go/logging"
	loggingv2 "cloud.google.com/go/logging/apiv2"
	"cloud.google.com/go/logging/apiv2/loggingpb"
	"cloud.google.com/go/logging/logadmin"
	"google.golang.org/api/iterator"
	"google.golang.org/protobuf/types/known/structpb"
)

// LogClient reads and tails logs for a single project.
type LogClient struct {
	projectID string
	admin     *logadmin.Client
	tail      *loggingv2.Client
}

// NewLogClient builds a client using Application Default Credentials.
func NewLogClient(ctx context.Context, projectID string) (*LogClient, error) {
	admin, err := logadmin.NewClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("logging admin client: %w", err)
	}
	tail, err := loggingv2.NewClient(ctx)
	if err != nil {
		_ = admin.Close()
		return nil, fmt.Errorf("logging tail client: %w", err)
	}
	return &LogClient{projectID: projectID, admin: admin, tail: tail}, nil
}

func (c *LogClient) Close() {
	if c.admin != nil {
		_ = c.admin.Close()
	}
	if c.tail != nil {
		_ = c.tail.Close()
	}
}

// Fetch returns up to limit entries (newest first) matching the query.
func (c *LogClient) Fetch(ctx context.Context, q Query, limit int) ([]Entry, error) {
	filter := q.Filter(true)
	it := c.admin.Entries(ctx, logadmin.Filter(filter), logadmin.NewestFirst())
	// Ask the API for the whole batch in one page so the first paint is a single
	// round trip instead of several sequential ones.
	it.PageInfo().MaxSize = limit

	entries := make([]Entry, 0, limit)
	for len(entries) < limit {
		e, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return entries, fmt.Errorf("read entries: %w", err)
		}
		entries = append(entries, fromAdmin(e))
	}
	return entries, nil
}

// Tail opens a live stream and pushes each new entry to out until ctx is done.
// It blocks; run it in a goroutine. Errors (other than cancellation) go to errc.
func (c *LogClient) Tail(ctx context.Context, q Query, out chan<- Entry, errc chan<- error) {
	stream, err := c.tail.TailLogEntries(ctx)
	if err != nil {
		errc <- fmt.Errorf("open tail stream: %w", err)
		return
	}
	defer func() { _ = stream.CloseSend() }()

	req := &loggingpb.TailLogEntriesRequest{
		ResourceNames: []string{"projects/" + c.projectID},
		Filter:        q.Filter(false),
	}
	if err := stream.Send(req); err != nil {
		errc <- fmt.Errorf("send tail request: %w", err)
		return
	}

	for {
		resp, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return // cancelled, expected
			}
			errc <- fmt.Errorf("tail stream: %w", err)
			return
		}
		for _, e := range resp.Entries {
			select {
			case <-ctx.Done():
				return
			case out <- fromProto(e):
			}
		}
	}
}

// fromAdmin normalizes a logadmin (read API) entry.
func fromAdmin(e *logging.Entry) Entry {
	var resource string
	if e.Resource != nil {
		resource = resourceHint(e.Resource.GetLabels())
	}
	msg, fields := extractMessage(e.Payload)
	clean := oneLine(msg)
	raw := flatten(msg)
	if clean == "" && e.HTTPRequest != nil {
		method, url := "", ""
		if r := e.HTTPRequest.Request; r != nil {
			method = r.Method
			if r.URL != nil {
				url = r.URL.String()
			}
		}
		clean = httpSummary(method, url, e.HTTPRequest.Status)
		raw = clean
	}
	return Entry{
		Timestamp: e.Timestamp,
		Severity:  finalSeverity(e.Severity.String(), clean),
		Message:   clean,
		Raw:       raw,
		Fields:    fields,
		Resource:  resource,
	}
}

// fromProto normalizes a tail-stream proto entry.
func fromProto(e *loggingpb.LogEntry) Entry {
	var payload interface{}
	switch p := e.GetPayload().(type) {
	case *loggingpb.LogEntry_TextPayload:
		payload = p.TextPayload
	case *loggingpb.LogEntry_JsonPayload:
		payload = structToMap(p.JsonPayload)
	case *loggingpb.LogEntry_ProtoPayload:
		payload = p.ProtoPayload.String()
	}
	msg, fields := extractMessage(payload)
	clean := oneLine(msg)
	raw := flatten(msg)
	if clean == "" {
		if hr := e.GetHttpRequest(); hr != nil {
			clean = httpSummary(hr.GetRequestMethod(), hr.GetRequestUrl(), int(hr.GetStatus()))
			raw = clean
		}
	}
	ent := Entry{
		Severity: finalSeverity(e.GetSeverity().String(), clean),
		Message:  clean,
		Raw:      raw,
		Fields:   fields,
		Resource: resourceHint(e.GetResource().GetLabels()),
	}
	if e.GetTimestamp() != nil {
		ent.Timestamp = e.GetTimestamp().AsTime()
	}
	return ent
}

// httpSummary builds a one-line message for request logs that carry no payload.
func httpSummary(method, url string, status int) string {
	parts := strings.TrimSpace(method + " " + url)
	if parts == "" && status == 0 {
		return ""
	}
	if status > 0 {
		if parts == "" {
			return fmt.Sprintf("HTTP %d", status)
		}
		return fmt.Sprintf("%s → %d", parts, status)
	}
	return parts
}

func structToMap(s *structpb.Struct) map[string]interface{} {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

func resourceHint(labels map[string]string) string {
	for _, k := range []string{"service_name", "instance_id", "function_name", "container_name"} {
		if v, ok := labels[k]; ok && v != "" {
			return v
		}
	}
	return ""
}

// finalSeverity normalizes the API severity and, if it's unset (DEFAULT),
// tries to infer one from the message text.
func finalSeverity(raw, msg string) string {
	sev := normSeverity(raw)
	if sev == "DEFAULT" {
		if inf := inferSeverity(msg); inf != "" {
			return inf
		}
	}
	return sev
}

func normSeverity(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return "DEFAULT"
	}
	return s
}

func oneLine(s string) string {
	return flatten(stripANSI(s))
}

// flatten collapses a message to a single line without touching ANSI codes.
func flatten(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}
