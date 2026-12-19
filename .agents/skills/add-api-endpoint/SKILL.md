---
name: add-api-endpoint
description: Add or change a JSON API route in Ugeplanen (main.go) following the project's method checks, request decoding, locking, atomic persistence and response conventions. Use when the frontend needs a new server operation.
---

# Add an API endpoint

Routes are registered as closures inside `main()` using `http.HandleFunc`. Do not introduce a router library.

## Template

```go
// API: <what it does>
http.HandleFunc("/api/<kebab-name>", func(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Day        string `json:"day"`
		WeekTarget string `json:"week_target"` // "current" or "next"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	// validate input here, before taking the lock

	stateMu.Lock()
	plan := &currentState.WeekPlan
	if req.WeekTarget == "next" {
		plan = &currentState.NextWeekPlan
	}
	// resolve day key -> *Day with a switch, as /api/add-task does
	// on any validation failure while locked: stateMu.Unlock() before http.Error and return
	// mutate state
	stateMu.Unlock()

	if err := savePlanAtomic(); err != nil { // never while holding stateMu
		log.Printf("Error saving plan: %v", err)
		http.Error(w, "Failed to save to database", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "success"})
})
```

## Rules

- Release `stateMu` on **every** early return inside the locked section.
- `savePlanAtomic()` takes `RLock` itself, so calling it while holding `Lock` deadlocks.
- Read-only endpoints use `stateMu.RLock()` and copy the data out before encoding.
- If the template plan changes, re-sync the weeks with `resetWeekPlanToTemplate()` / `resetNextWeekPlanToTemplate()` (this keeps ad-hoc tasks).
- New tasks need a unique ID (`fmt.Sprintf("task_%d", time.Now().UnixNano())`) and the day must be re-sorted with `sortTasks`.
- Client side: call it with `fetch` in `static/js/app.js` with `headers: { 'Content-Type': 'application/json' }` (`securityMiddleware` refuses any other body type on `/api/` with 415), check `response.ok`, and show feedback with `showToast`. User-facing messages come from translations via `data-*` attributes. State-changing routes must be POST: `securityMiddleware` only checks POSTs for a cross-site origin.
- Add the route to the HTTP table in `AGENTS.md`.
- Add a handler test in `main_test.go` using `httptest`. Tests use a temp `planPath` set up by `TestMain`.
- Run the `verify-change` skill.
