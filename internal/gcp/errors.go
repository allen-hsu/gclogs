package gcp

import "strings"

// FriendlyError turns common, scary GCP API errors into plain-language guidance
// aimed at non-DevOps users.
func FriendlyError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	low := strings.ToLower(msg)

	switch {
	case strings.Contains(low, "invalid_grant"), strings.Contains(low, "reauth"),
		strings.Contains(low, "invalid_rapt"), strings.Contains(low, "could not find default credentials"),
		strings.Contains(low, "unauthenticated"):
		return "Not signed in (or session expired).\nRun this in your terminal, then restart:\n  gcloud auth application-default login"
	case strings.Contains(low, "permissiondenied"), strings.Contains(low, "permission denied"),
		strings.Contains(low, "code = permissiondenied"), strings.Contains(low, "403"):
		return "No permission for this resource in this project.\nAsk your admin for the Logs Viewer / Viewer role, or switch project with [p]."
	case strings.Contains(low, "deadline exceeded"), strings.Contains(low, "context deadline"):
		return "Request timed out. Check your network and try again with [r]."
	case strings.Contains(low, "not found"), strings.Contains(low, "404"):
		return "Not found — the project or resource may not exist. Switch project with [p]."
	default:
		return msg
	}
}
