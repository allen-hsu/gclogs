package ui

import "github.com/charmbracelet/lipgloss"

// Palette — restrained, professional, GCP-flavored (inspired by tgcp). A light
// blue brand accent over muted greys; Google brand colors for the wordmark.
const (
	gBlue   = "#4285F4"
	gRed    = "#DB4437"
	gYellow = "#F4B400"
	gGreen  = "#0F9D58"
)

// googleSeq colors the letters of the wordmark, Google-logo style.
var googleSeq = []string{gBlue, gRed, gYellow, gBlue, gGreen, gRed}

var (
	colorBrand   = lipgloss.Color("39")  // GCP blue
	colorAccent  = lipgloss.Color("75")  // light blue (highlights, selection)
	colorAccent2 = lipgloss.Color("45")  // cyan (informational)
	colorText    = lipgloss.Color("252") // near-white
	colorDim     = lipgloss.Color("245") // muted text
	colorFaint   = lipgloss.Color("240") // borders / very faint
	colorBg      = lipgloss.Color("236")
	colorOK      = lipgloss.Color("42") // green

	barBg    = lipgloss.Color("235") // status bar background
	barFg    = lipgloss.Color("246") // status bar foreground
	headerBg = lipgloss.Color("237")

	// Severity palette — Logcat-like: calm info, loud warnings/errors.
	sevError    = lipgloss.Color("203")
	sevCritical = lipgloss.Color("197")
	sevWarning  = lipgloss.Color("214")
	sevInfo     = lipgloss.Color("75")
	sevDebug    = lipgloss.Color("245")
	sevDefault  = lipgloss.Color("244")
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(colorBrand)

	sidebarStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorFaint).
			Padding(0, 1)

	sidebarFocusedStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorAccent).
				Padding(0, 1)

	logPaneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorFaint).
			Padding(0, 1)

	logPaneFocusedStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorAccent).
				Padding(0, 1)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("232")).
			Background(colorAccent).
			Padding(0, 1)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorDim).
				Background(lipgloss.Color("238")).
				Padding(0, 1)

	selectedItemStyle = lipgloss.NewStyle().
				Foreground(colorAccent).
				Bold(true)

	itemStyle = lipgloss.NewStyle().Foreground(colorText)

	detailStyle = lipgloss.NewStyle().Foreground(colorDim)

	timestampStyle = lipgloss.NewStyle().Foreground(colorDim)

	helpStyle = lipgloss.NewStyle().Foreground(colorDim)

	statusBarStyle = lipgloss.NewStyle().
			Foreground(barFg).
			Background(barBg)

	filterChipStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("232")).
			Background(colorAccent).
			Padding(0, 1)

	followOnStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("232")).
			Background(colorOK).
			Padding(0, 1)

	// Subtle search highlight: a soft tint + underline, no loud background.
	highlightStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("223")).
			Underline(true)

	errorBoxStyle = lipgloss.NewStyle().
			Foreground(sevError).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(sevError).
			Padding(0, 1)
)

// severityColor returns the accent color for a severity string.
func severityColor(sev string) lipgloss.Color {
	switch sev {
	case "ERROR":
		return sevError
	case "CRITICAL", "ALERT", "EMERGENCY":
		return sevCritical
	case "WARNING":
		return sevWarning
	case "INFO", "NOTICE":
		return sevInfo
	case "DEBUG":
		return sevDebug
	default:
		return sevDefault
	}
}

// levelLabel returns a fixed-width (5) level token. DEFAULT is blank so plain
// logs without a severity don't show noisy filler.
func levelLabel(sev string) string {
	label := ""
	switch sev {
	case "ERROR":
		label = "ERROR"
	case "WARNING":
		label = "WARN"
	case "CRITICAL":
		label = "CRIT"
	case "ALERT":
		label = "ALERT"
	case "EMERGENCY":
		label = "EMERG"
	case "INFO":
		label = "INFO"
	case "NOTICE":
		label = "NOTE"
	case "DEBUG":
		label = "DEBUG"
	default:
		label = ""
	}
	if len(label) > 5 {
		label = label[:5]
	}
	for len(label) < 5 {
		label += " "
	}
	return label
}

// logo renders the "gclogs" wordmark in Google brand colors.
func logo() string {
	runes := []rune("gclogs")
	var out string
	for i, r := range runes {
		c := googleSeq[i%len(googleSeq)]
		out += lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c)).Render(string(r))
	}
	return out
}
