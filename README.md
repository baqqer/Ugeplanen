# Ugeplanen

[![CI](https://github.com/baqqer/Ugeplanen/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/baqqer/Ugeplanen/actions/workflows/ci.yml)
[![Release](https://github.com/baqqer/Ugeplanen/actions/workflows/release.yml/badge.svg)](https://github.com/baqqer/Ugeplanen/actions/workflows/release.yml)

> **Notice:** This application is a "vibecoded" project, optimized for fast iterations, local deployment simplicity, and clean standard library implementations without excessive abstractions or enterprise architecture.

Ugeplanen is a lightweight, self-contained weekly calendar and task planner designed for local networks, family dashboards, or home servers. It is built as a single-binary Go application with no external runtime dependencies. All configuration, settings, and task data are stored locally in a single, portable JSON file.

## Features

* **Master Template Blueprint**: Define a standard weekly schedule of recurring tasks (such as chores, lessons, or meals). The active week can be manually or automatically reset back to this blueprint at any time.
* **Ad-hoc Tasks**: Add quick, one-off tasks directly to any day on the dashboard. These tasks can be completed or deleted on the fly and are cleared out when a new week is started.
* **On-the-fly Localization**: Full English and Danish translations are supported. Language preference is saved in the user settings and dynamically updates the interface on reload.
* **Tablet-First Design**: Optimized for tablets (such as a wall-mounted or kitchen tablet) in portrait and landscape, and built to work well on phones too. Desktop browsers are supported.
* **Mobile Touch Support**: Customizable options for Touch-Friendly Mode (enlarging buttons and inputs, removing task radio/checkbox buttons for seamless full-row tapping) and Row-Tap Toggle (allowing you to check off tasks by tapping anywhere on their card row).
* **Automatic Mobile Layout**: Automatically detects when accessed by mobile devices (via user-agent and touch metrics) and stacks dashboard action buttons vertically for perfect full-width visibility and finger-friendly tap targets.
* **Automatic Weekly Reset**: An optional setting that automatically detects a calendar ISO week transition on render and refreshes the active week with a fresh, uncompleted clone of the master template plan.
* **Centralized HTTP Access Logging**: Transparent middleware wrapper that intercepts all request traffic (standard pages, API routes, and static assets) and logs structured entries to stdout in real-time. Displays client IP, timestamp, method, request URI, status code, status text, and response latency formatted strictly in milliseconds (`%.3fms`).
* **Robust Docker Bind-Mount Fallback**: Employs safe, atomic temporary file swaps for database writes. If the atomic swap fails (e.g. `device or resource busy` due to single-file bind mounts in Docker or Podman), the database gracefully falls back to opening, truncating, and writing to `plan.json` directly.
* **Zero-Configuration Database**: Uses a plain-text `plan.json` file. If the file does not exist, the server automatically initializes it with a default structure.

## Technical Stack

* **Backend**: Go (standard library `net/http`, `html/template`, and `encoding/json` are used exclusively).
* **Frontend**: Responsive Vanilla HTML and CSS (no build steps, bundlers, or CSS frameworks) and Vanilla JS for asynchronous updates (AJAX) and layout controls.
* **Database**: Atomic, single-file JSON storage (`plan.json`) with periodic state saving and memory caching.

## Project Structure

```text
ugeplanen/
├── main.go              # Core server, routing, endpoints, and persistence logic
├── main_test.go         # Unit and template rendering tests
├── plan.json            # JSON database (automatically generated on first run)
├── templates/
│   ├── dashboard.html   # Main calendar dashboard grid
│   ├── settings.html    # Configuration editor (layout, language, touch modes)
│   └── manage_templates.html # Master week template schedule editor
└── static/
    ├── css/
    │   └── style.css    # Layout, variables, and responsive styling rules
    └── js/
        └── app.js       # Core frontend scripts, settings storage, and AJAX handlers
```

## Getting Started

### Prerequisites

* Go 1.26 or higher

### Running the Application

1. Clone or download the repository to your local machine:
   ```bash
   cd ugeplanen
   ```

2. Run the application:
   ```bash
   go run main.go
   ```

3. Open your web browser and navigate to:
   ```text
   http://localhost:9000
   ```

The application binds to all available network interfaces (`0.0.0.0`), allowing other devices on your home or office local area network (LAN) to access the planner via your machine's local IP address (e.g., `http://192.168.1.15:9000`).

### Building a Single Binary

To build a compiled, production-ready binary with zero dependencies:

```bash
go build -o ugeplanen main.go
```

You can then copy and run the `ugeplanen` binary on your target machine.

## Running with Docker or Podman

A prebuilt multi-arch image (`linux/amd64`, `linux/arm64` and `linux/arm/v7`) is published to the GitHub Container Registry on every release:

```text
ghcr.io/baqqer/ugeplanen
```

| Tag | Points to |
| --- | --- |
| `latest` | The newest stable release |
| `0.0.1` | An exact release (`vX.Y.Z` tag without the `v`) |
| `0.0` | The newest patch release of a minor version |

The image is public, so no login is needed. The server listens on port `9000` inside the container and keeps all its data in `/app/plan.json`.

### 1. Create the data file

Everything Ugeplanen stores lives in `plan.json`, so mount it from the host to keep your plans and settings across restarts and updates. Create an empty file first. Ugeplanen fills it with a default plan on first start:

```bash
mkdir -p ~/ugeplanen && cd ~/ugeplanen
touch plan.json
```

> **Important:** The file must exist on the host *before* you start the container. Otherwise Docker or Podman either refuses to start or creates `plan.json` as a *directory*, and Ugeplanen can't use it.

### 2. Start the container

The container runs as a non-root user, so it must run with your own user ID to be allowed to write the `plan.json` you just created. Without this the container stops right away with `permission denied`.

**Using Docker:**
```bash
docker run -d \
  --name ugeplanen \
  --user "$(id -u):$(id -g)" \
  -p 9000:9000 \
  -v "$(pwd)/plan.json:/app/plan.json" \
  --restart unless-stopped \
  ghcr.io/baqqer/ugeplanen:latest
```

**Using Podman (rootless):**
```bash
podman run -d \
  --name ugeplanen \
  --userns=keep-id \
  -p 9000:9000 \
  -v "$(pwd)/plan.json:/app/plan.json:Z" \
  --restart always \
  ghcr.io/baqqer/ugeplanen:latest
```

* `--userns=keep-id` maps your host user into the container and runs Ugeplanen as you, so it can write `plan.json`. If you run Podman as root, use `--user "$(id -u):$(id -g)"` instead, as with Docker.
* `:Z` relabels the file for SELinux (Fedora, CentOS, RHEL). It is harmless on systems without SELinux.
* Podman has no always-running daemon, so to start Ugeplanen again after a reboot, enable Podman's restart service once with `systemctl --user enable podman-restart.service`. It starts every container that has `--restart always`. A [Quadlet](https://docs.podman.io/en/latest/markdown/podman-systemd.unit.5.html) `.container` file is the alternative if you prefer managing it as a systemd service.

Then open `http://localhost:9000`, or `http://<host-ip>:9000` from other devices on your network. Use `-p 8080:9000` to serve it on another host port.

### Checking logs

```bash
docker logs -f ugeplanen    # or: podman logs -f ugeplanen
```

### Updating to a new release

Pull the new image, then remove and recreate the container with the same `run` command as above. Your data stays in `plan.json` on the host.

```bash
docker pull ghcr.io/baqqer/ugeplanen:latest
docker rm -f ugeplanen
# run the same "docker run" command as above
```

With Podman, use the same commands with `podman` in place of `docker`. Pin a version tag such as `ghcr.io/baqqer/ugeplanen:0.0.1` instead of `latest` if you want to choose when to upgrade.

### Building the image yourself

To build the image from source instead, run this in the project root and use `ugeplanen` in place of `ghcr.io/baqqer/ugeplanen:latest` in the commands above:

```bash
docker build -t ugeplanen .    # or: podman build -t ugeplanen .
```

## Data Schema

The entire state is maintained in `plan.json` in the working directory:

```json
{
  "settings": {
    "language": "da",
    "desktop_layout": "horizontal",
    "mobile_layout": "vertical",
    "show_passed_days": true,
    "highlight_today": true,
    "show_dates": true,
    "show_week_number": true,
    "touch_friendly_mode": false,
    "row_tap_toggle": false,
    "auto_reset_week": false
  },
  "week_plan": {
    "monday": {
      "day_name_da": "Mandag",
      "day_name_en": "Monday",
      "tasks": []
    },
    ...
  },
  "template_plan": {
    "monday": {
      "day_name_da": "Mandag",
      "day_name_en": "Monday",
      "tasks": []
    },
    ...
  },
  "last_week_num": 27
}
```

## Known Issues / TODO

Open bugs and planned improvements. Add an entry when you find a problem you are not fixing right away. Remove it in the change that fixes it. Tablet issues come first because tablets are the primary target.

### Tablet
- [ ] **Tablets get the phone layout.** `app.js` adds `body.is-mobile` from the user agent (iPad, Android) or touch with width ≤ 768px, so tablets in both orientations get phone styling, such as full-width stacked header buttons. iPadOS 13+ Safari reports a desktop user agent, so a real iPad in landscape may get the desktop layout instead. Tablets need their own, consistent detection and layout.
- [ ] **The week grid wraps on tablets.** Days wrap 5+2 in landscape (1080px) and 4+3 in portrait (810px) instead of showing the full week in one row. Long titles wrap into narrow columns.
- [ ] **Small tap targets in touch-friendly mode** (under 40px): the dashboard `+` quick-add (32px) and the ad-hoc delete `x` (34px), the settings checkbox labels (about 24px tall), and the template editor Copy, Delete and Add buttons (38px).

### Phone
- [ ] **The template editor scrolls horizontally in touch-friendly mode.** On a 390px-wide phone, `table.edit-tasks-table` is 20px (Danish) or 5px (English) wider than the screen.
- [ ] **The template editor's title field is too narrow.** Only 2–3 characters are visible ("Mo", "Aft"), and the color select is under 40px wide.

### Translations
- [ ] **The template editor's Copy and Delete buttons are always in English**, including on Danish pages.
- [ ] **Hardcoded strings in `app.js`:** the ad-hoc delete confirmation is always in English. The "no tasks" text shown after deleting a day's last ad-hoc task is always in Danish.

## Testing

The application includes unit and template rendering test suites. To run tests:

```bash
go test -v ./...
```

UI changes can be checked in a headless browser on tablet, phone and desktop with the `ui-check` script, described in `.agents/skills/ui-check/SKILL.md`. It needs Playwright installed on the machine; it isn't a project dependency.

```bash
node .agents/skills/ui-check/ui-check.cjs
```
