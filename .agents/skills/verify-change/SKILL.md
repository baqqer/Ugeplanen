---
name: verify-change
description: Checks to run before calling any Ugeplanen change done. Covers formatting, vet, race tests, a manual server smoke test and docs sync.
---

# Verify a change

Run from the repository root.

1. **Format**: `gofmt -l .` must print nothing (CI fails otherwise). Fix with `gofmt -w <file>`.
2. **Vet**: `go vet ./...`
3. **Test**: `go test -race ./...` (CI also uses `-v`). Add tests for new behavior.
4. **Smoke test** (for UI or handler changes), using a throwaway database so the real `plan.json` is untouched:
   ```bash
   PLAN_PATH="$(mktemp -d)/plan.json" go run . &
   curl -s -o /dev/null -w '%{http_code}\n' http://localhost:9000/
   curl -s -o /dev/null -w '%{http_code}\n' http://localhost:9000/settings
   curl -s -o /dev/null -w '%{http_code}\n' http://localhost:9000/templates
   curl -s http://localhost:9000/api/get-template | head -c 200; echo
   kill %1
   ```
   All pages should return `200`.
5. **UI** (for changes to `templates/`, `static/` or rendered output): run the `ui-check` skill and look at the screenshots for the pages you changed. Tablets are the primary target and phones must work well, so check tablet screenshots first, then phone, then desktop. New `ui-check` issues mean the change isn't done. Issues already in README's Known Issues list don't count.
6. **Compatibility**: if `Settings`, `Task`, `Day`, `WeekPlan` or `AppState` changed, confirm that an older `plan.json` without the new fields still loads with sensible values.
7. **Docker** (only if `Dockerfile`, file paths or persistence changed): `docker build -t ugeplanen .`
8. **Known issues**: add any problem you found but didn't fix to the Known Issues / TODO list in `README.md`. Remove entries your change fixed.
9. **Attribution**: commit messages and PR text contain no AI or LLM attribution (see `no-ai-attribution`).
10. **Docs**: update `README.md` (features), `docs/plan-json.md` (schema) and `AGENTS.md` (routes, conventions) if behavior changed.
