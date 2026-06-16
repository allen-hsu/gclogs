package gcp

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ansiRE matches ANSI escape sequences that apps embed in their stdout logs
// (e.g. NestJS / chalk colored output). We strip them so they don't corrupt the
// TUI's own styling, wrapping, and search highlighting.
var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func stripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	return ansiRE.ReplaceAllString(s, "")
}

var (
	errorWordRE = regexp.MustCompile(`(?i)\b(error|fatal|panic|exception|severe)\b`)
	warnWordRE  = regexp.MustCompile(`(?i)\b(warn|warning)\b`)
)

// inferSeverity guesses a severity from a plain-text message when the log entry
// itself carries none (common for apps that print to stdout). Conservative: only
// promotes on strong, word-boundary signals so we don't paint everything red.
func inferSeverity(msg string) string {
	switch {
	case errorWordRE.MatchString(msg):
		return "ERROR"
	case warnWordRE.MatchString(msg):
		return "WARNING"
	default:
		return ""
	}
}

// Entry is a normalized log entry used across the whole app, independent of
// whether it came from the read API (logadmin) or the live tail stream.
type Entry struct {
	Timestamp time.Time
	Severity  string                 // "DEFAULT","DEBUG","INFO","NOTICE","WARNING","ERROR","CRITICAL","ALERT","EMERGENCY"
	Message   string                 // human-friendly one-line message (ANSI stripped)
	Raw       string                 // same message but with the app's original ANSI colors kept
	Fields    map[string]interface{} // structured payload (nil for plain text)
	Resource  string                 // short resource hint (service / instance)
}

// PrettyJSON returns an indented JSON view of the structured payload, or the
// raw message if the entry has no structured fields.
func (e Entry) PrettyJSON() string {
	if len(e.Fields) == 0 {
		return e.Message
	}
	b, err := json.MarshalIndent(e.Fields, "", "  ")
	if err != nil {
		return e.Message
	}
	return string(b)
}

// SeverityRank maps a severity string to a comparable number so we can filter
// by "this severity and above".
func SeverityRank(s string) int {
	switch strings.ToUpper(s) {
	case "DEBUG":
		return 100
	case "INFO":
		return 200
	case "NOTICE":
		return 300
	case "WARNING":
		return 400
	case "ERROR":
		return 500
	case "CRITICAL":
		return 600
	case "ALERT":
		return 700
	case "EMERGENCY":
		return 800
	default: // DEFAULT and unknown
		return 0
	}
}

// extractMessage pulls a readable one-line message out of an arbitrary payload.
func extractMessage(payload interface{}) (string, map[string]interface{}) {
	switch v := payload.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case map[string]interface{}:
		return messageFromMap(v), v
	default:
		// Anything else (proto, numbers, etc.) -> JSON encode best-effort.
		b, err := json.Marshal(v)
		if err != nil {
			return strings.TrimSpace(strings.ReplaceAll(toString(v), "\n", " ")), nil
		}
		return string(b), nil
	}
}

// messageFromMap looks for the conventional "message" keys; if none exist it
// renders the map compactly so the user still sees something useful.
func messageFromMap(m map[string]interface{}) string {
	for _, key := range []string{"message", "msg", "MESSAGE", "log", "event", "text", "error"} {
		if val, ok := m[key]; ok {
			if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	// No obvious message key: render top-level fields compactly, stable order.
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+compact(m[k]))
	}
	return strings.Join(parts, " ")
}

func compact(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return toString(v)
		}
		return string(b)
	}
}

func toString(v interface{}) string {
	b, _ := json.Marshal(v)
	if len(b) > 0 {
		return string(b)
	}
	return ""
}
