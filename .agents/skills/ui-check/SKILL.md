---
name: ui-check
description: Check Ugeplanen UI changes in a real headless browser. Screenshots every page in both languages, on desktop and phone, in light and dark mode and in touch mode, then clicks through the main actions and checks that plan.json was updated. Use after changing templates/, static/css/style.css, static/js/app.js or anything that affects rendered pages.
---

# UI check

Go template tests in `main_test.go` check the generated HTML. They can't see CSS layout or JavaScript behavior. This skill covers that by driving the real app in a headless browser.

## Requirements

- Go (to build the server).
- Node.js and the `playwright` package with Chromium, installed **on the machine, not in this repo**. Rule 1 in `AGENTS.md` keeps npm out of the project. If `require('playwright')` fails, install it globally (`npm i -g playwright && npx playwright install chromium`) or run with `NODE_PATH="$(npm root -g)"`.
- Port 9000 must be free: the port is hardcoded in `main.go`, and the script starts its own server.

## Run

From the repository root:

```bash
node .agents/skills/ui-check/ui-check.cjs            # full run: 48 screenshots + interactions
node .agents/skills/ui-check/ui-check.cjs --quick    # Danish, light, default mode only (6 screenshots)
node .agents/skills/ui-check/ui-check.cjs --out /some/dir --skip-interactions
```

The script:
- builds the server, starts it against a throwaway `PLAN_PATH`, and deletes it afterwards. Your real `plan.json` is never touched.
- seeds a template with a long title, a title that looks like HTML (`<b>escape-test</b>`), an empty day and an ad-hoc task.
- writes screenshots, `report.md`, `report.json` and `server.log` to the output folder (default: a new folder under the system temp dir). Nothing is written to the repo.
- exits with `0` if there are no issues, `1` if issues were found, and `2` if setup failed.

## What it checks automatically

For each page (`/`, `/settings`, `/templates`) × language (`da`, `en`) × viewport (desktop 1366×900, iPhone 13) × color scheme (light, dark) × mode (default, touch-friendly with row tap):

- the page returns 200, with no console errors, uncaught JS errors, failed requests or 4xx/5xx responses
- `<html lang>` matches the selected language
- on phones: `body.is-mobile` is set and the header `.controls` stack vertically (`flex-direction: column`)
- no horizontal scrolling; if there is any, the element that sticks out is named
- the dashboard shows task titles literally (HTML escaping works)

Interactions on desktop, each verified against `plan.json`:
- tick a task's checkbox
- quick-add an ad-hoc task, then delete it (the confirm dialog is accepted)
- in touch mode, tap a task row to toggle it
- change a setting on `/settings` and save; other settings must stay unchanged
- save the template editor without changes; the template contents must be unchanged

## What you still have to look at

The script can't judge appearance. **Open the screenshots for the pages your change touched** and check:
- text is readable, with enough contrast in dark mode and nothing cut off or overlapping
- inputs are wide enough to read on phones
- all visible text is in the page's language (hardcoded English or Danish strings aren't detected automatically)
- touch targets look large enough in touch-friendly mode
- the change looks the way it was intended to

## Extending

When you add a page, a setting that changes the layout, or a new user action, add it to `runMatrix` (pages and settings) or `runInteractions` (actions) in `ui-check.cjs`. Interactions should click what a user clicks: task and settings checkboxes are visually hidden, so click their `.checkmark` or `label` instead.
