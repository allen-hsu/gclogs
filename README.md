# gclogs — a friendly GCP log viewer for your terminal

`gclogs` is a local terminal UI (TUI) for reading **Cloud Run** and **GCE** logs on
Google Cloud. It's built so that **anyone — not just DevOps — can find and read logs**
without learning the Cloud Logging query language or clicking through the GCP console.

```
┌ gclogs  GCP log viewer ───────────────────────── project: my-project · [p] change · [?] help ┐
│ ┌ 1 Cloud Run  2 GCE ─────┐ ┌ api-server  24h  142 lines ··········· ● LIVE  ↓ bottom ─────┐ │
│ │ ▸ api-server            │ │ 14:03:21 INFO  request handled path=/health status=200       │ │
│ │   asia-east1            │ │ 14:03:25 WARN  slow query took=812ms                          │ │
│ │   worker                │ │ 14:03:31 ERROR failed to connect to db: timeout              │ │
│ │   asia-east1            │ │ …                                                            │ │
│ └─────────────────────────┘ └──────────────────────────────────────────────────────────────┘ │
│  ↑↓ resource · / search · s severity · e errors · t time · f live · w export   ? help · q quit │
└────────────────────────────────────────────────────────────────────────────────────────────────┘
```

## Highlights

- **Resource browser** — the left panel lists every Cloud Run service (across all
  regions) and every GCE instance (across all zones). Move the cursor and the logs
  on the right load automatically — no extra keypress.
- **Plain-language filtering** — switch severity and time range with single keys; the
  app builds the Cloud Logging query for you. You never see the syntax.
- **Instant search** — `/` filters the loaded logs as you type (client-side, no waiting).
- **Live tail** — press `f` to follow new logs in real time, with a pulsing `● LIVE`
  indicator. Scroll up to read history and it won't yank you back down.
- **Readable output** — severity colors (ERROR red, WARNING orange, …), multi-line
  JSON grouped into one block, app ANSI color codes stripped, and severity inferred
  from plain-text logs that GCP doesn't tag.
- **Dynamic loading** — scroll to the top to automatically load older logs.
- **Export** — press `w` to save what you're looking at to a file you can send to a dev.

## Requirements

1. **Go 1.24+** (only to build it).
2. **gcloud SDK**, and you must sign in once for Application Default Credentials:
   ```sh
   gcloud auth application-default login
   ```
   Some organizations require re-running this periodically (you'll see a clear
   "Not signed in" message in the app if your session expires).
3. **A default project** (pick any one):
   ```sh
   gcloud config set project YOUR_PROJECT      # easiest
   export GOOGLE_CLOUD_PROJECT=YOUR_PROJECT     # or an env var
   ./gclogs -project YOUR_PROJECT                # or a flag
   ```
4. **IAM roles** on the project: `roles/logging.viewer` (read logs),
   `roles/run.viewer` and `roles/compute.viewer` (list resources). The standard
   `roles/viewer` covers all of these.

## Install & run

```sh
# From the project directory
go build -o gclogs .
./gclogs                       # uses your default project
./gclogs -project my-project   # or target a specific project

# Or install to your $GOBIN
go install github.com/allenhsu/gclogs@latest
```

## Quick start (for non-DevOps users)

1. Run `./gclogs`. The left panel fills with your services and machines.
2. Press `↑` / `↓` to move between them — logs appear on the right automatically.
3. Press `e` to show only errors, or `/` to search for a word.
4. Press `f` to watch logs live as they happen.
5. Found something a developer should see? Press `w` to export it to a file.
6. Press `q` to quit.

That's it — you never need to type a query.

## Keys

| Key | Action |
|-----|--------|
| `↑↓` / `j k` | Move in the list — **the log on the right switches automatically** (debounced) |
| `→` / `l` / `Enter` | Move focus into the log pane (to scroll) |
| `←` / `h` / `Esc` | Move focus back to the list |
| `Tab` | Toggle focus between list and logs |
| `1` / `2` | Switch between Cloud Run and GCE |
| `g` / `G` | Jump to top / bottom of the logs (bottom re-engages live follow) |
| `/` | Search — instantly filters the loaded logs (Esc clears) |
| `s` | Cycle severity: All → Info+ → Warn+ → Error+ |
| `e` | Quick toggle: **errors only** ⇄ all |
| `t` | Open the time-range menu (5 minutes … 30 days; number keys pick directly) |
| `f` | Live tail (LIVE) on / off |
| `v` | Detail mode: full date in timestamps, expand JSON |
| `c` | Toggle the app's original ANSI colors vs. the normalized view |
| `w` | Export the visible logs to a `.log` file in the current directory |
| `r` | Refresh |
| `p` | Switch GCP project |
| scroll to top | Auto-load older logs |
| `?` | Show the full key list |
| `q` / `Ctrl-C` | Quit |

The header line above the logs always shows: resource name · active filters · line
count · `● LIVE` / `⏸ static` · scroll position.

## What files does it read or write?

`gclogs` has **no config file of its own** and does not require any specific file to
exist. It only touches:

- **Reads** your Application Default Credentials — normally
  `~/.config/gcloud/application_default_credentials.json` (or the file pointed to by
  `GOOGLE_APPLICATION_CREDENTIALS` if you set it). This is the standard Google auth
  the client libraries use.
- **Reads** your default project from, in order: the `-project` flag, the env vars
  `GOOGLE_CLOUD_PROJECT` / `GCLOUD_PROJECT` / `CLOUDSDK_CORE_PROJECT`, then
  `gcloud config get-value project` as a fallback.
- **Writes** a file only when you press `w` — `gclogs-<resource>-<timestamp>.log` in
  the current working directory. Nothing else is ever written.

All log data is fetched live from the Cloud Logging API over your authenticated
connection; nothing is cached to disk.

## Limitations (and why a bastion isn't needed)

`gclogs` reads from Google's **Cloud Logging API** over HTTPS — it **never connects to
your machines**. So jump hosts / bastions, VPC peering, private IPs and firewall rules
are irrelevant: if your laptop has internet and valid credentials, you can read logs
from any instance no matter how locked-down its network is.

The flip side is that gclogs can only show what's already in Cloud Logging:

- **GCE VMs don't ship logs to Cloud Logging by default.** Application/system logs only
  appear if the **Ops Agent** (or the legacy logging agent) is installed on the VM. A
  bare VM will show little or nothing. Cloud Run, in contrast, captures stdout/stderr
  automatically and always works.
- **A log file that lives only on the machine** (never sent to Cloud Logging) cannot be
  read by gclogs — that genuinely needs SSH/bastion access and a different tool.
- **Excluded / rerouted / expired logs** won't show: logs removed by an exclusion filter,
  sent only to a custom bucket / BigQuery / GCS sink, or past retention (the `_Default`
  bucket keeps 30 days) are not visible.
- **Search & severity filter the loaded buffer** (200 entries, plus older pages up to a
  5000 cap). For a rare old error, widen the time range with `t` first.
- **Plain-text severity is inferred** from the message, not authoritative.
- **Running inside a closed network** (no egress / VPC Service Controls) requires reaching
  the `*.googleapis.com` endpoints — again, that's about reaching Google APIs, not your VMs.

## Troubleshooting

- **"Not signed in (or session expired)"** — run `gcloud auth application-default login`
  and restart.
- **"No permission for this resource"** — ask for the Logs Viewer / Viewer role, or
  switch project with `p`.
- **Everything is grey `----` severity** — that app logs plain text without a severity
  field; gclogs infers ERROR/WARNING from the text, and severity filtering (`s` / `e`)
  works on that inference.
- **No logs shown** — widen the time range with `t`, or relax severity with `s`.

## Architecture

```
main.go                  Entry point, project resolution
internal/gcp/            GCP data layer (no UI dependencies)
  client.go              Reads (logadmin) + live tail (logging apiv2 streaming)
  resources.go           Lists Cloud Run / GCE / projects
  query.go               Turns plain conditions into a Cloud Logging filter
  types.go               Normalized log entry, payload formatting, severity inference
  errors.go              Translates GCP errors into plain-language hints
internal/ui/             Bubble Tea TUI
  model.go               State
  update.go              Event handling
  view.go                Rendering (colors, highlighting, header, layout)
  commands.go            Async commands and messages
  styles.go              Lip Gloss styles and the severity palette
cmd/smoke/               Headless check of the GCP integration (no UI)
```

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles), and
[Lip Gloss](https://github.com/charmbracelet/lipgloss).
