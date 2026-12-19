# plan.json

Ugeplanen keeps everything in one file, `plan.json` (in the working directory, or at `PLAN_PATH`). You never have to edit it by hand. This is what it looks like:

```json
{
  "settings": {
    "language": "en",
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
* The app saves a task `title` of at most 200 characters and at most 100 tasks a day. Older files with more still load as they are.
* `time` is empty or `HH:MM`. `color` is one of `default` (no color), `red`, `green`, `blue`, `yellow` or `purple`. `adhoc: true` marks a one-off task added on the dashboard, and `date` (`YYYY-MM-DD`) is the one day it belongs to; it is dropped from any other week. One-off tasks saved before `date` existed are dated on load from the time in their ID, and dropped if that shows they are from an older week. `template_id` links a week's copy of a template task to the template task it came from (added automatically to older files on load). Times that older versions saved as typed (e.g. `0645`) are turned into `HH:MM` on load.
* `days_shown` is `0` for this week and next week, or `1` to `7` for that many days starting today.
* `completion_widgets` lists the completion widgets shown on the dashboard: `all` and/or any task color, shown in the order `all`, `default`, `red`, `green`, `blue`, `yellow`, `purple`. Empty (or missing) shows none. `widgets_include_adhoc` decides whether one-off tasks count; a missing key means `true`.
* `motivation_enabled` shows motivational messages in the dashboard header. `motivation_mode` is `mix` (own plus built-in messages) or `own` (only own; nothing is shown if there are none). `motivation_messages` holds the user's own messages (trimmed, no duplicates, at most 200 of up to 140 characters).
* `last_week_num` and `last_week_year` are the ISO week and year of `week_plan`, used to detect a new week. A file without `last_week_year` gets it on load (last year if `last_week_num` is past the current week).
* Older files are repaired on load: missing day names, a missing `next_week_plan` and other gaps are filled in.
