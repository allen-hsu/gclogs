package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/allenhsu/gclogs/internal/gcp"
)

func main() {
	project := os.Getenv("PROJECT")
	if project == "" {
		project = "waterx-infra"
	}
	ctx := context.Background()

	fmt.Println("== Cloud Run services ==")
	run, err := gcp.ListCloudRun(ctx, project)
	if err != nil {
		fmt.Println("  ERROR:", err)
	} else {
		for _, r := range run {
			fmt.Printf("  %-30s %s (id=%s)\n", r.Name, r.Detail, r.FilterID)
		}
		fmt.Printf("  total: %d\n", len(run))
	}

	fmt.Println("== GCE instances ==")
	gce, err := gcp.ListGCE(ctx, project)
	if err != nil {
		fmt.Println("  ERROR:", err)
	} else {
		for _, r := range gce {
			fmt.Printf("  %-30s %s (id=%s)\n", r.Name, r.Detail, r.FilterID)
		}
		fmt.Printf("  total: %d\n", len(gce))
	}

	// Pick a resource to fetch logs from (SERVICE env overrides).
	var q gcp.Query
	target := ""
	if s := os.Getenv("SERVICE"); s != "" {
		target = s
	}
	switch {
	case len(run) > 0:
		val := run[0].FilterID
		if target != "" {
			val = target
		}
		q = gcp.Query{Kind: gcp.KindCloudRun, ResourceVal: val, Since: 24 * time.Hour}
	case len(gce) > 0:
		q = gcp.Query{Kind: gcp.KindGCE, ResourceVal: gce[0].FilterID, Since: 24 * time.Hour}
	default:
		fmt.Println("no resources to fetch logs from")
		return
	}

	fmt.Printf("\n== Logs for %s (%s) ==\n", q.ResourceVal, q.Kind)
	fmt.Println("filter:\n" + q.Filter(true))
	c, err := gcp.NewLogClient(ctx, project)
	if err != nil {
		fmt.Println("client ERROR:", err)
		return
	}
	defer c.Close()

	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	entries, err := c.Fetch(fctx, q, 8)
	if err != nil {
		fmt.Println("fetch ERROR:", err)
		return
	}
	for _, e := range entries {
		fmt.Printf("  [%s] %-5s %s\n", e.Timestamp.Local().Format("15:04:05"), e.Severity, trunc(e.Message, 90))
	}
	fmt.Printf("  total: %d entries\n", len(entries))
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
