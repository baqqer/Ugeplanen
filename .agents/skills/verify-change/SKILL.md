---
name: verify-change
description: Checks to run before calling any Ugeplanen change done. Covers formatting, vet, race tests, a manual server smoke test and docs sync.
---

# Verify a change

Run from the repository root.

1. **Format**: `gofmt -l .` should list none of the files you changed. Fix with `gofmt -w <file>`.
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
   All pages should return `200`. For visual changes, check both languages, a narrow mobile viewport (`body.is-mobile`), touch-friendly mode, and light/dark color schemes.
5. **Compatibility**: if `Settings`, `Task`, `Day`, `WeekPlan` or `AppState` changed, confirm that an older `plan.json` without the new fields still loads with sensible values.
6. **Docker** (only if `Dockerfile`, file paths or persistence changed): `docker build -t ugeplanen .`
7. **Attribution**: commit messages and PR text contain no AI or LLM attribution (see `no-ai-attribution`).
8. **Docs**: update `README.md` (features, schema) and `AGENTS.md` (routes, conventions) if behavior changed.
