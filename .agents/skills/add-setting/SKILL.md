---
name: add-setting
description: Add a new user-configurable setting to Ugeplanen end to end, covering the Settings struct, defaults, plan.json migration, the settings page, the JS save payload, translations and tests. Use when asked to add an option, toggle or preference.
---

# Add a setting

A setting touches the Go struct, the JSON file, the settings page, the client JS and the translations. If you miss one of them, the value is silently dropped or reset on save.

## Steps

1. **Struct** (`main.go`, `type Settings`): add the field with a snake_case JSON tag and a short comment listing the allowed values.
2. **Defaults** (`loadPlan()`, the default `AppState` literal): set the initial value for fresh installs.
3. **Migration** (`loadPlan()`, after `json.Unmarshal`): existing `plan.json` files will not have the key.
   - String: `if s == "" { s = "<default>" }`, like `Language` and `DesktopLayout`.
   - Bool that defaults to `false`: nothing to do.
   - Bool that defaults to `true`: a missing key decodes as `false`. Detect absence explicitly, e.g. unmarshal into a `map[string]json.RawMessage` or a struct with a `*bool` field, and set `true` only when the key is missing.
4. **Settings page** (`templates/settings.html`): add the control with id `settings-<kebab-name>`. Copy an existing checkbox/select block and pre-fill it from `.State.Settings.<Field>`.
5. **JS** (`static/js/app.js`, settings save handler near the `/api/save` fetch):
   - Add the element id to the dirty-tracking id list.
   - Read its value and add `<json_tag>: value` to `payload`. `/api/save` replaces the whole `Settings` object, so any field left out of the payload is reset.
6. **Translations** (`translations` in `main.go`): add the label and help text keys to both `da` and `en`.
7. **Apply it**: use the setting in templates (`.State.Settings.<Field>`), for example as a `<body>` class like `touch-friendly`, and style it in `static/css/style.css`. If it changes server logic (as `AutoResetWeek` does), apply it in Go. Ugeplanen is optimized for tablets and must work well on phones: the settings control and any layout it changes must be easy to use with touch on a tablet (at least 40px tap targets in touch-friendly mode). If the setting affects layout, add it to the settings varied in `ui-check`'s `runMatrix`.
8. **Tests** (`main_test.go`): extend `TestSettingsMigration`, or add a test that loads a `plan.json` *without* the new key and checks the default. Add a template render test if the setting changes markup.
9. **Docs**: add the key to the `settings` block of the Data Schema in `README.md`, and to Features if it is user-facing.
10. Run the `verify-change` skill.
