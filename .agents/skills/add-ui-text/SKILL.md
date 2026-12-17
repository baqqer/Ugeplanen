---
name: add-ui-text
description: Add or change user-visible text in Ugeplanen with Danish and English translations, in templates or JavaScript. Use whenever a label, button, message or heading is added or reworded.
---

# Add UI text

All interface text is translated. English (`en`) is the default for a new plan and Danish (`da`) is required too; both must read naturally.

## Steps

1. Add a snake_case key to **both** `translations["da"]` and `translations["en"]` in `main.go`. Keep the key sets identical.
2. In a template, use `{{ index .Trans "your_key" }}`. A missing key renders as an empty string, with no error.
3. For text needed by `static/js/app.js` (toasts, confirms), put it on an element as a `data-*` attribute in the template (e.g. `data-success-msg="{{ index .Trans "saved" }}"`) and read it via `element.dataset`. Keep a short English fallback in JS.
4. Never translate or alter user-entered content (task titles and times). Show it as entered and let `html/template` escape it.
5. Day names come from `Day.DayNameDa` / `DayNameEn` via `getDayName`. Month abbreviations for Danish dates are in `daMonths`.
6. Make sure the text fits in both languages on a tablet (the primary target) and a phone. Danish words are often longer than English ones. Run `ui-check` and look at the tablet and phone screenshots.
7. Check both languages: switch with `/set-language?lang=en` and `/set-language?lang=da`.
8. Optional check that the key sets match:
   ```bash
   go test -run TestTemplates ./...
   ```
   and inspect the `translations` map by eye for keys present in only one language.
