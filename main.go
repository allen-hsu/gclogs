package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/allenhsu/gclogs/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	projectFlag := flag.String("project", "", "GCP project ID (defaults to env or gcloud config)")
	demoFlag := flag.Bool("demo", false, "run with synthetic data, no GCP access (for demos)")
	flag.Parse()

	if *demoFlag {
		p := tea.NewProgram(ui.NewDemo(), tea.WithAltScreen(), tea.WithMouseCellMotion())
		if _, err := p.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}

	project := resolveProject(*projectFlag)
	if project == "" {
		fmt.Fprintln(os.Stderr, "could not determine a GCP project.")
		fmt.Fprintln(os.Stderr, "set one with: gclogs -project YOUR_PROJECT")
		fmt.Fprintln(os.Stderr, "or run:        gcloud config set project YOUR_PROJECT")
		os.Exit(1)
	}

	p := tea.NewProgram(ui.New(project), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// resolveProject picks the project from, in order: flag, env, gcloud config.
func resolveProject(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	for _, env := range []string{"GOOGLE_CLOUD_PROJECT", "GCLOUD_PROJECT", "CLOUDSDK_CORE_PROJECT"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	out, err := exec.Command("gcloud", "config", "get-value", "project").Output()
	if err == nil {
		v := strings.TrimSpace(string(out))
		if v != "" && v != "(unset)" {
			return v
		}
	}
	return ""
}
