# AGENTS.md

Guidance for coding agents and contributors working in this repository. This is the single source of project instructions: do not put instructions in tool- or vendor-specific files (e.g. `CLAUDE.md`, `GEMINI.md`, `.cursorrules`, `copilot-instructions.md`). Update this file instead. Reusable task playbooks ("skills") live in `.agents/skills/<skill-name>/SKILL.md`.

Some tools only read their own file names, so the repository keeps thin pointers that hold no instructions of their own: `CLAUDE.md` only imports this file (`@AGENTS.md`), and `.claude/skills` is a symlink to `.agents/skills`. Keep them that way, and add a pointer like them (never a copy) if another tool needs one.

## Project overview

Ugeplanen is a self-hosted **day scheduler for small, simple tasks** on a home/family LAN. **It is not a calendar.** Its tasks are small things that add value through enrichment for the person who completes them (a chore, a routine, a little activity), so completing a task is the moment that matters: design for a clear, rewarding "done", not for appointments, time slots or planning far ahead. It is one Go binary (standard library only) that serves server-rendered HTML pages plus a small JSON API, and stores everything in one JSON file (`plan.json`).

- No authentication: it trusts everyone on the local network.
- UI is bilingual: English (`en`, the default for a new plan) and Danish (`da`).
- **Target devices: optimized for tablets** (e.g. a wall-mounted or kitchen iPad/Android tablet, portrait and landscape). It **must also work well on phones**. Desktop browsers must work but are not the design target. When trade-offs conflict, tablet wins.
- The dashboard shows **this week** and **next week**, Monday to Sunday, by default. The `days_shown` setting (1–7) shows that many days starting today instead, taken from this week and, past Sunday, from next week. That week grid is for desktop browsers with the vertical desktop layout only. **Phones and tablets** (`body.is-mobile` / `body.is-tablet`) get the `.swipe-days` view instead: today plus the next 7 days (`SwipeDays()`), preceded by this week's days before today when `show_passed_days` is on (`DayCard.Passed`, `data-passed`; `app.js` removes them on phones, where up to 14 tabs would be too narrow). It opens on today (`DayCard.IsTodayTab`, the tab with `data-today`, which is always filled in the primary color so today stands out), in a horizontal scroll-snap track with day tabs, as many days side by side as fit (at most 5), regardless of `days_shown`. **Desktop browsers with the horizontal layout** (`body.is-desktop` + `.swipe-days.desktop-swipe`) get the swipe view too: about 240px a day by container query, as on phones (at most 5), capped at `days_shown` when it is set (`data-max-cols`, in `fitDays`), with `overflow-x: hidden` and no scroll snap so a mouse wheel, trackpad or drag never moves it; only the tabs and the `.swipe-arrow` buttons scroll it. The arrows sit at the two ends of the day bar (inside `.swipe-day-tabs`, so they never cover a day), are desktop only, and are disabled (greyed out) when there are no more days that way. On desktop the day header never wraps: the name and date wrap inside `.day-heading`, so the pencil and + stay on the name's row. The dashboard renders both; CSS shows one. Swipe-view cards use `IDPrefix: "swipe-"` so their ids and radio names don't clash with the grid's.
- A **template plan** (master blueprint of recurring tasks) feeds both weeks. **Ad-hoc** tasks (`adhoc: true`) are one-off tasks added on the dashboard ("Kun denne dag" / "Only this day"). The dashboard can also add a recurring task ("Hver <ugedag>" / "Every <weekday>"), which goes into the template and both weeks. The pencil in each day header turns on edit mode for that day, where a tap on a task edits or deletes it on that day only (never the template).

The project is intentionally simple ("vibecoded"): it favors fast iteration and plain standard-library code over abstractions, frameworks or layered architecture.

## Repository layout

```text
main.go                 # Everything server-side: types, translations, persistence, week logic, HTTP handlers, main()
main_test.go            # Unit, handler and template-rendering tests (package main)
templates/              # html/template pages, parsed from disk on every request
  dashboard.html        #   "/"          – week grid (desktop) + swipe view (phones and tablets), "daycard" sub-template
  settings.html         #   "/settings"  – settings form
  manage_templates.html #   "/templates" – master template editor
  footer.html           #   shared page footer partial (copyright, version linked to GitHub)
static/                 # Served as-is under /static/ (no build step)
  css/style.css         #   All styling (CSS variables, light/dark, responsive)
  fonts/                #   Bundled fallback emoji font (Noto Color Emoji) and its OFL license
  js/app.js             #   All client JS (device detection, swipe view, quick-add, edit mode, settings, template editor)
docs/                   # plan-json.md (plan.json schema) and screenshots/ used by README.md
Dockerfile              # Multi-stage build -> alpine (base images pinned by digest, Go in step with go.mod), runs as non-root user `ugeplanen`, port 9000; code stays root-owned, /app is root:ugeplanen 1775 so the app can add plan.json and backups but not change its own files
.github/workflows/      # ci.yml (gofmt, vet, race tests, cross-builds, docker build) / release.yml (on tags v*, a .sha256 per archive, sets :latest) / dev-image.yml (main after CI, :dev, :<last tag>-dev.<PR number>.<run number> and :sha-*) / vulncheck.yml (govulncheck on push, PRs and weekly) / cleanup-images.yml (weekly and by hand: deletes dev builds but the newest 10 and untagged versions, never :dev, :latest or release tags; by hand it is a dry run by default)
.agents/skills/         # Task playbooks for agents (see Skills below)
CLAUDE.md               # Pointer only: imports AGENTS.md
.claude/skills          # Pointer only: symlink to .agents/skills
plan.json               # Runtime database, created on first run, git-ignored
```

## Commands

Requires Go matching `go.mod` (currently `go 1.26.12`). Keep that line on a patched Go release: `vulncheck.yml` runs `govulncheck` on every change and weekly, and fails when the Go version in `go.mod` has a known vulnerability. There are no third-party Go modules and no frontend tooling.

```bash
go run .                       # start server on http://0.0.0.0:9000 (run from repo root: templates/ and static/ are read relative to CWD)
go build -o ugeplanen .        # build binary (ship it with templates/ and static/ next to it)
go vet ./...                   # CI runs this
go test -race ./...            # CI runs this (with -v)
gofmt -l .                     # must print nothing (CI fails otherwise)
docker build -t ugeplanen .    # container image
```

`PLAN_PATH=/some/dir/plan.json` overrides the database location. Tests point `planPath` at a temp dir in `TestMain`, so they never touch a real `plan.json`.

Before finishing a change, run `go vet ./...` and `go test -race ./...` and make sure both pass.

## Architecture notes

### State and persistence (`main.go`)

- Global state: `currentState AppState` guarded by `stateMu sync.RWMutex`.
- `AppState` = `Settings`, `WeekPlan`, `NextWeekPlan`, `TemplatePlan`, `LastWeekNum`, `LastWeekYear`.
- `WeekPlan` has seven fixed `Day` fields (`Monday`…`Sunday`). Days are addressed by lowercase keys (`"monday"`…). `WeekPlan.Days()` gives ordered iteration; handlers map a key to a `*Day` with a `switch`.
- `loadPlan()` reads the file, or creates and saves defaults if it is missing/empty, then **repairs/migrates** older data (empty strings, missing day names, missing `next_week_plan`, task times not stored as `HH:MM` via `normalizeStoredTimes`).
- `savePlanAtomic()` marshals under `RLock`, writes a temp file in `planPath`'s directory and `os.Rename`s it over `planPath`; if the temp file can't be created or the rename fails (e.g. `device or resource busy` from a Docker single-file bind mount) it falls back to truncate-and-write (`writePlanDirect`) and, via `switchToInPlace`, sets `writeInPlace` so later saves go straight to the in-place write and the reason is logged once. Keep this fallback. Don't add fsync to saves: it made each save take seconds on a real host; `requestSync` hands the flush to the background `syncLoop` instead. After each save `dailyBackup` writes `plan.json.backup-<date>` once a day (newest 7 kept; turned off, logged once, if the folder isn't writable), and `loadPlan` restores the newest valid backup when `plan.json` is empty or unreadable, setting `restoredFrom` so the dashboard shows a restore notice (likely causes, GitHub issue link) until someone closes it (`POST /dismiss-restore-notice`). `saveMu` serializes whole saves (marshal through write): without it, two overlapping in-place writes of different lengths left the longer one's tail after the shorter one (`invalid character '}' after top-level value`). On load, `trimTrailingData` recovers such a file by keeping its first JSON object, backs up the damaged file best-effort as `plan.json.corrupt-<time>` and rewrites it; any other unparseable file still stops startup untouched.
- Locking pattern used everywhere: `stateMu.Lock()` → mutate → `stateMu.Unlock()` → `savePlanAtomic()`. `savePlanAtomic` takes `RLock` itself, so **never call it while holding `stateMu`** (it will deadlock).

### Week logic

- `checkWeekTransition()` runs at startup and on each dashboard render. It compares the ISO year and week (`LastWeekYear`/`LastWeekNum`, the year filled in for older files) with `now()` (a swappable `time.Now` for tests), counts the weeks between their Mondays (`weeksBetween`), and calls `startNewWeek(gap == 1)` (below) when they differ. It then runs `pruneAdHoc()` on both weeks, and saves only if something changed.
- **Ad-hoc tasks belong to one date.** `addQuickTask` sets `Task.Date` (`YYYY-MM-DD`) on each ad-hoc task. `pruneAdHoc(plan, monday)` drops any ad-hoc task whose date isn't its day in that week. An undated (older) ad-hoc task is dated from the creation time in its ID (`taskCreated`: `task_<day>_<unixnano>_<i>` or the older `task_<unixnano>`) and dropped if it was made before the week before, or after, its week; an ID without a time keeps it.
- Task IDs are generated strings (`task_<day>_<unixnano>_<i>`). Tasks within a day are kept sorted by time with `sortTasks()` (empty time first).
- Each week copy of a template task has `template_id` pointing at its template task (`templateCopy()`). `loadPlan()` links copies in older files by same day + title + time + color (`linkTemplateCopies()`). `/api/save-template` runs `ensureTemplateIDs()` (unique IDs, never done) and then `applyTemplateChange(week, oldTpl, newTpl)` on both weeks: new template tasks are added, changed ones update their copy's title/time/color and keep `done`, removed ones are dropped, and unchanged ones leave the copy (and any dashboard edit or delete) alone. Ad-hoc tasks are always kept.
- New weeks go through `startNewWeek(oneWeekLater)`: one week later next week moves forward with its ad-hoc tasks and edits, but every task's `done` is cleared (a done mark never carries into a new week); more than a week later both weeks are fresh template copies. Next week is always a fresh template copy without ad-hoc tasks.
- `resetWeekPlanKeepAdHoc()` rebuilds a week from the template with fresh IDs and `done=false` while keeping ad-hoc tasks. It backs `/reset-week` only.
- Dashboard writes go through two helpers that take `stateMu` themselves: `addQuickTask()` (ad-hoc on one week, or recurring on template + both weeks, with the week copies linked to the template task) and `editTask()` (edit or delete one task in one week). Times go through `normalizeTime()` (empty or `HH:MM`, mirrored by `normalizeTime` in `app.js`) and colors through `normalizeColor()` (`taskColors`: `default`, `red`, `green`, `blue`, `yellow`, `purple`).

### HTTP surface

| Route | Method | Purpose |
|---|---|---|
| `/` | GET | Dashboard (also triggers week transition) |
| `/settings` | GET | Settings page |
| `/templates` | GET | Template editor page |
| `/static/…` | GET | Static assets |
| `/api/toggle-task` | POST JSON | `{day, task_id, done, week_target}` |
| `/api/add-task` | POST JSON | `{day, time, title, color, week_target, recurring}` → ad-hoc task on that day, or with `recurring: true` a template task on that weekday in the template and both weeks. `time` must be empty or a real time; it is saved as `HH:MM` (`normalizeTime`). An unknown `color` is saved as `default` |
| `/api/delete-task` | POST JSON | `{day, task_id, week_target}` → delete one task on that day (ad-hoc or template copy, never the template) |
| `/api/update-task` | POST JSON | `{day, task_id, week_target, title, time, color}` → edit one task on that day only (never the template) |
| `/api/save` | POST JSON | replace the whole `Settings` object |
| `/api/today` | GET | `{date}`: the server's `YYYY-MM-DD`. The dashboard (`body[data-today-key]`) polls it every minute and on `visibilitychange`, and reloads when the date changes (not while an input has focus) |
| `/api/get-template` | GET | template `WeekPlan` as JSON |
| `/api/save-template` | POST JSON | replace template, carry the changes into both weeks (`applyTemplateChange`). Every task time must be empty or a real time and is saved as `HH:MM` (`normalizeTemplateTimes`); otherwise 400 and nothing is saved |
| `/reset-week` | POST form | reset current week from template (keeps ad-hoc), redirect `/`. The settings page's "Nulstil denne uge" button posts here after a `confirm()` |
| `/set-language` | POST form | `lang=da|en`, redirect to the Referer's path |

`week_target` is `"current"` (default) or `"next"`. All routes are wrapped by `loggingMiddleware`, then `securityMiddleware`, which keeps other websites out (there is no login, so a page open in a browser at home could otherwise change or read the plan):

- `hostAllowed` answers only an IP address, `localhost`, a name without dots, a home-network name (`localHostSuffixes`: `.local`, `.lan`, `.home`, `.home.arpa`, `.internal`, `.localhost`) or a name in `ALLOWED_HOSTS` (comma-separated, `*` for any); anything else gets 421. This stops DNS rebinding.
- The standard library's `http.NewCrossOriginProtection()` refuses cross-site POSTs (403), using `Sec-Fetch-Site` and `Origin`. Requests without either header (curl, scripts) pass.
- A POST to `/api/` must have `Content-Type: application/json` (415). `app.js` sends it on every call; a new `fetch` must too.
- State changes must be POST: a GET is never checked for its origin. `/set-language` is POST-only for this reason, and redirects only to the Referer's path (`localRedirect`).
- Every request body is capped at `maxBodyBytes` (1 MiB), and every response gets `setSecurityHeaders`: a strict `contentSecurityPolicy` (scripts, styles and images from Ugeplanen only, no framing), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: same-origin`. **The CSP blocks inline `<script>`, `<style>`, `style="…"` and `on…=` attributes in templates** (`TestNoInlineStylesOrScripts`): put styles in `style.css` and scripts in `app.js`. Setting `element.style` from `app.js` is fine.
- Task titles are at most `maxTitleLen` (200) characters (`titleTooLong`; the title fields carry the same `maxlength`), day names `maxDayNameLen`, and a day holds at most `maxTasksPerDay` (100) tasks (`addQuickTask`, `checkTemplateLimits`). Over a limit gives 400.
- The server is built by `newServer` with read, write, idle and header timeouts. `/static/` doesn't list folders (`noDirListing`), and template errors are logged, not shown.

### Templates, translations and frontend

- Every page gets `TemplateData` from `getTemplateData()`: `.Language`, `.State`, `.Trans` (UI strings for the active language), `.Weeks`, `.CurrentDay`, `.CurrentWeekNum`, `.DayKeys`.
- Template funcs: `getDayName`, `getDayIndex`, `getDayDate`. `TemplateData` methods used by templates: `UpcomingDays` (the `days_shown` view), `SwipeDays` (today + 7), `DaysShownChoices`, `TaskColors`, and `Version`, `Year`, `RepoURL` for the footer; `WeekRenderData.Cards` gives a week's `DayCard`s.
- The dashboard renders every day through the `daycard` sub-template (`{{ define "daycard" }}` in `dashboard.html`), fed a `DayCard` (`Key`, `Day`, `WeekTarget`, `OffsetDays`, `IsToday`, `IDPrefix`, `Root`). Use it for any new day view rather than duplicating markup. `DayCard.EveryDay` fills the day name into translations like `add_task_every`; `DayOfMonth` feeds the swipe-view tabs.
- Every page ends with the shared footer (`{{ template "footer" . }}`, defined in `templates/footer.html`): copyright with the current year and `main.version`, shown with the GitHub icon as one link to the repository. Handlers and tests parse a page with `parsePage(name, funcMap)`, which adds `footer.html`; a new page must use it too.
- UI strings live in the `translations` map in `main.go` and are used as `{{ index .Trans "key" }}`. Strings JS needs are passed through `data-*` attributes (e.g. `data-success-msg`).
- `app.js` detects the device from the user agent, touch support and screen size: phones get `body.is-mobile`, tablets get `body.is-tablet` (never `is-mobile`), desktop gets `body.is-desktop` (neither of the others). Phones and tablets get the swipe view; desktop uses the desktop layout setting: the swipe view when horizontal, the week grid as a list when vertical. Tablets and phones automatically get larger tap targets (the former touch-friendly mode, now always on there), and desktop gets the same sizes (`.is-desktop` sits beside `.is-tablet` in those CSS rules), except the day header's pencil and + (`.btn-toggle-edit`, `.btn-toggle-quick-add`), which stay 36px for the mouse so desktop looks like the tablet. Tapping anywhere on a task row toggles it on every device (there is no setting for either). The row's click handler does the toggle for the checkbox's label too and calls `preventDefault()`, so the hidden checkbox never takes focus (a focused control gets scrolled into view); buttons, links and inputs inside the row are left alone, and a click on the checkbox itself (Space with keyboard focus) toggles natively. A click only counts as a tap (`wasTap`) when the pointer moved at most `TAP_SLOP` (10px) and nothing scrolled since it went down, so a scroll that starts on a task never ticks it; edit mode uses the same check. `fitHeader` and `fitDays` rerun only when the window *width* changes (`onWidthChange`), because phone and tablet browsers fire `resize` mid-scroll as their toolbars slide.
- **Swipe view** (phones and tablets, `body.is-mobile` / `body.is-tablet`): CSS hides the week sections and shows `#week-swipe`: a row of `.swipe-day-tab` buttons ("I dag"/"Today", then short day name + day of month) above `.swipe-day-track`, a horizontal CSS scroll-snap track. How many days sit side by side comes from container queries on `.swipe-days` setting `--swipe-cols`: a day needs about 180px on a tablet and 240px on a phone, at most 5 (iPad landscape 5, iPad portrait 4, Galaxy Tab S4 portrait 3, phones in portrait 1). `app.js` (`fitDays`) then measures every task title in all 8 cards: while one runs past 4 lines or has a word wider than its column, it takes one day off by setting `--swipe-cols` inline on the track (never below 1), and does it again on resize and once web fonts are in. `app.js` highlights the tabs of the days on screen, scrolls an off-screen day into view when its tab is tapped, and stores the first day shown in `sessionStorage` (`ugeplanen.swipeDay`) so a reload stays there; a fresh visit starts on today. `mobile_layout` is no longer used or shown (the settings page passes it through in a hidden input so old files round-trip).
- **Header status** (`header .header-status`, between the title and `.controls` on the dashboard): holds the motivational message and the completion circles. `fitHeader()` in `app.js` (on load, resize and each message change) adds `header.is-wrapped` when they don't fit at full size (a child of `.header-status` sticks out of it, the row or the title would be cut off, or the message would be under 9rem or clipped; the circles never shrink on the header row, so without the first check they ran over the title on phones); CSS then gives `.header-status` a full-width row of its own below the title and buttons, where the circles may shrink to 28px and scroll sideways.
- **Completion widgets** (`.completion-widgets` in `.header-status`): one circle per key in `Settings.CompletionWidgets` (`all` or a task color), 44px like the header's `.btn-icon` buttons (48px on tablets and phones) with the percentage inside, counting today's tasks (today in `WeekPlan`) via `TemplateData.CompletionWidgets()` / `dayCompletion()`. A color's circle is left out when that color has no tasks today; `all` always shows. A circle is an outline below 100% and filled (`.is-complete`) at 100%; its `title`/`aria-label` give the count and percentage. `WidgetsIncludeAdHoc` decides whether ad-hoc tasks count (defaults to `true`; `loadPlan()` sets it when the key is missing). Each circle carries `data-done`/`data-total`, and `app.js` moves them on a toggle of today's task (the container's `data-today`), using the task row's `data-color` and `data-adhoc`, so no reload is needed.
- **Motivational messages** (`header .motivation`, first in `.header-status`): shown when `Settings.MotivationEnabled`. `motivationMessages()` gives the pool: the user's `MotivationMessages`, plus `builtinMotivation[lang]` (40+ per language; the `da` and `en` lists are written separately and need not match) unless `MotivationMode` is `own`. `TemplateData.Motivation()` picks the first message at random and passes the pool as JSON in `data-messages`; `app.js` cycles to the next one every 15 minutes (`MOTIVATION_EVERY`) through a shuffled queue, so every message shows once before any repeats; it checks the time every 30 seconds and on `visibilitychange`, so a sleeping tablet or throttled tab catches up.
- **Quick-add form**: kind radios (only this day / every weekday, which also swaps the textarea placeholder), title, color swatches and an optional time. Apple devices (iPhone, iPad, Mac by user agent) get a native `<input type="time">`; others get a text field checked on blur. A red × clears the time; Cancel or Escape closes the form. After a successful add the page reloads.
- **Template editor times**: each row's time is the same `.quick-add-time-field` as the dashboard forms (native picker on Apple devices, typed field checked on blur elsewhere, red × to clear), set up by `setupTimeField()` in `app.js`; rows added or copied later are set up in `bindRowEvents`. Times are checked again before a copy or a save, which shows the field's `invalid_time` toast and stops. A saved time that isn't a real time keeps the typed field on Apple devices too, so it shows as invalid instead of vanishing.
- **Edit mode**: `.btn-toggle-edit` toggles `.is-editing` on one `.day-card`; tapping a task then opens an inline editor that posts to `/api/update-task` or `/api/delete-task`. Task `<li>`s carry `data-title`, `data-time`, `data-color` for this. Edit mode is the only way to delete a task on the dashboard; tasks have no delete button of their own.
- **Theme** (`Settings.Theme`: `auto`, `light` or `dark`, `normalizeTheme`): every page puts it on `<html data-theme="…">`. In `style.css` the dark variables are in two identical blocks, one under `@media (prefers-color-scheme: dark)` for `:root:not([data-theme="light"])` and one for `:root[data-theme="dark"]`; any light- or dark-only rule needs both forms the same way (see `.swipe-day-tab.is-active`). `color-scheme` follows, so native controls match. The settings page previews a new choice by setting `data-theme` before saving.
- **Emoji**: `--font` starts with the `@font-face` "Ugeplanen Emoji" at the top of `style.css`, which maps only emoji code points (`unicode-range`) to the device's own color emoji font via `local()`, so symbols like ☀ ❤ ✂ show as color emoji on desktop as they do on phones. Digits, `#`, `*`, ©, ® and ™ must stay out of that range (`TestEmojiFontFace`). Next comes "Ugeplanen Emoji Fallback", the bundled Noto Color Emoji (`static/fonts/noto-color-emoji.woff2`, COLRv1, OFL-1.1, from `@fontsource/noto-color-emoji`), for emoji newer than the device's own font (e.g. 🫖 on Windows 10); browsers fetch it only when an emoji isn't in the faces before it. Update it when new emoji come out.
- A `<form data-confirm="…">` asks `confirm()` with that text before it submits (used by the reset-week button).
- Per-device UI state lives in the browser only: `localStorage` `ugeplanen.nextWeekOpen` (next week folded or open) and `sessionStorage` `ugeplanen.swipeDay`.
- `style.css` and `app.js` are linked with a `?v=N` cache-buster in each template. Bump it in all templates when you change either file, so tablets don't keep a stale copy.

## Rules and conventions

1. **Standard library only.** Do not add Go modules, web frameworks, ORMs or databases. Do not add npm, bundlers, TypeScript, CSS frameworks (Tailwind etc.) or JS libraries. Plain HTML, plain CSS, plain JS.
2. **Keep `plan.json` backward compatible.** Any schema change must load old files correctly. Put repair/migration logic in `loadPlan()` and add a test (see `TestSettingsMigration`, `TestLoadEmptyPlan`). Remember that a missing JSON bool decodes as `false`, so a new setting that should default to `true` needs explicit migration handling.
3. **Every user-visible string needs both `da` and `en` entries** in `translations`. English is the default language for a new plan; a saved choice is kept. User-entered content (task titles/times) is shown as entered. Rely on `html/template` auto-escaping and never wrap user data in `template.HTML`.
4. **Persistence:** always go through `savePlanAtomic()` and follow the locking pattern above. Do not remove the bind-mount fallback.
5. **Logging:** all traffic goes through `loggingMiddleware`. Keep the log format, with latency as `%.3fms`. Log through `logDebug`/`logInfo`/`logWarn`/`logError`, never `log.Printf` directly, so `LOG_LEVEL` (`debug`, `info` default, `warn`, `error`, read in `main()` by `parseLogLevel`) filters it: requests and startup are info, warnings and notes about `plan.json` are warn, failures are error, and details of what a change did (with user data, prefixed `Debug:`) are debug. A new state-changing action should log a debug line saying what it changed. The motivational message rotates in the browser, so only the first one (picked in `Motivation()`) is logged.
6. **Networking:** the server listens on `0.0.0.0:9000` for LAN use. Do not add public-internet features (auth, TLS, remote APIs) unless explicitly asked. Document anything network-facing as LAN-only.
7. **Tablet first, phone-friendly:** design and check UI on tablets first (portrait and landscape, touch input), then make sure it works well on phones, then check desktop. On tablets and phones (`body.is-tablet` / `body.is-mobile`) the CSS enlarges buttons, inputs and task rows so tap targets are at least 40px; keep new controls at that size there, and no page may scroll horizontally. On every device the header keeps the page title on the left and small `.controls` (icon buttons or a Back button) in one row on the right; save buttons live in a sticky `.action-bar` at the bottom of edit pages. Check new UI under `is-tablet` and `is-mobile`, in both light and dark mode (the `ui-check` skill does all of this).
8. **Docker docs:** when documenting single-file bind mounts, say that `plan.json` must exist on the host first (`touch plan.json`) and be writable by the container's non-root user (`chmod 666 plan.json` or `-u $(id -u):$(id -g)`). The README recommends the `PLAN_PATH` + folder mount (atomic saves) and keeps the single-file mount as a supported alternative; keep both documented.
9. **Tests:** add or update tests in `main_test.go` for behavior changes, especially persistence, migration, week transitions and template output. Template tests render the real files in `templates/`.
10. **Docs:** keep `README.md` (a short intro for self-hosters: features, screenshots, run instructions, configuration) and `docs/plan-json.md` (the `plan.json` schema) in sync with behavior changes, and update this file when architecture or conventions change. Keep the README short and plain; put long reference detail under `docs/`. Retake the screenshots in `docs/screenshots/` when the look changes a lot.
11. **Known issues:** track bugs and planned improvements in the **Known issues / TODO** list in `README.md`. Add an entry when you find a problem you are not fixing in the current change. Remove the entry in the same change that fixes it.
12. **No AI attribution.** Never attribute commits, pull requests, issues, comments, code or docs to an AI, LLM, coding assistant or its vendor. No `Co-Authored-By` or similar trailers, no "Generated with" footers, no session links, no model or tool names. See `.agents/skills/no-ai-attribution`.
13. **Style:** run `gofmt`. Match existing patterns (closures registered in `main()`, explicit per-day `switch`) rather than refactoring broadly as a side effect of a feature change.

## Known quirks

- Templates and static files are read from the working directory at request time. Run the binary from the directory that contains `templates/` and `static/`.

## Releases

Pushing a tag `v*` runs `release.yml`: the gofmt check, vet and tests (same as CI), then cross-compiled archives (linux amd64/arm64/armv7, windows amd64, darwin arm64) attached to a GitHub release, and a multi-arch image pushed to `ghcr.io/baqqer/ugeplanen`. Tags containing `-` (pre-releases) do not update `latest`. The tag is stamped into `main.version` (binaries via `-ldflags -X`, the image via the `VERSION` build arg), logged at startup and shown in the page footer; `:dev` images report `<last release tag>-dev.<PR number>.<run number>` (e.g. `v0.0.4-dev.33.57`: PR #33, dev build 57; PR number 0 for a push to main without a merged PR; set in `dev-image.yml`) and local builds report `dev`. Do not create tags or releases unless asked.

## Skills

Task playbooks in `.agents/skills/`:

- `add-setting`: add a new user setting end to end (struct, defaults, migration, settings page, JS payload, translations, tests).
- `add-api-endpoint`: add a JSON API route that follows the locking, persistence and validation conventions.
- `add-ui-text`: add or change user-visible text with Danish and English translations.
- `no-ai-attribution`: keep commits, PRs, comments and docs free of AI/LLM attribution.
- `ui-check`: screenshot every page on tablets (primary), phone and desktop, in both languages, light/dark and with the dashboard widgets on, and click through the main actions in a headless browser. Use after UI changes.
- `verify-change`: the checks to run before calling a change done.
