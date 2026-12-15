# Ugeplanen

[![CI](https://github.com/baqqer/Ugeplanen/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/baqqer/Ugeplanen/actions/workflows/ci.yml)
[![Release](https://github.com/baqqer/Ugeplanen/actions/workflows/release.yml/badge.svg)](https://github.com/baqqer/Ugeplanen/actions/workflows/release.yml)

> **Notice:** This application is a "vibecoded" project, optimized for fast iterations, local deployment simplicity, and clean standard library implementations without excessive abstractions or enterprise architecture.

Ugeplanen is a lightweight, self-contained day scheduler for small, simple tasks, made for a family tablet on the local network. It is not a calendar: each day holds a few small tasks (chores, routines, little activities) that add value through enrichment for whoever completes them, and ticking one off is meant to feel good. It is built as a single-binary Go application with no external runtime dependencies. All configuration, settings, and task data are stored locally in a single, portable JSON file.

## Features

### The dashboard

* **Small tasks, not appointments**: each day lists its tasks as small boxes with the task's color on the left edge. Tick a task off and the box turns green. Tasks are sorted by time (tasks without a time come first), and one-off tasks are listed below the template tasks under an **Ad-hoc** divider.
* **This week and next week**: by default the dashboard shows this week, Monday to Sunday, with next week folded away under its heading. Each device remembers whether next week was open. Today is highlighted, and the week number and dates can be shown.
* **Days on the dashboard**: instead of the two weeks, show just today, or 2 to 7 days starting today (running into next week when needed). This setting is for desktop browsers: with the vertical layout it picks the days in the list, with the horizontal layout it caps how many days sit side by side. Phones and tablets always use the swipe view below.
* **Add a task from the dashboard**: the `+` on each day opens a small form. Choose **Only this day** for a one-off task, or **Every <weekday>** for a task that repeats. A repeating task goes into the template for that weekday and onto that weekday in this week and next week. Pick a color with the round swatches (default: no color). The time (**Tid (valgfri)** / **Time (optional)**) can be left empty. iPhone, iPad and Mac get the system time picker; other devices type the time (e.g. `8:30` or `830`), which is checked and saved as `HH:MM`. A red × removes a chosen time, and **Cancel** (or Escape) closes the form without saving.
* **Edit tasks from the dashboard**: the pencil next to each day's `+` turns on edit mode for that day. Tap a task to change its title, color or time, or to delete it. Changes apply to that day only; use the template editor to change every week.
* **Completion widgets**: circles in the header, as tall as the icon buttons, one per task color plus one for all tasks (a ring with every color). Each shows the percentage of today's tasks in it that are done. A circle is an outline while some are left, and fills in once they are all done; it changes as soon as a task is ticked off. Hover or a screen reader also gives the count. A color's circle only appears on days that have tasks in that color. Turn them on in Settings under **Fremskridt** / **Progress**. **Count ad-hoc tasks** decides whether one-off tasks are included (on by default).
* **Motivational messages**: turn on **Vis motiverende beskeder** / **Show motivational messages** in Settings to show a short, encouraging message in the header, left of the completion circles. It changes by itself every 15 minutes while the page is open (no reload needed), going through all the messages in a shuffled order before any repeats. There are over 40 built-in messages in Danish and in English (following the language setting), each list written for its own language. Write your own, one per line, and choose whether to mix them with the built-in ones or show only your own.
* **Header layout**: the title, the message, the circles and the buttons share one row when they fit at full size. When they don't (on phones, or with a long message or many circles), the message and circles move to a row of their own below the title and buttons, so nothing ever sits on top of the title.
* **Light or dark**: under **Farvetema** / **Color theme** in Settings, choose **Automatisk** / **Automatic** (the default: follow the device's or browser's light/dark setting), **Lyst** / **Light** or **Mørkt** / **Dark**. The choice applies to every device that opens Ugeplanen, and the settings page shows it as soon as you pick it.
* **Calm header**: the page title on the left and two icon buttons on the right, for the template editor and settings.
* **Footer on every page**: **Ugeplanen © <year> Donkey.dk** (the year follows the clock), the running version (the release tag such as `v0.0.3`, a numbered dev build such as `v0.0.4-dev.12` for `:dev` images, or `dev` for local builds). The version, with the GitHub icon, links to the source code on GitHub.

### Devices and the swipe view

Ugeplanen is made for a tablet first (a wall-mounted or kitchen tablet, portrait or landscape), must work well on phones, and also works in desktop browsers. The device type is detected from the user agent, touch support and screen size, including iPads that report a desktop user agent.

* **Phones and tablets** show today first, with as many days side by side as fit the screen, at most 5 (an iPad shows 5 in landscape and 4 in portrait, a phone in portrait shows 1). If a task title would then not show nicely (more than 4 lines, or a word too wide for its column), one day fewer is shown, and again until every title fits. The rest of the next 7 days are a swipe away. A row of day tabs at the top (**I dag** / **Today**, then short day names with the day of the month) outlines the days on screen, and today's tab is always filled so it stands out; tap a tab to bring that day into view. With **Show this week's days that have passed** on (the default), this week's earlier days come before today, a swipe or tap back (tablets and computers; phones leave them out so the tabs stay big enough). A reload, such as after adding a task, stays where you were; opening the page again starts on today.
* **Desktop browsers** look like the tablet: the same row, button, checkbox and circle sizes. With the horizontal desktop layout (the default) they get the same day bar and days side by side as tablets, with about 240px a day (as on phones), fewer when a task title wouldn't fit, up to 5 days. The days move only with the day bar or the arrow buttons at its two ends, never with the mouse wheel or by dragging. With the vertical layout they show the week (or the days on the dashboard setting) as a list.
* **Made for touch**: tap anywhere on a task to tick it off (or tap it again to undo). A scroll that starts on a task doesn't tick it. Buttons and inputs are large enough to hit with a finger, and desktop browsers use the same sizes so they look like the tablet.

### Template and weeks

* **Master template**: the template editor (pencil icon in the header) holds the standard week of repeating tasks, with time, title and color. The time works as on the dashboard: it is optional, iPhone, iPad and Mac get the system time picker, other devices type the time (e.g. `8:30` or `830`, saved as `HH:MM`), and a red × removes a time. A typed time that isn't a real time is marked in red and blocks saving (and copying) until it is fixed. A task can be copied to other weekdays. Saving the template changes only what you changed in it: a new task is added to both weeks, a changed task is updated (and stays ticked off if it was), and a removed task disappears. Tasks you ticked off, edited or deleted on the dashboard are otherwise left as they are, and one-off tasks are kept.
* **New weeks**: when a new ISO week starts, next week becomes this week (with the one-off tasks added for its days and any edits) and a fresh next week is made from the template. Every task starts the new week as not done: a tick never carries over into a new week, even one made on next week's tasks ahead of time. If more than a week has passed, both weeks are made fresh from the template. A one-off task belongs to its own day in its own week (it is saved with its date) and never shows in another week: last week's one-off tasks are dropped, and any left over from an older week are cleaned up when the server starts or the dashboard loads. The week is checked by year and week number, so a long break (even exactly a year, or across a year with a week 53) is handled. A dashboard left open, such as on a wall tablet, reloads itself shortly after midnight, so it moves to the new day and, on Monday, the new week.
* **Reset this week**: a button on the settings page (under **Denne uge** / **This week**) sets this week's template tasks back to the template, not done. It asks first. One-off tasks stay.

### Under the hood

* **Danish and English**: the whole interface is in Danish (default) and English. The language is a setting.
* **Access log**: every request (pages, API calls and static files) is logged to stdout with client IP, time, method, URI, status and latency in milliseconds (`%.3fms`).
* **One JSON file**: everything is stored in `plan.json`. If the file is missing or empty, the server creates it with a default plan. Writes are atomic (temporary file and rename). If the rename fails, for example with `device or resource busy` on a single-file bind mount in Docker or Podman, it writes `plan.json` directly instead (mount a folder to avoid this, see [Running with Docker or Podman](#running-with-docker-or-podman)). Saves happen one at a time. If `plan.json` holds a whole plan followed by leftover bytes (a corruption older versions could cause on a single-file bind mount), the server loads the plan, drops the leftover and rewrites the file, keeping a `plan.json.corrupt-<time>` copy when the directory is writable. Each save is flushed to disk in the background right after it is written.
* **Daily backups**: when the folder holding `plan.json` is writable, the server keeps a copy of it once a day as `plan.json.backup-<date>` and keeps the newest 7. If `plan.json` is empty or can't be read at startup and a backup exists, the server restores the newest backup (keeping the damaged file as `plan.json.corrupt-<time>`) and shows a notice on the dashboard with how to get the server log and a link to report the problem on GitHub, until someone closes it. To roll back by hand, stop the server and copy a backup over `plan.json`.
* **LAN only**: there is no login. Anyone on the local network can use and change the plan, so don't expose it to the internet.

## Technical Stack

* **Backend**: Go standard library only (`net/http`, `html/template`, `encoding/json`). No third-party modules.
* **Frontend**: server-rendered HTML, plain CSS and plain JavaScript (`fetch` calls for ticking off, adding and editing tasks). No build step, bundler or framework.
* **Database**: one JSON file (`plan.json`), kept in memory and written atomically on every change.

## Project Structure

```text
ugeplanen/
├── main.go                  # Server: types, translations, persistence, week logic, HTTP handlers
├── main_test.go             # Unit, handler and template rendering tests
├── plan.json                # JSON database (created on first run, git-ignored)
├── templates/
│   ├── dashboard.html       # Dashboard: week grid for desktops and the swipe view for phones and tablets
│   ├── settings.html        # Settings page
│   ├── manage_templates.html # Master template editor
│   └── footer.html          # Shared page footer (copyright, version linked to GitHub)
├── static/
│   ├── css/style.css        # All styling (light/dark, tablet, phone)
│   └── js/app.js            # Device detection, swipe view, quick-add, edit mode, settings and template editor
├── Dockerfile               # Multi-arch container image
├── .github/workflows/       # CI, dev image on main, releases on version tags
└── .agents/skills/          # Playbooks for coding agents (see AGENTS.md)
```

## Getting Started

### Prerequisites

* Go 1.26 or higher

### Running the Application

1. Clone or download the repository to your local machine:
   ```bash
   cd ugeplanen
   ```

2. Run the application from the repository root (the server reads `templates/` and `static/` from the current directory):
   ```bash
   go run .
   ```

3. Open your web browser and navigate to:
   ```text
   http://localhost:9000
   ```

The application binds to all available network interfaces (`0.0.0.0`), allowing other devices on your home or office local area network (LAN) to access the planner via your machine's local IP address (e.g., `http://192.168.1.15:9000`).

### Building a Single Binary

To build a compiled, production-ready binary with zero dependencies:

```bash
go build -o ugeplanen .
```

Copy the `ugeplanen` binary together with the `templates/` and `static/` folders, and start it from the folder that contains them. Prebuilt binaries for Linux (amd64, arm64, armv7), Windows and macOS are attached to each [GitHub release](https://github.com/baqqer/Ugeplanen/releases).

`plan.json` is created in the current directory. Set `PLAN_PATH` to keep it somewhere else:

```bash
PLAN_PATH=/var/lib/ugeplanen/plan.json ./ugeplanen
```

## Running with Docker or Podman

A prebuilt multi-arch image (`linux/amd64`, `linux/arm64` and `linux/arm/v7`) is published to the GitHub Container Registry:

```text
ghcr.io/baqqer/ugeplanen
```

| Tag | Points to |
| --- | --- |
| `latest` | The newest stable release |
| `0.0.1` | An exact release (`vX.Y.Z` tag without the `v`) |
| `0.0` | The newest patch release of a minor version |
| `dev` | The newest build of `main` (development, may be broken) |
| `0.0.4-dev.12` | One specific dev build: build number 12 (it counts up with every dev build), made after release `v0.0.4`. The footer shows the same version |
| `sha-abc1234` | A specific `main` commit (first 7 characters of the commit hash) |

Release tags are only published when a version tag (`vX.Y.Z`) is pushed. The `dev`, `*-dev.N` and `sha-*` tags are built automatically every time `main` passes CI, so they let you try changes before the next release. Stick with `latest` for everyday use.

The image is public, so no login is needed. The server listens on port `9000` inside the container and keeps all its data in one file, `plan.json`. By default that is `/app/plan.json`; set `PLAN_PATH` to put it somewhere else.

### 1. Create the data folder

Everything Ugeplanen stores lives in `plan.json`, so keep it on the host to keep your plans and settings across restarts and updates. The recommended way is to mount a **folder**: Ugeplanen then saves by writing a temporary file next to `plan.json` and swapping it in, so a power cut or a killed container in the middle of a save can never leave a half-written file. It also keeps the last 7 days of backups in that folder (`plan.json.backup-<date>`) and restores the newest one by itself if `plan.json` is ever empty or broken at startup. Create an empty folder. Ugeplanen creates `plan.json` in it with a default plan on first start:

```bash
mkdir -p ~/ugeplanen/data && cd ~/ugeplanen
```

### 2. Start the container

The container runs as a non-root user, so it must run with your own user ID to be allowed to write to the folder you just created. Without this the container stops right away with `permission denied`.

**Using Docker:**
```bash
docker run -d \
  --name ugeplanen \
  --user "$(id -u):$(id -g)" \
  -p 9000:9000 \
  -e PLAN_PATH=/data/plan.json \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  ghcr.io/baqqer/ugeplanen:latest
```

**Using Podman (rootless):**
```bash
podman run -d \
  --name ugeplanen \
  --userns=keep-id \
  -p 9000:9000 \
  -e PLAN_PATH=/data/plan.json \
  -v "$(pwd)/data:/data:Z" \
  --restart always \
  ghcr.io/baqqer/ugeplanen:latest
```

* `--userns=keep-id` maps your host user into the container and runs Ugeplanen as you, so it can write `plan.json`. If you run Podman as root, use `--user "$(id -u):$(id -g)"` instead, as with Docker.
* `:Z` relabels the folder for SELinux (Fedora, CentOS, RHEL). It is harmless on systems without SELinux.
* Podman has no always-running daemon, so to start Ugeplanen again after a reboot, enable Podman's restart service once with `systemctl --user enable podman-restart.service`. It starts every container that has `--restart always`. A [Quadlet](https://docs.podman.io/en/latest/markdown/podman-systemd.unit.5.html) `.container` file is the alternative if you prefer managing it as a systemd service.

#### Alternative: mount only the file

Mounting just `plan.json` is also supported. Create the file first, then mount it at `/app/plan.json` and leave out `PLAN_PATH`:

```bash
mkdir -p ~/ugeplanen && cd ~/ugeplanen
touch plan.json
docker run -d --name ugeplanen --user "$(id -u):$(id -g)" -p 9000:9000 \
  -v "$(pwd)/plan.json:/app/plan.json" --restart unless-stopped \
  ghcr.io/baqqer/ugeplanen:latest
```

> **Important:** The file must exist on the host *before* you start the container. Otherwise Docker or Podman either refuses to start or creates `plan.json` as a *directory*, and Ugeplanen can't use it.

A single file can't be swapped in, so Ugeplanen writes it in place (the log says `falling back to direct write`). Saves are still queued one at a time, so several devices saving at once are safe, but a crash or power cut in the middle of a save can damage the file. The server can't keep its daily backups either (the log says so once), so copy `plan.json` somewhere yourself now and then, for example with a nightly `cp` in cron.

To move an existing setup to a folder mount, stop and remove the container, move the file into a folder (`mkdir -p data && mv plan.json data/`) and start the container with the folder mount above. Your data is kept.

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

The entire state is kept in `plan.json` (in the working directory, or at `PLAN_PATH`):

```json
{
  "settings": {
    "language": "da",
    "theme": "auto",
    "desktop_layout": "horizontal",
    "mobile_layout": "vertical",
    "show_passed_days": true,
    "highlight_today": true,
    "show_dates": true,
    "show_week_number": true,
    "days_shown": 0,
    "completion_widgets": ["all", "red", "green"],
    "widgets_include_adhoc": true,
    "motivation_enabled": false,
    "motivation_mode": "mix",
    "motivation_messages": ["Husk at drikke vand!"]
  },
  "week_plan": {
    "monday": {
      "day_name_da": "Mandag",
      "day_name_en": "Monday",
      "tasks": [
        { "id": "task_monday_1765700000000000000_0", "time": "07:30", "title": "Brush teeth", "done": false, "color": "blue", "template_id": "task_1765600000000_k3j9x0a2b" },
        { "id": "task_monday_1765700000000000001_0", "time": "", "title": "Water the plants", "done": true, "color": "default", "adhoc": true, "date": "2026-12-14" }
      ]
    },
    ...
  },
  "next_week_plan": { ... },
  "template_plan": { ... },
  "last_week_num": 51,
  "last_week_year": 2026
}
```

* `week_plan` is this week, `next_week_plan` is next week and `template_plan` is the master template. All three have the same seven days.
* `time` is empty or `HH:MM`. `color` is one of `default` (no color), `red`, `green`, `blue`, `yellow` or `purple`. `adhoc: true` marks a one-off task added on the dashboard, and `date` (`YYYY-MM-DD`) is the one day it belongs to; it is dropped from any other week. One-off tasks saved before `date` existed are dated on load from the time in their ID, and dropped if that shows they are from an older week. `template_id` links a week's copy of a template task to the template task it came from (added automatically to older files on load). Times that older versions saved as typed (e.g. `0645`) are turned into `HH:MM` on load.
* `days_shown` is `0` for this week and next week, or `1` to `7` for that many days starting today.
* `completion_widgets` lists the completion widgets shown on the dashboard: `all` and/or any task color, shown in the order `all`, `default`, `red`, `green`, `blue`, `yellow`, `purple`. Empty (or missing) shows none. `widgets_include_adhoc` decides whether one-off tasks count; a missing key means `true`.
* `motivation_enabled` shows motivational messages in the dashboard header. `motivation_mode` is `mix` (own plus built-in messages) or `own` (only own; nothing is shown if there are none). `motivation_messages` holds the user's own messages (trimmed, no duplicates, at most 200 of up to 140 characters).
* `last_week_num` and `last_week_year` are the ISO week and year of `week_plan`, used to detect a new week. A file without `last_week_year` gets it on load (last year if `last_week_num` is past the current week).
* Older files are repaired on load: missing day names, a missing `next_week_plan` and other gaps are filled in.

## Known Issues / TODO

Open bugs and planned improvements. Add an entry when you find a problem you are not fixing right away. Remove it in the change that fixes it. Tablet issues come first because tablets are the primary target.

None right now.

## Testing

The application includes unit and template rendering test suites. To run tests:

```bash
go test -v ./...
```

UI changes can be checked in a headless browser on tablet, phone and desktop with the `ui-check` script, described in `.agents/skills/ui-check/SKILL.md`. It needs Playwright installed on the machine; it isn't a project dependency.

```bash
node .agents/skills/ui-check/ui-check.cjs
```
