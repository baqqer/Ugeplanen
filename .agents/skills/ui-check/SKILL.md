---
name: ui-check
description: Check Ugeplanen UI changes in a real headless browser. Screenshots every page on tablets (the primary target), a phone and desktop, in both languages, in light and dark mode and with the optional dashboard widgets on, then clicks through the main actions and checks that plan.json was updated. Use after changing templates/, static/css/style.css, static/js/app.js or anything that affects rendered pages.
---

# UI check

**Ugeplanen is optimized for tablets and must work well on phones.** Judge every change on the tablet screenshots first, then the phone, then desktop.

Go template tests in `main_test.go` check the generated HTML. They can't see CSS layout or JavaScript behavior. This skill covers that by driving the real app in a headless browser.

## Requirements

- Go (to build the server).
- Node.js and the `playwright` package with Chromium, installed **on the machine, not in this repo**. Rule 1 in `AGENTS.md` keeps npm out of the project. If `require('playwright')` fails, install it globally (`npm i -g playwright && npx playwright install chromium`) or run with `NODE_PATH="$(npm root -g)"`.
- Port 9000 must be free: the port is hardcoded in `main.go`, and the script starts its own server.

## Run

From the repository root:

```bash
node .agents/skills/ui-check/ui-check.cjs            # full run: 216 screenshots + interactions
node .agents/skills/ui-check/ui-check.cjs --quick    # Danish, light, default mode only (15 screenshots)
node .agents/skills/ui-check/ui-check.cjs --out /some/dir --skip-interactions
```

The script:
- builds the server, starts it against a throwaway `PLAN_PATH`, and deletes it afterwards. Your real `plan.json` is never touched.
- seeds a template with a long title, a title that looks like HTML (`<b>escape-test</b>`), an empty day and an ad-hoc task.
- writes screenshots, `report.md`, `report.json` and `server.log` to the output folder (default: a new folder under the system temp dir). Nothing is written to the repo.
- exits with `0` if there are no issues, `1` if issues were found, and `2` if setup failed.

## What it checks automatically

For each page (`/`, `/settings`, `/templates`) × language (`da`, `en`) × device × color scheme (light, dark) × mode (default, `widgets`: every completion widget and the motivational message on, and `days3`: the dashboard set to 3 days from today). Devices, in priority order:

| Name | Device | Size |
|---|---|---|
| `tablet-landscape` | iPad (gen 7) | 1080×810 |
| `tablet-portrait` | iPad (gen 7) | 810×1080 |
| `android-tablet` | Galaxy Tab S4 | 712×1138 |
| `ipados-desktop-ua` | iPad (gen 7) with the iPadOS desktop user agent | 1080×810 |
| `phone` | iPhone 13 | 390×664 |
| `desktop` | plain browser | 1366×900 |

Checks:

- the page returns 200, with no console errors, uncaught JS errors, failed requests or 4xx/5xx responses
- `<html lang>` matches the selected language
- on phones: `body.is-mobile` is set and the header `.controls` stay in one row next to the title (`flex-direction: row`)
- on tablets and phones: no tap target (buttons, links, inputs, selects, checkbox labels) is smaller than 40px
- on tablets: `body.is-tablet` is set, `body.is-mobile` is not, and the header `.controls` stay in a row; on desktop neither class is set
- the report's **Notes** section records which device class each device got
- no horizontal scrolling; if there is any, the element that sticks out is named
- the dashboard shows task titles literally (HTML escaping works)

Interactions on the week grid, which only desktop browsers show and only with the vertical desktop layout (the script switches to it; phones, tablets and the horizontal desktop layout get the swipe view, checked after), run in desktop Safari, each verified against `plan.json`:
- tick a task's checkbox
- open the quick-add form and close it with Cancel and Escape (nothing is saved)
- quick-add a recurring task ("Hver tirsdag") and check it lands in the template and both weeks
- with the day's edit button: edit that task on next week's Tuesday (tapping doesn't tick it; the template and this week stay the same), then delete it
- with an Apple user agent, the time field is the native time picker, shows the "Tid (valgfri)" hint, and the red cross clears a set time
- quick-add an ad-hoc task in red (checks the color is saved and shown), then delete it (the confirm dialog is accepted)
- tap a task row (not its checkbox) to toggle it
- change a setting on `/settings` and save; other settings must stay unchanged
- save the template editor without changes; the template contents must be unchanged
- in the template editor, change a task's color with the swatches and add a row with its own color; both are saved

Then, in desktop Chrome: a typed time is checked (`25:00` is refused and nothing is saved, `730` is saved as `07:30`). Then the swipe view: with short titles, an iPad in landscape shows 5 days side by side, an iPad in portrait 4, an Android tablet 3 and an iPhone 1, out of 8 in all; with the seed's long titles back, fewer days are shown and no title runs past 4 lines (the counts are printed); with that many tabs highlighted, and tapping the last tab brings its day into view; on the iPad a task is ticked off in the swipe view; on an iPhone a task is edited there; on a 1366px desktop with the horizontal layout the swipe view shows 3 to 5 days, the arrow buttons sit in the day bar (not over the days), no day header puts its buttons below the name, the mouse wheel doesn't move it, and the arrow buttons go to the last day and back (greyed out at each end).

## What you still have to look at

The script can't judge appearance. **Open the screenshots for the pages your change touched, tablet screenshots first**, and check:
- text is readable, with enough contrast in dark mode and nothing cut off or overlapping
- inputs are wide enough to read on phones
- all visible text is in the page's language (hardcoded English or Danish strings aren't detected automatically)
- touch targets look large enough on tablets and phones
- on tablets: the layout uses the space well in both orientations (e.g. the week reads as a week, not a phone layout stretched out)
- completing a task looks clear and rewarding: Ugeplanen is a day scheduler for small tasks, not a calendar
- the change looks the way it was intended to

## Known issues

Anything found and not fixed in the current change goes into the **Known Issues / TODO** list in `README.md`. Remove the entry when it's fixed. Existing entries are expected to keep showing up in the report until they're fixed.

## Extending

When you add a page, a setting that changes the layout, or a new user action, add it to `runMatrix` (pages and settings) or `runInteractions` (actions) in `ui-check.cjs`. Interactions should click what a user clicks: task and settings checkboxes are visually hidden, so click their `.checkmark` or `label` instead.
