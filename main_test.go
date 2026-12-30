package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "ugeplanen_test_*")
	if err != nil {
		log.Fatalf("Failed to create temp dir for tests: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	oldPath := planPath
	planPath = filepath.Join(tmpDir, "test_plan.json")
	code := m.Run()
	planPath = oldPath
	os.Exit(code)
}

func TestDayGetName(t *testing.T) {
	day := Day{
		DayNameDa: "Mandag",
		DayNameEn: "Monday",
	}

	if name := day.GetName("da"); name != "Mandag" {
		t.Errorf("Expected Mandag, got %s", name)
	}

	if name := day.GetName("en"); name != "Monday" {
		t.Errorf("Expected Monday, got %s", name)
	}

	// Default fallback to Danish
	if name := day.GetName("fr"); name != "Mandag" {
		t.Errorf("Expected Mandag, got %s", name)
	}
}

func TestDayShortName(t *testing.T) {
	d := Day{DayNameDa: "Lørdag", DayNameEn: "Saturday"}
	if got := d.ShortName("da"); got != "Lør" {
		t.Errorf("ShortName(da) = %q, want %q", got, "Lør")
	}
	if got := d.ShortName("en"); got != "Sat" {
		t.Errorf("ShortName(en) = %q, want %q", got, "Sat")
	}
	if got := (Day{DayNameDa: "Ma"}).ShortName("da"); got != "Ma" {
		t.Errorf("ShortName of a short name = %q, want %q", got, "Ma")
	}
}

func TestWeekPlanDaysOrder(t *testing.T) {
	wp := WeekPlan{
		Monday:    Day{DayNameDa: "Mandag", DayNameEn: "Monday"},
		Tuesday:   Day{DayNameDa: "Tirsdag", DayNameEn: "Tuesday"},
		Wednesday: Day{DayNameDa: "Onsdag", DayNameEn: "Wednesday"},
		Thursday:  Day{DayNameDa: "Torsdag", DayNameEn: "Thursday"},
		Friday:    Day{DayNameDa: "Fredag", DayNameEn: "Friday"},
		Saturday:  Day{DayNameDa: "Lørdag", DayNameEn: "Saturday"},
		Sunday:    Day{DayNameDa: "Søndag", DayNameEn: "Sunday"},
	}

	days := wp.Days()
	if len(days) != 7 {
		t.Errorf("Expected 7 days, got %d", len(days))
	}

	expectedOrder := []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}
	for i, d := range days {
		if d.Key != expectedOrder[i] {
			t.Errorf("Expected day at index %d to be %s, got %s", i, expectedOrder[i], d.Key)
		}
	}
}

func TestTemplates(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName": func(day Day, lang string) string {
			return day.GetName(lang)
		},
		"getDayIndex": func(key string) int {
			return getDayIndex(key)
		},
		"getDayDate": func(key string, lang string, offsetDays int) string {
			return "Jun 29"
		},
	}

	testPlan := WeekPlan{
		Monday:    Day{DayNameDa: "Mandag", DayNameEn: "Monday", Tasks: []Task{{ID: "1", Title: "Breakfast"}}},
		Tuesday:   Day{DayNameDa: "Tirsdag", DayNameEn: "Tuesday", Tasks: []Task{}},
		Wednesday: Day{DayNameDa: "Onsdag", DayNameEn: "Wednesday", Tasks: []Task{}},
		Thursday:  Day{DayNameDa: "Torsdag", DayNameEn: "Thursday", Tasks: []Task{}},
		Friday:    Day{DayNameDa: "Fredag", DayNameEn: "Friday", Tasks: []Task{}},
		Saturday:  Day{DayNameDa: "Lørdag", DayNameEn: "Saturday", Tasks: []Task{}},
		Sunday:    Day{DayNameDa: "Søndag", DayNameEn: "Sunday", Tasks: []Task{}},
	}

	data := TemplateData{
		Language: "da",
		Trans:    translations["da"],
		State: AppState{
			Settings: Settings{Language: "da"},
			WeekPlan: testPlan,
		},
		Weeks: []WeekRenderData{
			{
				TargetKey:  "current",
				Title:      "Denne uge",
				Plan:       testPlan,
				IsCurrent:  true,
				WeekNum:    28,
				OffsetDays: 0,
			},
		},
	}

	// Test dashboard.html
	tmplDashboard, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}

	var buf bytes.Buffer
	if err := tmplDashboard.Execute(&buf, data); err != nil {
		t.Errorf("Failed to execute dashboard.html: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "Tirsdag") {
		t.Errorf("Expected dashboard HTML to contain 'Tirsdag'")
	}
	if !strings.Contains(out, "Søndag") {
		t.Errorf("Expected dashboard HTML to contain 'Søndag'")
	}

	// Test settings.html
	tmplSettings, err := parsePage("settings.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse settings.html: %v", err)
	}

	buf.Reset()
	if err := tmplSettings.Execute(&buf, data); err != nil {
		t.Errorf("Failed to execute settings.html: %v", err)
	}

	outSettings := buf.String()
	if !strings.Contains(outSettings, "Indstillinger") {
		t.Errorf("Expected settings HTML to contain 'Indstillinger'")
	}
	// Phones and tablets use the swipe view, so the old phone layout setting has no
	// control any more; its value is only passed through on save.
	if !strings.Contains(outSettings, `<input type="hidden" id="settings-mobile-layout" value="`) {
		t.Error("expected the phone layout value to be passed through in a hidden input")
	}
	if strings.Contains(outSettings, `<select id="settings-mobile-layout"`) {
		t.Error("expected no phone layout control on the settings page")
	}
	if strings.Contains(outSettings, "settings-auto-reset-week") {
		t.Error("expected no automatic weekly reset setting on the settings page")
	}
}

func TestTouchSettingsRemoved(t *testing.T) {
	// Tap-to-complete and the larger touch targets are always on, so the settings
	// page has no toggles for them and the dashboard needs no body classes.
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": func(key string) int { return 0 },
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "Jun 29" },
	}
	data := TemplateData{
		Language: "da",
		Trans:    translations["da"],
		State: AppState{
			Settings: Settings{Language: "da"},
			WeekPlan: WeekPlan{
				Monday: Day{DayNameDa: "Mandag", DayNameEn: "Monday", Tasks: []Task{{ID: "t1", Title: "Task 1"}}},
			},
		},
	}
	for _, page := range []string{"settings.html", "dashboard.html", "manage_templates.html"} {
		tmpl, err := parsePage(page, funcMap)
		if err != nil {
			t.Fatalf("Failed to parse %s: %v", page, err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			t.Fatalf("Failed to execute %s: %v", page, err)
		}
		html := buf.String()
		for _, gone := range []string{"settings-touch-friendly-mode", "settings-row-tap-toggle", "touch-friendly", "row-tap-toggle"} {
			if strings.Contains(html, gone) {
				t.Errorf("%s still contains %q", page, gone)
			}
		}
	}

	// Old plan.json files with the removed keys still load, and the keys are
	// dropped on the next save.
	var s Settings
	if err := json.Unmarshal([]byte(`{"language":"en","touch_friendly_mode":true,"row_tap_toggle":true}`), &s); err != nil {
		t.Fatalf("Failed to decode settings with removed keys: %v", err)
	}
	out, _ := json.Marshal(s)
	if strings.Contains(string(out), "touch_friendly_mode") || strings.Contains(string(out), "row_tap_toggle") {
		t.Errorf("removed keys are written back: %s", out)
	}

	// The row tap handler runs unconditionally, toggles taps on the checkbox's label
	// itself, and ignores clicks that ended a scroll.
	jsBytes, err := os.ReadFile("static/js/app.js")
	if err != nil {
		t.Fatalf("Failed to read static/js/app.js: %v", err)
	}
	js := string(jsBytes)
	if strings.Contains(js, "touch-friendly") || strings.Contains(js, "row-tap-toggle") {
		t.Error("static/js/app.js still checks for the removed touch body classes")
	}
	for _, want := range []string{"if (!checkbox || e.target === checkbox) return;", "if (!wasTap(e)) return;", "const TAP_SLOP = 10;", "onWidthChange(fitHeader);"} {
		if !strings.Contains(js, want) {
			t.Errorf("expected static/js/app.js to contain %q", want)
		}
	}

	// CSS: tablets and phones get the larger targets; task checkboxes stay visible.
	cssBytes, err := os.ReadFile("static/css/style.css")
	if err != nil {
		t.Fatalf("Failed to read static/css/style.css: %v", err)
	}
	css := string(cssBytes)
	if strings.Contains(css, ".touch-friendly") || strings.Contains(css, ".row-tap-toggle") {
		t.Error("static/css/style.css still styles the removed touch body classes")
	}
	if !strings.Contains(css, ".is-tablet .btn,\n.is-mobile .btn {") {
		t.Error("expected larger buttons on tablets and phones")
	}
}

func TestWeekNumberPlacement(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName": func(day Day, lang string) string {
			return day.GetName(lang)
		},
		"getDayIndex": func(key string) int {
			return 0
		},
		"getDayDate": func(key string, lang string, offsetDays int) string {
			return "Jun 29"
		},
	}

	tmplDash, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}

	// 1. With ShowWeekNumber = true
	dataWithWeekNum := TemplateData{
		Language:       "da",
		Trans:          translations["da"],
		CurrentWeekNum: 40,
		State: AppState{
			Settings: Settings{
				Language:       "da",
				ShowWeekNumber: true,
			},
		},
		Weeks: []WeekRenderData{
			{
				TargetKey: "current",
				Title:     "Denne uge",
				WeekNum:   40,
				Plan:      WeekPlan{},
			},
			{
				TargetKey: "next",
				Title:     "Næste uge",
				WeekNum:   41,
				Plan:      WeekPlan{},
			},
		},
	}

	var buf bytes.Buffer
	if err := tmplDash.Execute(&buf, dataWithWeekNum); err != nil {
		t.Fatalf("Failed to execute dashboard.html: %v", err)
	}
	htmlWith := buf.String()

	// Header h1 must NOT contain week number or week-number-header
	if strings.Contains(htmlWith, "week-number-header") {
		t.Error("Expected main header not to have week-number-header")
	}

	// Section headers should contain week-number-sub with "Uge 40" and "Uge 41"
	if !strings.Contains(htmlWith, "week-number-sub") {
		t.Error("Expected week-number-sub to appear on week section headers")
	}
	if !strings.Contains(htmlWith, "Uge 40") || !strings.Contains(htmlWith, "Uge 41") {
		t.Error("Expected week section headers to contain Uge 40 and Uge 41")
	}

	// 2. With ShowWeekNumber = false
	dataNoWeekNum := dataWithWeekNum
	dataNoWeekNum.State.Settings.ShowWeekNumber = false

	var bufNo bytes.Buffer
	if err := tmplDash.Execute(&bufNo, dataNoWeekNum); err != nil {
		t.Fatalf("Failed to execute dashboard.html: %v", err)
	}
	htmlNo := bufNo.String()

	if strings.Contains(htmlNo, "week-number-sub") {
		t.Error("Expected no week-number-sub when ShowWeekNumber is false")
	}
}

func TestWeekTransition(t *testing.T) {
	// Initialize a test state
	stateMu.Lock()
	currentState = AppState{
		Settings: Settings{
			Language: "da",
		},
		WeekPlan: WeekPlan{
			Monday: Day{
				DayNameDa: "Mandag",
				DayNameEn: "Monday",
				Tasks: []Task{
					{ID: "current_adhoc", Title: "Current Task", Done: true},
				},
			},
		},
		NextWeekPlan: WeekPlan{
			Monday: Day{
				DayNameDa: "Mandag",
				DayNameEn: "Monday",
				Tasks: []Task{
					{ID: "planned_task", Title: "Planned Task", Done: true},
				},
			},
		},
		TemplatePlan: WeekPlan{
			Monday: Day{
				DayNameDa: "Mandag",
				DayNameEn: "Monday",
				Tasks: []Task{
					{ID: "template_task", Title: "Template Task", Done: false},
				},
			},
		},
		LastWeekNum: 10, // Mock last week
	}
	stateMu.Unlock()

	// 1. If LastWeekNum is 0 (first load baseline), it shouldn't reset, but baseline LastWeekNum to current week.
	stateMu.Lock()
	currentState.LastWeekNum = 0
	stateMu.Unlock()

	_, currentWeek := time.Now().ISOWeek()
	checkWeekTransition()

	stateMu.RLock()
	if currentState.LastWeekNum != currentWeek {
		t.Errorf("Expected LastWeekNum to be updated to %d, got %d", currentWeek, currentState.LastWeekNum)
	}
	if len(currentState.WeekPlan.Monday.Tasks) != 1 || currentState.WeekPlan.Monday.Tasks[0].ID != "current_adhoc" {
		t.Error("Expected no reset when LastWeekNum is initialized from 0")
	}
	stateMu.RUnlock()

	// 2. One week later: NextWeekPlan shifts into WeekPlan
	stateMu.Lock()
	currentState.LastWeekNum = currentWeek - 1
	if currentState.LastWeekNum <= 0 {
		currentState.LastWeekNum = 52
	}
	// Set mock NextWeekPlan with planned tasks
	currentState.NextWeekPlan.Monday.Tasks = []Task{{ID: "planned_task_from_previous_week", Title: "Planned Task", Done: true}}
	// Set mock WeekPlan with active tasks that should be shifted out
	currentState.WeekPlan.Monday.Tasks = []Task{{ID: "expired_task", Title: "Expired Task", Done: true}}
	stateMu.Unlock()

	checkWeekTransition()

	stateMu.RLock()
	if currentState.LastWeekNum != currentWeek {
		t.Errorf("Expected LastWeekNum to update to %d, got %d", currentWeek, currentState.LastWeekNum)
	}
	if len(currentState.WeekPlan.Monday.Tasks) != 1 || currentState.WeekPlan.Monday.Tasks[0].ID != "planned_task_from_previous_week" {
		t.Errorf("Expected WeekPlan to shift from NextWeekPlan on a one-week transition, got length %d", len(currentState.WeekPlan.Monday.Tasks))
	} else if currentState.WeekPlan.Monday.Tasks[0].Done {
		t.Error("Expected the shifted task to start the new week as not done")
	}
	if len(currentState.NextWeekPlan.Monday.Tasks) != 1 || currentState.NextWeekPlan.Monday.Tasks[0].Title != "Template Task" {
		t.Error("Expected NextWeekPlan to be populated with fresh template tasks after shifting")
	}
	stateMu.RUnlock()
}

func TestLoggingMiddleware(t *testing.T) {
	// Create a dummy handler
	dummy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		w.Write([]byte("Short, stout"))
	})

	// Wrap with our logging middleware
	loggedHandler := loggingMiddleware(dummy)

	// Create test request
	req := httptest.NewRequest("GET", "/test-log-endpoint", nil)
	rec := httptest.NewRecorder()

	// Capture log output
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr) // restore original

	// Serve request
	loggedHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTeapot {
		t.Errorf("Expected status %d, got %d", http.StatusTeapot, rec.Code)
	}

	logStr := buf.String()
	if !strings.Contains(logStr, "GET") {
		t.Error("Expected log to contain HTTP method GET")
	}
	if !strings.Contains(logStr, "/test-log-endpoint") {
		t.Error("Expected log to contain RequestURI /test-log-endpoint")
	}
	if !strings.Contains(logStr, "418 I'm a teapot") {
		t.Error("Expected log to contain status code and text '418 I'm a teapot'")
	}
	if !strings.Contains(logStr, "ms)") {
		t.Error("Expected log to contain duration formatted strictly in milliseconds with 'ms)' suffix")
	}
}

// TestLanguageDefault checks that a plan without a language starts in English
// while a saved language choice is kept as it is.
func TestLanguageDefault(t *testing.T) {
	cases := map[string]string{
		`{"settings": {"language": "da"}}`: "da",
		`{"settings": {"language": "en"}}`: "en",
		`{"settings": {}}`:                 "en",
	}
	oldPath := planPath
	defer func() { planPath = oldPath }()
	for content, want := range cases {
		planPath = filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(planPath, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if err := loadPlan(); err != nil {
			t.Fatalf("loadPlan(%s): %v", content, err)
		}
		stateMu.RLock()
		got := currentState.Settings.Language
		stateMu.RUnlock()
		if got != want {
			t.Errorf("loadPlan(%s): language = %q, want %q", content, got, want)
		}
	}
}

func TestLoadEmptyPlan(t *testing.T) {
	// Create an empty test file (representing touch plan.json)
	testPath := filepath.Join(t.TempDir(), "plan.json")
	f, err := os.Create(testPath)
	if err != nil {
		t.Fatalf("Failed to create empty test file: %v", err)
	}
	f.Close()
	defer os.Remove(testPath)

	// Set planPath to empty test file
	oldPath := planPath
	planPath = testPath
	defer func() {
		planPath = oldPath
	}()

	// Execute loadPlan
	err = loadPlan()
	if err != nil {
		t.Fatalf("Expected loadPlan to succeed on empty 0-byte file, got %v", err)
	}

	stateMu.RLock()
	if currentState.Settings.Language != "en" {
		t.Errorf("Expected default language 'en', got %s", currentState.Settings.Language)
	}
	if currentState.WeekPlan.Monday.DayNameDa != "Mandag" {
		t.Errorf("Expected day name 'Mandag', got %s", currentState.WeekPlan.Monday.DayNameDa)
	}
	stateMu.RUnlock()
}

func TestSaveTemplateUpdatesBothWeeks(t *testing.T) {
	stateMu.Lock()
	currentState = AppState{
		WeekPlan: WeekPlan{
			Sunday: Day{
				Tasks: []Task{},
			},
		},
		NextWeekPlan: WeekPlan{
			Sunday: Day{
				Tasks: []Task{},
			},
		},
		TemplatePlan: WeekPlan{
			Sunday: Day{
				Tasks: []Task{},
			},
		},
	}
	stateMu.Unlock()

	// Simulate receiving a POST request on /api/save-template with a task on Sunday
	newTemplate := WeekPlan{
		Sunday: Day{
			Tasks: []Task{
				{Time: "12:00", Title: "Sunday Template Task", Color: "default"},
			},
		},
	}

	ensureTemplateIDs(&newTemplate)
	stateMu.Lock()
	oldTpl := currentState.TemplatePlan
	currentState.TemplatePlan = newTemplate
	applyTemplateChange(&currentState.WeekPlan, oldTpl, newTemplate)
	applyTemplateChange(&currentState.NextWeekPlan, oldTpl, newTemplate)
	stateMu.Unlock()

	// Verify that both current week and next week plans have the Sunday task!
	stateMu.RLock()
	defer stateMu.RUnlock()

	if len(currentState.WeekPlan.Sunday.Tasks) != 1 {
		t.Errorf("Expected current week Sunday to have 1 task, got %d", len(currentState.WeekPlan.Sunday.Tasks))
	} else if currentState.WeekPlan.Sunday.Tasks[0].Title != "Sunday Template Task" {
		t.Errorf("Expected current week Sunday task title to be 'Sunday Template Task', got '%s'", currentState.WeekPlan.Sunday.Tasks[0].Title)
	}

	if len(currentState.NextWeekPlan.Sunday.Tasks) != 1 {
		t.Errorf("Expected next week Sunday to have 1 task, got %d", len(currentState.NextWeekPlan.Sunday.Tasks))
	} else if currentState.NextWeekPlan.Sunday.Tasks[0].Title != "Sunday Template Task" {
		t.Errorf("Expected next week Sunday task title to be 'Sunday Template Task', got '%s'", currentState.NextWeekPlan.Sunday.Tasks[0].Title)
	}
}

func TestResetWeekPreservesAdHoc(t *testing.T) {
	stateMu.Lock()
	currentState = AppState{
		WeekPlan: WeekPlan{
			Monday: Day{
				Tasks: []Task{
					{ID: "template_task_id", Title: "Template Task", Done: true, AdHoc: false},
					{ID: "adhoc_task_id", Title: "Adhoc Task", Done: false, AdHoc: true},
				},
			},
		},
		TemplatePlan: WeekPlan{
			Monday: Day{
				Tasks: []Task{
					{Title: "Template Task Blueprint", AdHoc: false},
				},
			},
		},
	}
	stateMu.Unlock()

	resetWeekPlanToTemplate()

	stateMu.RLock()
	defer stateMu.RUnlock()

	mondayTasks := currentState.WeekPlan.Monday.Tasks
	// We expect 2 tasks: 1 template task from TemplatePlan, and 1 adhoc task preserved!
	if len(mondayTasks) != 2 {
		t.Fatalf("Expected 2 tasks on Monday, got %d", len(mondayTasks))
	}

	// Verify adhoc task is preserved
	var hasAdhoc bool
	var hasTemplate bool
	for _, task := range mondayTasks {
		if task.AdHoc {
			if task.ID == "adhoc_task_id" && task.Title == "Adhoc Task" {
				hasAdhoc = true
			}
		} else {
			if task.Title == "Template Task Blueprint" && !task.Done {
				hasTemplate = true
			}
		}
	}

	if !hasAdhoc {
		t.Error("Expected existing ad-hoc task to be preserved during reset")
	}
	if !hasTemplate {
		t.Error("Expected standard template tasks to be reset to template blueprint")
	}
}

func TestSettingsMigration(t *testing.T) {
	// Create a test file representing a plan.json without layout settings (older schema)
	testPath := filepath.Join(t.TempDir(), "plan.json")
	content := `{
		"settings": {
			"language": "en"
		}
	}`
	err := os.WriteFile(testPath, []byte(content), 0644)
	if err != nil {
		t.Fatalf("Failed to create old settings mock: %v", err)
	}
	defer os.Remove(testPath)

	// Route loadPlan to mock file
	oldPath := planPath
	planPath = testPath
	defer func() {
		planPath = oldPath
	}()

	err = loadPlan()
	if err != nil {
		t.Fatalf("Expected loadPlan to succeed on older config layout, got %v", err)
	}

	stateMu.RLock()
	defer stateMu.RUnlock()

	if currentState.Settings.Language != "en" {
		t.Errorf("Expected language 'en' to be preserved, got '%s'", currentState.Settings.Language)
	}
	if currentState.Settings.DesktopLayout != "horizontal" {
		t.Errorf("Expected desktop layout to migrate/fallback to 'horizontal', got '%s'", currentState.Settings.DesktopLayout)
	}
	if currentState.Settings.MobileLayout != "vertical" {
		t.Errorf("Expected mobile layout to migrate/fallback to 'vertical', got '%s'", currentState.Settings.MobileLayout)
	}
	if currentState.Settings.Theme != "auto" {
		t.Errorf("Expected a missing theme to default to 'auto', got '%s'", currentState.Settings.Theme)
	}
	if currentState.Settings.DaysShown != 0 {
		t.Errorf("Expected a missing days_shown to keep the two-week dashboard (0), got %d", currentState.Settings.DaysShown)
	}
	if len(currentState.Settings.CompletionWidgets) != 0 || currentState.Settings.CompletionWidgets == nil {
		t.Errorf("Expected a missing completion_widgets to show no widgets (empty list), got %#v", currentState.Settings.CompletionWidgets)
	}
	if !currentState.Settings.WidgetsIncludeAdHoc {
		t.Error("Expected a missing widgets_include_adhoc to default to true")
	}
	if currentState.Settings.MotivationEnabled || currentState.Settings.MotivationMode != "mix" || currentState.Settings.MotivationMessages == nil {
		t.Errorf("Expected motivational messages off, mode mix and an empty list, got %v %q %#v", currentState.Settings.MotivationEnabled, currentState.Settings.MotivationMode, currentState.Settings.MotivationMessages)
	}
}

func TestWidgetSettingsLoad(t *testing.T) {
	testPath := filepath.Join(t.TempDir(), "plan.json")
	content := `{"settings": {"language": "da", "completion_widgets": ["red", "bogus", "all", "red"], "widgets_include_adhoc": false}}`
	if err := os.WriteFile(testPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	oldPath := planPath
	planPath = testPath
	defer func() { planPath = oldPath }()

	if err := loadPlan(); err != nil {
		t.Fatalf("loadPlan: %v", err)
	}
	stateMu.RLock()
	defer stateMu.RUnlock()
	if got := strings.Join(currentState.Settings.CompletionWidgets, ","); got != "all,red" {
		t.Errorf("expected widgets cleaned to all,red, got %s", got)
	}
	if currentState.Settings.WidgetsIncludeAdHoc {
		t.Error("expected a saved widgets_include_adhoc=false to stay false")
	}
}

func TestDayCompletion(t *testing.T) {
	tasks := []Task{
		{Title: "a", Color: "red", Done: true},
		{Title: "b", Color: "red"},
		{Title: "c", Color: "", Done: true},
		{Title: "d", Color: "blue", Done: true},
		{Title: "e", Color: "red", Done: true, AdHoc: true},
	}

	got := dayCompletion(tasks, []string{"all", "default", "red", "green"}, true)
	want := []CompletionWidget{{"all", 4, 5}, {"default", 1, 1}, {"red", 2, 3}, {"green", 0, 0}}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("with ad-hoc: widget %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if p := got[2].Percent(); p != 66 {
		t.Errorf("expected 2 of 3 to be 66%%, got %d", p)
	}
	if p := got[3].Percent(); p != 0 {
		t.Errorf("expected no tasks to be 0%%, got %d", p)
	}

	got = dayCompletion(tasks, []string{"all", "red"}, false)
	if got[0] != (CompletionWidget{"all", 3, 4}) || got[1] != (CompletionWidget{"red", 1, 2}) {
		t.Errorf("without ad-hoc: got %+v", got)
	}
}

func TestCompletionWidgetsCountToday(t *testing.T) {
	var week WeekPlan
	week.Monday.Tasks = []Task{{Title: "mon", Color: "red", Done: true}}
	week.Wednesday.Tasks = []Task{{Title: "wed", Color: "red"}, {Title: "wed2", Color: "blue", Done: true}}
	td := TemplateData{CurrentDay: "wednesday", State: AppState{WeekPlan: week, Settings: Settings{CompletionWidgets: []string{"all", "red"}, WidgetsIncludeAdHoc: true}}}
	got := td.CompletionWidgets()
	if got[0] != (CompletionWidget{"all", 1, 2}) || got[1] != (CompletionWidget{"red", 0, 1}) {
		t.Errorf("expected only Wednesday's tasks to count, got %+v", got)
	}

	// A color with no tasks today gets no circle; "all" always shows.
	td.State.Settings.CompletionWidgets = []string{"all", "red", "green"}
	got = td.CompletionWidgets()
	if len(got) != 2 || got[0].Key != "all" || got[1].Key != "red" {
		t.Errorf("expected all and red only (green has no tasks today), got %+v", got)
	}
	td.State.WeekPlan.Wednesday.Tasks = nil
	if got = td.CompletionWidgets(); len(got) != 1 || got[0] != (CompletionWidget{"all", 0, 0}) {
		t.Errorf("expected only an empty all circle on a day without tasks, got %+v", got)
	}
}

func TestDashboardCompletionWidgets(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": getDayIndex,
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "1. jan" },
	}
	tmpl, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}
	week := namedWeek("this")
	for _, k := range []string{"tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"} {
		week.DayByKey(k).Tasks = nil
	}
	week.Monday.Tasks = []Task{{ID: "1", Title: "a", Color: "red", Done: true}, {ID: "2", Title: "b", Color: "blue"}}
	td := TemplateData{
		Language:   "en",
		Trans:      translations["en"],
		CurrentDay: "monday",
		State:      AppState{Settings: Settings{Language: "en", WidgetsIncludeAdHoc: true}, WeekPlan: week, NextWeekPlan: namedWeek("next")},
		Weeks:      []WeekRenderData{{TargetKey: "current", Title: "This week", Plan: week, IsCurrent: true, WeekNum: 40}},
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, td); err != nil {
		t.Fatalf("Failed to execute dashboard.html: %v", err)
	}
	if strings.Contains(buf.String(), "completion-widgets") {
		t.Error("expected no widgets when none are turned on")
	}

	td.State.Settings.CompletionWidgets = []string{"all", "red", "green"}
	buf.Reset()
	if err := tmpl.Execute(&buf, td); err != nil {
		t.Fatalf("Failed to execute dashboard.html: %v", err)
	}
	out := buf.String()
	for _, s := range []string{
		`data-widget="all" data-label="All tasks" data-done="1" data-total="2" title="All tasks: 1 / 2 (50%)"`,
		`completion-widget widget-red is-complete"`, `title="Red: 1 / 1 (100%)"`, `aria-hidden="true">50%</span>`, `aria-hidden="true">100%</span>`,
		`data-include-adhoc="true"`,
	} {
		if !strings.Contains(out, s) {
			t.Errorf("expected dashboard to contain %s", s)
		}
	}
	if strings.Contains(out, `data-widget="blue"`) {
		t.Error("expected no widget for a color that is turned off")
	}
	if strings.Contains(out, `data-widget="green"`) {
		t.Error("expected no widget for a color without tasks today")
	}
}

func TestClampDaysShown(t *testing.T) {
	for in, want := range map[int]int{-3: 0, 0: 0, 1: 1, 7: 7, 8: 7, 30: 7} {
		if got := clampDaysShown(in); got != want {
			t.Errorf("clampDaysShown(%d) = %d, want %d", in, got, want)
		}
	}
}

func namedWeek(prefix string) WeekPlan {
	day := func(da, en string) Day {
		return Day{DayNameDa: da, DayNameEn: en, Tasks: []Task{{ID: prefix + "_" + en, Title: prefix + " " + en}}}
	}
	return WeekPlan{
		Monday: day("Mandag", "Monday"), Tuesday: day("Tirsdag", "Tuesday"), Wednesday: day("Onsdag", "Wednesday"),
		Thursday: day("Torsdag", "Thursday"), Friday: day("Fredag", "Friday"), Saturday: day("Lørdag", "Saturday"),
		Sunday: day("Søndag", "Sunday"),
	}
}

func TestUpcomingDays(t *testing.T) {
	td := TemplateData{
		Language:   "da",
		Trans:      translations["da"],
		CurrentDay: "saturday",
		State: AppState{
			Settings:     Settings{Language: "da", DaysShown: 3, HighlightToday: true},
			WeekPlan:     namedWeek("this"),
			NextWeekPlan: namedWeek("next"),
		},
	}

	got := td.UpcomingDays()
	want := []struct{ key, target string }{{"saturday", "current"}, {"sunday", "current"}, {"monday", "next"}}
	if len(got) != len(want) {
		t.Fatalf("UpcomingDays returned %d days, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Key != w.key || got[i].WeekTarget != w.target {
			t.Errorf("day %d = %s/%s, want %s/%s", i, got[i].Key, got[i].WeekTarget, w.key, w.target)
		}
	}
	if !got[0].IsToday || got[1].IsToday {
		t.Error("expected only the first day to be marked as today")
	}
	if got[2].OffsetDays != 7 || got[2].Day.Tasks[0].Title != "next Monday" {
		t.Errorf("expected Monday to come from next week, got offset %d and task %q", got[2].OffsetDays, got[2].Day.Tasks[0].Title)
	}

	td.State.Settings.DaysShown = 0
	if len(td.UpcomingDays()) != 0 {
		t.Error("expected no upcoming days when DaysShown is 0")
	}
	td.State.Settings.DaysShown = 99
	if n := len(td.UpcomingDays()); n != maxDaysShown {
		t.Errorf("expected DaysShown to be capped at %d, got %d", maxDaysShown, n)
	}
}

func TestSwipeDays(t *testing.T) {
	td := TemplateData{
		Language:   "da",
		Trans:      translations["da"],
		CurrentDay: "wednesday",
		State: AppState{
			// DaysShown must not limit the phone view.
			Settings:     Settings{Language: "da", DaysShown: 1, HighlightToday: true},
			WeekPlan:     namedWeek("this"),
			NextWeekPlan: namedWeek("next"),
		},
	}

	got := td.SwipeDays()
	if len(got) != 8 {
		t.Fatalf("SwipeDays returned %d days, want today and the next 7", len(got))
	}
	want := []struct{ key, target string }{
		{"wednesday", "current"}, {"thursday", "current"}, {"friday", "current"}, {"saturday", "current"},
		{"sunday", "current"}, {"monday", "next"}, {"tuesday", "next"}, {"wednesday", "next"},
	}
	for i, w := range want {
		if got[i].Key != w.key || got[i].WeekTarget != w.target {
			t.Errorf("day %d = %s/%s, want %s/%s", i, got[i].Key, got[i].WeekTarget, w.key, w.target)
		}
		if got[i].IDPrefix != "swipe-" {
			t.Errorf("day %d has IDPrefix %q, want \"phone-\"", i, got[i].IDPrefix)
		}
	}
	if !got[0].IsToday || got[7].IsToday {
		t.Error("expected only the first day to be marked as today")
	}

	// Sunday reaches all the way to next Sunday.
	td.CurrentDay = "sunday"
	got = td.SwipeDays()
	if len(got) != 8 || got[7].Key != "sunday" || got[7].WeekTarget != "next" {
		t.Errorf("expected the phone view from Sunday to end on next Sunday, got %+v", got[len(got)-1].Key)
	}
}

func TestDayCardDayOfMonth(t *testing.T) {
	today := strings.ToLower(time.Now().Weekday().String())
	c := DayCard{Key: today}
	if got := c.DayOfMonth(); got != time.Now().Day() {
		t.Errorf("DayOfMonth for today = %d, want %d", got, time.Now().Day())
	}
	c.OffsetDays = 7
	if got, want := c.DayOfMonth(), time.Now().AddDate(0, 0, 7).Day(); got != want {
		t.Errorf("DayOfMonth a week ahead = %d, want %d", got, want)
	}
}

func TestDashboardDaysShownRendering(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": getDayIndex,
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "1. jan" },
	}
	tmpl, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}

	td := TemplateData{
		Language:   "da",
		Trans:      translations["da"],
		CurrentDay: "sunday",
		State: AppState{
			Settings:     Settings{Language: "da", DaysShown: 2, ShowWeekNumber: true},
			WeekPlan:     namedWeek("this"),
			NextWeekPlan: namedWeek("next"),
		},
		Weeks: []WeekRenderData{{TargetKey: "current", Title: "Denne uge", Plan: namedWeek("this"), IsCurrent: true, WeekNum: 40}},
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, td); err != nil {
		t.Fatalf("Failed to execute dashboard.html: %v", err)
	}
	out := buf.String()
	// The swipe view always has its own 8 cards (id="swipe-day-…"); count the grid's.
	if n := strings.Count(out, `id="day-`); n != 2 {
		t.Errorf("expected 2 day cards, got %d", n)
	}
	if n := strings.Count(out, `id="swipe-day-`); n != 1+swipeDaysAhead {
		t.Errorf("expected %d swipe day cards, got %d", 1+swipeDaysAhead, n)
	}
	for _, id := range []string{`id="day-current-sunday"`, `id="day-next-monday"`, `data-week-target="next"`} {
		if !strings.Contains(out, id) {
			t.Errorf("expected rolling dashboard to contain %s", id)
		}
	}
	if strings.Contains(out, "Uge 40") {
		t.Error("expected no week headings when a day count is set")
	}

	// 0 keeps the two-week layout with its headings.
	td.State.Settings.DaysShown = 0
	td.State.Settings.ShowPassedDays = true
	buf.Reset()
	if err := tmpl.Execute(&buf, td); err != nil {
		t.Fatalf("Failed to execute dashboard.html: %v", err)
	}
	if !strings.Contains(buf.String(), "Uge 40") || strings.Count(buf.String(), `id="day-`) != 7 {
		t.Error("expected the week layout with 7 days and its heading when DaysShown is 0")
	}
}

// With ShowPassedDays on, the swipe view puts this week's days before today
// first, and the "Today" tab stays on today.
func TestSwipeDaysPassedDays(t *testing.T) {
	td := TemplateData{
		Language:   "da",
		Trans:      translations["da"],
		CurrentDay: "wednesday",
		State: AppState{
			Settings:     Settings{Language: "da", ShowPassedDays: true},
			WeekPlan:     namedWeek("this"),
			NextWeekPlan: namedWeek("next"),
		},
	}
	cards := td.SwipeDays()
	if len(cards) != 2+1+swipeDaysAhead {
		t.Fatalf("expected %d cards with Monday and Tuesday passed, got %d", 2+1+swipeDaysAhead, len(cards))
	}
	if cards[0].Key != "monday" || !cards[0].Passed || cards[1].Key != "tuesday" || !cards[1].Passed {
		t.Errorf("expected Monday and Tuesday first as passed days, got %s, %s", cards[0].Key, cards[1].Key)
	}
	if cards[2].Key != "wednesday" || cards[2].Passed || !cards[2].IsTodayTab {
		t.Errorf("expected today (Wednesday) third with the Today tab, got %+v", cards[2])
	}
	for _, c := range cards[3:] {
		if c.Passed || c.IsTodayTab {
			t.Errorf("%s/%s should be neither passed nor today", c.WeekTarget, c.Key)
		}
	}

	td.State.Settings.ShowPassedDays = false
	if cards := td.SwipeDays(); len(cards) != 1+swipeDaysAhead || cards[0].Key != "wednesday" {
		t.Errorf("expected today first and %d cards without passed days", 1+swipeDaysAhead)
	}
	td.State.Settings.ShowPassedDays = true
	td.CurrentDay = "monday"
	if cards := td.SwipeDays(); len(cards) != 1+swipeDaysAhead {
		t.Errorf("expected no passed days on a Monday, got %d cards", len(cards))
	}
}

// Desktop browsers get the swipe view (with its arrow buttons) only with the
// horizontal layout; the vertical layout keeps the week grid as a list.
func TestDashboardDesktopSwipe(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": getDayIndex,
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "1. jan" },
	}
	tmpl, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}
	for _, tc := range []struct {
		layout string
		swipe  bool
	}{{"horizontal", true}, {"vertical", false}} {
		td := TemplateData{
			Language:   "en",
			Trans:      translations["en"],
			CurrentDay: "monday",
			State: AppState{
				Settings:     Settings{Language: "en", DesktopLayout: tc.layout, DaysShown: 3},
				WeekPlan:     namedWeek("this"),
				NextWeekPlan: namedWeek("next"),
			},
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, td); err != nil {
			t.Fatalf("Failed to execute dashboard.html: %v", err)
		}
		out := buf.String()
		if got := strings.Contains(out, `class="swipe-days desktop-swipe"`); got != tc.swipe {
			t.Errorf("%s: desktop-swipe class present = %v, want %v", tc.layout, got, tc.swipe)
		}
		for _, want := range []string{`data-max-cols="3"`, `class="swipe-arrow swipe-arrow-prev"`, `aria-label="Later days"`} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: expected %s", tc.layout, want)
			}
		}
	}
}

func TestSavePlanAtomicCleansUpTempFileOnFailure(t *testing.T) {
	dir := t.TempDir()

	// Make planPath a non-empty directory: the temp file can be created next
	// to it, but both the rename and the direct-write fallback fail.
	blocker := filepath.Join(dir, "plan.json")
	if err := os.MkdirAll(filepath.Join(blocker, "child"), 0755); err != nil {
		t.Fatalf("Failed to create blocking directory: %v", err)
	}

	oldPath := planPath
	planPath = blocker
	defer func() { planPath = oldPath }()

	if err := savePlanAtomic(); err == nil {
		t.Fatal("Expected savePlanAtomic to fail when plan.json is a directory")
	}

	leftovers, err := filepath.Glob(filepath.Join(dir, "plan.*.json"))
	if err != nil {
		t.Fatalf("Glob failed: %v", err)
	}
	if len(leftovers) != 0 {
		t.Errorf("Expected temp file to be removed after failed save, found %v", leftovers)
	}
}

func TestSavePlanAtomicWritesNextToPlanPath(t *testing.T) {
	// Run from a working directory that is separate from the plan directory.
	workDir := t.TempDir()
	t.Chdir(workDir)

	planDir := t.TempDir()
	oldPath := planPath
	planPath = filepath.Join(planDir, "plan.json")
	defer func() { planPath = oldPath }()

	if err := savePlanAtomic(); err != nil {
		t.Fatalf("savePlanAtomic failed: %v", err)
	}
	if _, err := os.Stat(planPath); err != nil {
		t.Fatalf("Expected plan file at %s: %v", planPath, err)
	}

	for _, d := range []string{workDir, planDir} {
		leftovers, _ := filepath.Glob(filepath.Join(d, "plan.*.json"))
		if len(leftovers) != 0 {
			t.Errorf("Expected no temp files in %s, found %v", d, leftovers)
		}
	}
}

func TestAddQuickTask(t *testing.T) {
	stateMu.Lock()
	currentState = AppState{}
	stateMu.Unlock()

	// Ad-hoc: only that day of the chosen week.
	if _, ok := addQuickTask("tuesday", "", "Ad-hoc", "red", "next", false); !ok {
		t.Fatal("expected ad-hoc add to succeed")
	}
	// Recurring: the template and both weeks, as a template task.
	if _, ok := addQuickTask("tuesday", "08:00", "Recurring", "blue", "current", true); !ok {
		t.Fatal("expected recurring add to succeed")
	}
	if _, ok := addQuickTask("someday", "", "Nope", "default", "current", true); ok {
		t.Error("expected an unknown day to be rejected")
	}

	stateMu.RLock()
	defer stateMu.RUnlock()

	count := func(d Day, title string, adhoc bool) int {
		n := 0
		for _, task := range d.Tasks {
			if task.Title == title && task.AdHoc == adhoc {
				n++
			}
		}
		return n
	}

	if count(currentState.NextWeekPlan.Tuesday, "Ad-hoc", true) != 1 {
		t.Error("expected the ad-hoc task on next week's Tuesday")
	}
	if count(currentState.WeekPlan.Tuesday, "Ad-hoc", true)+count(currentState.TemplatePlan.Tuesday, "Ad-hoc", true) != 0 {
		t.Error("expected the ad-hoc task only on next week's Tuesday")
	}

	ids := map[string]bool{}
	for name, d := range map[string]Day{
		"template":  currentState.TemplatePlan.Tuesday,
		"this week": currentState.WeekPlan.Tuesday,
		"next week": currentState.NextWeekPlan.Tuesday,
	} {
		if count(d, "Recurring", false) != 1 {
			t.Errorf("expected the recurring task in %s", name)
		}
		for _, task := range d.Tasks {
			if task.Title == "Recurring" {
				if task.Color != "blue" {
					t.Errorf("expected color blue in %s, got %q", name, task.Color)
				}
				if task.Time != "08:00" {
					t.Errorf("expected time 08:00 in %s, got %q", name, task.Time)
				}
				ids[task.ID] = true
			}
		}
	}
	if len(ids) != 3 {
		t.Errorf("expected 3 distinct task IDs for the recurring task, got %d", len(ids))
	}
}

func TestDashboardQuickAddForm(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": getDayIndex,
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "1. jan" },
	}
	tmpl, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}

	for _, tc := range []struct {
		lang string
		want []string
	}{
		{"da", []string{"Tilføj opgave hver mandag", "Hver mandag", "Tilføj opgave til denne dag", "Kun denne dag", "Tid (valgfri)", ">Annuller<", `aria-label="Fjern tid"`, `data-invalid-msg="Ugyldigt tidspunkt`, `aria-label="Rød"`, `class="swatch swatch-purple"`}},
		{"en", []string{"Add task every Monday", "Every Monday", "Add task for this day", "Only this day", "Time (optional)", ">Cancel<", `aria-label="Remove time"`, `data-invalid-msg="Invalid time`, `aria-label="Red"`, `class="swatch swatch-purple"`}},
	} {
		td := TemplateData{
			Language:   tc.lang,
			Trans:      translations[tc.lang],
			CurrentDay: "monday",
			State: AppState{
				Settings: Settings{Language: tc.lang, DaysShown: 1},
				WeekPlan: namedWeek("this"),
			},
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, td); err != nil {
			t.Fatalf("Failed to execute dashboard.html (%s): %v", tc.lang, err)
		}
		for _, s := range tc.want {
			if !strings.Contains(buf.String(), s) {
				t.Errorf("%s: expected dashboard to contain %q", tc.lang, s)
			}
		}
	}
}

func TestNormalizeTime(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", true},
		{"  ", "", true},
		{"8", "08:00", true},
		{"830", "08:30", true},
		{"0830", "08:30", true},
		{"8:30", "08:30", true},
		{"8.30", "08:30", true},
		{"17:05", "17:05", true},
		{"23:59", "23:59", true},
		{"24:00", "", false},
		{"12:60", "", false},
		{"25", "", false},
		{"abc", "", false},
		{"12:3", "", false},
		{"12:30pm", "", false},
	} {
		got, ok := normalizeTime(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("normalizeTime(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNormalizeTemplateTimes(t *testing.T) {
	tpl := WeekPlan{
		Monday: Day{Tasks: []Task{
			{Title: "Breakfast", Time: "730"},
			{Title: "No time", Time: ""},
		}},
		Friday: Day{Tasks: []Task{{Title: "Lunch", Time: "12.15"}}},
	}
	if !normalizeTemplateTimes(&tpl) {
		t.Fatal("expected valid template times to be accepted")
	}
	if got := tpl.Monday.Tasks[0].Time; got != "07:30" {
		t.Errorf("Monday time = %q, want 07:30", got)
	}
	if got := tpl.Monday.Tasks[1].Time; got != "" {
		t.Errorf("empty time = %q, want empty", got)
	}
	if got := tpl.Friday.Tasks[0].Time; got != "12:15" {
		t.Errorf("Friday time = %q, want 12:15", got)
	}

	bad := WeekPlan{Sunday: Day{Tasks: []Task{{Title: "Late", Time: "25:00"}}}}
	if normalizeTemplateTimes(&bad) {
		t.Error("expected 25:00 to be refused")
	}
}

func TestTemplateEditorTimeField(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": func(key string) int { return getDayIndex(key) },
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "Jun 29" },
	}
	tmpl, err := parsePage("manage_templates.html", funcMap)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var buf bytes.Buffer
	data := TemplateData{Language: "en", Trans: translations["en"], State: AppState{Settings: Settings{Language: "en"}}}
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatalf("execute: %v", err)
	}
	for _, want := range []string{
		`<div class="quick-add-time-field" data-invalid-msg="Invalid time. Type e.g. 8:30 or 17:00.">`,
		`<th>Time (optional)</th>`,
		`aria-label="Remove time"`,
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("template editor is missing %q", want)
		}
	}
}

func TestNormalizeColor(t *testing.T) {
	for in, want := range map[string]string{"": "default", "red": "red", "purple": "purple", "pink": "default", "RED": "default", "default": "default"} {
		if got := normalizeColor(in); got != want {
			t.Errorf("normalizeColor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEditTask(t *testing.T) {
	stateMu.Lock()
	currentState = AppState{
		TemplatePlan: WeekPlan{Monday: Day{Tasks: []Task{{ID: "tpl1", Time: "08:00", Title: "Gym", Color: "default"}}}},
		WeekPlan: WeekPlan{Monday: Day{Tasks: []Task{
			{ID: "w1", Time: "08:00", Title: "Gym", Color: "default", Done: true},
			{ID: "adhoc1", Time: "12:00", Title: "Shop", AdHoc: true},
		}}},
		NextWeekPlan: WeekPlan{Monday: Day{Tasks: []Task{{ID: "n1", Time: "08:00", Title: "Gym", Color: "default"}}}},
	}
	stateMu.Unlock()

	if !editTask("monday", "current", "w1", false, TaskEdit{Title: "Swim", Time: "13:00", Color: "blue"}) {
		t.Fatal("expected edit to succeed")
	}
	if !editTask("monday", "next", "n1", true, TaskEdit{}) {
		t.Fatal("expected delete to succeed")
	}
	if editTask("monday", "current", "nope", false, TaskEdit{Title: "x"}) || editTask("someday", "current", "w1", true, TaskEdit{}) {
		t.Error("expected an unknown task or day to be reported")
	}

	stateMu.RLock()
	defer stateMu.RUnlock()
	tasks := currentState.WeekPlan.Monday.Tasks
	if len(tasks) != 2 || tasks[0].ID != "adhoc1" || tasks[1].ID != "w1" {
		t.Fatalf("expected the edited task re-sorted after the ad-hoc one, got %+v", tasks)
	}
	if got := tasks[1]; got.Title != "Swim" || got.Time != "13:00" || got.Color != "blue" || !got.Done || got.AdHoc {
		t.Errorf("task not edited as expected (done and kind must be kept): %+v", got)
	}
	if len(currentState.NextWeekPlan.Monday.Tasks) != 0 {
		t.Error("expected next week's task deleted")
	}
	if tpl := currentState.TemplatePlan.Monday.Tasks; len(tpl) != 1 || tpl[0].Title != "Gym" {
		t.Error("editing or deleting on the dashboard must not change the template")
	}
}

func TestApplyTemplateChange(t *testing.T) {
	oldTpl := WeekPlan{Monday: Day{Tasks: []Task{
		{ID: "t_same", Time: "08:00", Title: "Same"},
		{ID: "t_changed", Time: "09:00", Title: "Before"},
		{ID: "t_removed", Title: "Removed"},
		{ID: "t_deleted_on_day", Title: "Deleted on the dashboard"},
	}}}
	week := WeekPlan{Monday: Day{Tasks: []Task{
		{ID: "c_same", Time: "08:30", Title: "Edited on the dashboard", Done: true, TemplateID: "t_same"},
		{ID: "c_changed", Time: "09:00", Title: "Before", Done: true, TemplateID: "t_changed"},
		{ID: "c_removed", Title: "Removed", TemplateID: "t_removed"},
		{ID: "a1", Title: "One-off", Done: true, AdHoc: true},
	}}}
	newTpl := WeekPlan{Monday: Day{Tasks: []Task{
		{ID: "t_same", Time: "08:00", Title: "Same"},
		{ID: "t_changed", Time: "10:00", Title: "After", Color: "blue"},
		{ID: "t_deleted_on_day", Title: "Deleted on the dashboard"},
		{ID: "t_new", Time: "07:00", Title: "New"},
	}}}

	applyTemplateChange(&week, oldTpl, newTpl)

	got := map[string]Task{}
	for _, task := range week.Monday.Tasks {
		got[task.Title] = task
	}
	if len(week.Monday.Tasks) != 4 {
		t.Fatalf("expected 4 tasks, got %d: %+v", len(week.Monday.Tasks), week.Monday.Tasks)
	}
	if c := got["Edited on the dashboard"]; c.ID != "c_same" || !c.Done || c.Time != "08:30" {
		t.Errorf("unchanged template task should leave its edited, done copy alone, got %+v", c)
	}
	if c := got["After"]; c.ID != "c_changed" || !c.Done || c.Time != "10:00" || c.Color != "blue" {
		t.Errorf("changed template task should update its copy and keep it done, got %+v", c)
	}
	if c, ok := got["New"]; !ok || c.Done || c.TemplateID != "t_new" {
		t.Errorf("new template task should be added, not done and linked, got %+v", c)
	}
	if _, ok := got["Removed"]; ok {
		t.Error("task removed from the template should be removed from the week")
	}
	if _, ok := got["Deleted on the dashboard"]; ok {
		t.Error("copy deleted on the dashboard should not come back when its template task is unchanged")
	}
	if c := got["One-off"]; !c.AdHoc || !c.Done {
		t.Errorf("ad-hoc task should be kept as it was, got %+v", c)
	}
}

func TestEnsureTemplateIDs(t *testing.T) {
	tpl := WeekPlan{
		Monday:  Day{Tasks: []Task{{Title: "No ID", Done: true}, {ID: "dup", Title: "A"}}},
		Tuesday: Day{Tasks: []Task{{ID: "dup", Title: "B"}}},
	}
	ensureTemplateIDs(&tpl)
	ids := map[string]bool{}
	for _, d := range tpl.Days() {
		for _, task := range d.Day.Tasks {
			if task.ID == "" || ids[task.ID] {
				t.Errorf("template IDs must be unique and set, got %q", task.ID)
			}
			ids[task.ID] = true
			if task.Done {
				t.Error("template tasks are never done")
			}
		}
	}
	if tpl.Monday.Tasks[1].ID != "dup" {
		t.Error("the first use of an ID should be kept")
	}
}

func TestLinkTemplateCopies(t *testing.T) {
	tpl := WeekPlan{Monday: Day{Tasks: []Task{
		{ID: "t1", Time: "08:00", Title: "Walk", Color: "default"},
		{ID: "t2", Time: "08:00", Title: "Walk", Color: "default"},
	}}}
	week := WeekPlan{Monday: Day{Tasks: []Task{
		{ID: "c1", Time: "08:00", Title: "Walk", Color: "default", Done: true},
		{ID: "c2", Time: "08:00", Title: "Walk", Color: "default"},
		{ID: "c3", Title: "Edited", Color: "default"},
		{ID: "a1", Time: "08:00", Title: "Walk", AdHoc: true},
	}}}
	linkTemplateCopies(&week, tpl)
	tasks := week.Monday.Tasks
	if tasks[0].TemplateID != "t1" || tasks[1].TemplateID != "t2" {
		t.Errorf("copies should be linked one-to-one, got %q and %q", tasks[0].TemplateID, tasks[1].TemplateID)
	}
	if tasks[2].TemplateID != "" || tasks[3].TemplateID != "" {
		t.Error("unmatched and ad-hoc tasks should stay unlinked")
	}
}

func TestStartNewWeek(t *testing.T) {
	setup := func() {
		currentState = AppState{
			WeekPlan:     WeekPlan{Monday: Day{Tasks: []Task{{ID: "old_adhoc", Title: "Last week's one-off", AdHoc: true}, {ID: "old_tpl", Title: "Template", Done: true, TemplateID: "t1"}}}},
			NextWeekPlan: WeekPlan{Monday: Day{Tasks: []Task{{ID: "next_adhoc", Title: "Planned one-off", AdHoc: true}, {ID: "next_tpl", Title: "Template", Done: true, TemplateID: "t1"}}}},
			TemplatePlan: WeekPlan{Monday: Day{Tasks: []Task{{ID: "t1", Title: "Template"}}}},
		}
	}
	titles := func(d Day) map[string]Task {
		m := map[string]Task{}
		for _, task := range d.Tasks {
			m[task.Title] = task
		}
		return m
	}

	// One week later: next week moves forward as it is.
	setup()
	startNewWeek(true)
	if cur := titles(currentState.WeekPlan.Monday); len(cur) != 2 || cur["Planned one-off"].ID != "next_adhoc" || cur["Template"].ID != "next_tpl" {
		t.Errorf("expected next week to become this week, got %+v", currentState.WeekPlan.Monday.Tasks)
	}
	for _, task := range currentState.WeekPlan.Monday.Tasks {
		if task.Done {
			t.Errorf("a done mark should never carry into a new week, got %+v", task)
		}
	}
	if next := currentState.NextWeekPlan.Monday.Tasks; len(next) != 1 || next[0].AdHoc || next[0].Done {
		t.Errorf("expected a fresh next week without ad-hoc tasks, got %+v", next)
	}

	// More than a week later: both weeks fresh from the template.
	setup()
	startNewWeek(false)
	for _, d := range []Day{currentState.WeekPlan.Monday, currentState.NextWeekPlan.Monday} {
		if len(d.Tasks) != 1 || d.Tasks[0].AdHoc || d.Tasks[0].Done || d.Tasks[0].TemplateID != "t1" {
			t.Errorf("expected only a fresh template task, got %+v", d.Tasks)
		}
	}
}

func TestAddQuickTaskRecurringLinksCopies(t *testing.T) {
	currentState = AppState{}
	tpl, ok := addQuickTask("monday", "", "Read", "default", "current", true)
	if !ok {
		t.Fatal("expected the task to be added")
	}
	tplTask := currentState.TemplatePlan.Monday.Tasks[0]
	for _, d := range []Day{currentState.WeekPlan.Monday, currentState.NextWeekPlan.Monday} {
		if len(d.Tasks) != 1 || d.Tasks[0].TemplateID != tplTask.ID {
			t.Errorf("week copies should link to template task %q, got %+v", tplTask.ID, d.Tasks)
		}
	}
	if tplTask.TemplateID != "" || tpl.Title != "Read" {
		t.Errorf("template task should not link to anything, got %+v", tplTask)
	}
}

func TestFooterOnEveryPage(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": func(key string) int { return getDayIndex(key) },
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "Jun 29" },
	}

	oldVersion := version
	version = "v9.8.7"
	defer func() { version = oldVersion }()

	year := fmt.Sprintf("Ugeplanen &copy; %d Donkey.dk", time.Now().Year())
	for _, lang := range []string{"da", "en"} {
		data := TemplateData{
			Language: lang,
			Trans:    translations[lang],
			State:    AppState{Settings: Settings{Language: lang}},
		}
		for _, page := range []string{"dashboard.html", "settings.html", "manage_templates.html"} {
			tmpl, err := parsePage(page, funcMap)
			if err != nil {
				t.Fatalf("parse %s: %v", page, err)
			}
			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, data); err != nil {
				t.Fatalf("execute %s (%s): %v", page, lang, err)
			}
			out := buf.String()
			for _, want := range []string{
				`<footer class="site-footer">`,
				year,
				`<a class="footer-version" href="https://github.com/baqqer/Ugeplanen"`,
				`aria-label="Version v9.8.7, ` + translations[lang]["footer_github"] + `"`,
				"<span>v9.8.7</span>",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("%s (%s): footer is missing %q", page, lang, want)
				}
			}
		}
	}
}

func TestBuiltinMotivation(t *testing.T) {
	da, en := builtinMotivation["da"], builtinMotivation["en"]
	if len(da) < 40 || len(en) < 40 {
		t.Fatalf("expected at least 40 messages in each language, got da=%d en=%d", len(da), len(en))
	}
	for _, msgs := range [][]string{da, en} {
		seen := map[string]bool{}
		for _, m := range msgs {
			if m == "" || len([]rune(m)) > 45 {
				t.Errorf("built-in message should be short and non-empty: %q", m)
			}
			if seen[m] {
				t.Errorf("built-in message repeated: %q", m)
			}
			seen[m] = true
		}
	}
}

func TestNormalizeMotivation(t *testing.T) {
	if normalizeMotivationMode("own") != "own" || normalizeMotivationMode("") != "mix" || normalizeMotivationMode("x") != "mix" {
		t.Error("unexpected motivation mode normalization")
	}
	got := normalizeMotivationMessages([]string{"  Go  on ", "", "Go on", "   ", strings.Repeat("a", 200)})
	if len(got) != 2 || got[0] != "Go on" || len([]rune(got[1])) != maxMotivationLen {
		t.Errorf("unexpected messages: %q", got)
	}
	if normalizeMotivationMessages(nil) == nil {
		t.Error("expected an empty list, not nil")
	}
	many := make([]string, 300)
	for i := range many {
		many[i] = fmt.Sprint("m", i)
	}
	if n := len(normalizeMotivationMessages(many)); n != maxMotivationMessages {
		t.Errorf("expected at most %d messages, got %d", maxMotivationMessages, n)
	}
}

func TestMotivationMessages(t *testing.T) {
	s := Settings{MotivationMessages: []string{"Mine"}, MotivationMode: "mix"}
	if motivationMessages(s, "da") != nil {
		t.Error("expected no messages when turned off")
	}
	s.MotivationEnabled = true
	mix := motivationMessages(s, "en")
	if len(mix) != 1+len(builtinMotivation["en"]) || mix[0] != "Mine" || mix[1] != builtinMotivation["en"][0] {
		t.Errorf("mix should be own plus built-in English messages, got %d", len(mix))
	}
	s.MotivationMode = "own"
	if got := motivationMessages(s, "da"); len(got) != 1 || got[0] != "Mine" {
		t.Errorf("own should be only the user's messages, got %q", got)
	}
	s.MotivationMessages = nil
	if got := motivationMessages(s, "da"); len(got) != 0 {
		t.Errorf("own with no messages should show nothing, got %q", got)
	}
}

func TestDashboardMotivation(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": getDayIndex,
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "1. jan" },
	}
	tmpl, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}
	week := namedWeek("this")
	td := TemplateData{
		Language: "da", Trans: translations["da"], CurrentDay: "monday",
		State: AppState{Settings: Settings{Language: "da"}, WeekPlan: week, NextWeekPlan: namedWeek("next")},
		Weeks: []WeekRenderData{{TargetKey: "current", Title: "Denne uge", Plan: week, IsCurrent: true, WeekNum: 40}},
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, td); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `class="motivation"`) {
		t.Error("expected no message when turned off")
	}

	td.State.Settings.MotivationEnabled = true
	td.State.Settings.MotivationMode = "own"
	td.State.Settings.MotivationMessages = []string{`<b>Bliv ved</b>`}
	buf.Reset()
	if err := tmpl.Execute(&buf, td); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `<span class="motivation-text">&lt;b&gt;Bliv ved&lt;/b&gt;</span>`) {
		t.Error("expected the user's message, escaped, in the header")
	}
	if !strings.Contains(out, `data-messages="[&#34;\u003cb\u003eBliv ved\u003c/b\u003e&#34;]"`) {
		t.Errorf("expected the messages as JSON for app.js, got %s", out[strings.Index(out, "data-messages"):][:80])
	}
}

func TestLoadPlanDropsTrailingData(t *testing.T) {
	dir := t.TempDir()
	testPath := filepath.Join(dir, "plan.json")
	// A whole plan followed by the tail of a longer, older save, as two
	// overlapping in-place writes used to leave behind.
	content := `{"settings": {"language": "en"}, "week_plan": {"monday": {"tasks": [{"id": "a", "title": "Walk the dog"}]}}}
  }
}
`
	if err := os.WriteFile(testPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	oldPath := planPath
	planPath = testPath
	defer func() { planPath = oldPath }()

	if err := loadPlan(); err != nil {
		t.Fatalf("expected loadPlan to recover from trailing data, got %v", err)
	}
	stateMu.RLock()
	lang := currentState.Settings.Language
	tasks := currentState.WeekPlan.Monday.Tasks
	stateMu.RUnlock()
	if lang != "en" || len(tasks) != 1 || tasks[0].Title != "Walk the dog" {
		t.Errorf("expected the plan before the leftover to load, got language %q and tasks %#v", lang, tasks)
	}

	saved, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatal(err)
	}
	var check AppState
	if err := json.Unmarshal(saved, &check); err != nil {
		t.Errorf("expected the repaired plan.json to be valid JSON, got %v", err)
	}
	backups, _ := filepath.Glob(testPath + ".corrupt-*")
	if len(backups) != 1 {
		t.Fatalf("expected one backup of the damaged file, got %v", backups)
	}
	if b, _ := os.ReadFile(backups[0]); string(b) != content {
		t.Error("expected the backup to hold the damaged file unchanged")
	}
}

func TestLoadPlanRejectsGarbage(t *testing.T) {
	testPath := filepath.Join(t.TempDir(), "plan.json")
	for _, content := range []string{`{"settings": {`, `not json`, `[1, 2] }`} {
		if err := os.WriteFile(testPath, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		oldPath := planPath
		planPath = testPath
		err := loadPlan()
		planPath = oldPath
		if err == nil {
			t.Errorf("expected loadPlan to refuse %q", content)
		}
		if b, _ := os.ReadFile(testPath); string(b) != content {
			t.Errorf("expected a refused file to stay untouched, got %q", b)
		}
	}
}

// TestConcurrentDirectSaves saves from many goroutines at once while
// plan.json can only be written in place (its directory is read-only, like a
// single-file bind mount). The file must stay valid JSON.
func TestConcurrentDirectSaves(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions, so the in-place fallback can't be forced")
	}
	dir := t.TempDir()
	testPath := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(testPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0755)

	oldPath := planPath
	planPath = testPath
	defer func() { planPath = oldPath; writeInPlace = false; backupsOff = false }()
	oldOutput := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(oldOutput)

	if err := loadPlan(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stateMu.Lock()
			// Alternate long and short plans so in-place writes differ in length.
			currentState.WeekPlan.Monday.Tasks = []Task{{ID: "t", Title: strings.Repeat("x", (i%5)*20000)}}
			stateMu.Unlock()
			if err := savePlanAtomic(); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()

	saved, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatal(err)
	}
	var check AppState
	if err := json.Unmarshal(saved, &check); err != nil {
		t.Fatalf("expected plan.json to stay valid JSON after concurrent saves, got %v", err)
	}
}

func TestPruneAdHoc(t *testing.T) {
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local) // 2026-W51
	id := func(at time.Time) string { return fmt.Sprintf("task_monday_%d_0", at.UnixNano()) }
	plan := WeekPlan{Monday: Day{Tasks: []Task{
		{ID: "tpl", Title: "Template", TemplateID: "t1"},
		{ID: id(monday.AddDate(0, 0, -30)), Title: "Stale legacy", AdHoc: true},
		{ID: id(monday.AddDate(0, 0, -3)), Title: "Planned last week", AdHoc: true},
		{ID: id(monday.AddDate(0, 0, 1)), Title: "Added this week", AdHoc: true},
		{ID: "a1", Title: "No time in ID", AdHoc: true},
		{ID: fmt.Sprintf("task_%d", monday.AddDate(0, 0, -60).UnixNano()), Title: "Stale old-format", AdHoc: true},
		{ID: "a2", Title: "Right date", AdHoc: true, Date: "2026-12-14"},
		{ID: "a3", Title: "Wrong date", AdHoc: true, Date: "2026-11-16"},
	}}}
	if !pruneAdHoc(&plan, monday) {
		t.Fatal("expected pruneAdHoc to report a change")
	}
	got := map[string]Task{}
	for _, task := range plan.Monday.Tasks {
		got[task.Title] = task
	}
	for _, gone := range []string{"Stale legacy", "Stale old-format", "Wrong date"} {
		if _, ok := got[gone]; ok {
			t.Errorf("%q should have been dropped", gone)
		}
	}
	for _, kept := range []string{"Template", "Planned last week", "Added this week", "No time in ID", "Right date"} {
		if _, ok := got[kept]; !ok {
			t.Errorf("%q should have been kept", kept)
		}
	}
	for title, task := range got {
		if task.AdHoc && task.Date != "2026-12-14" {
			t.Errorf("%q should be dated 2026-12-14, got %q", title, task.Date)
		}
	}
	if got["Template"].Date != "" {
		t.Error("template copies get no date")
	}
	if pruneAdHoc(&plan, monday) {
		t.Error("a second prune should change nothing")
	}
}

func TestWeekTransitionUsesYear(t *testing.T) {
	defer func() { now = time.Now }()
	tpl := WeekPlan{Monday: Day{Tasks: []Task{{ID: "t1", Title: "Template"}}}}
	next := WeekPlan{Monday: Day{Tasks: []Task{{ID: "n1", Title: "Next", Done: true, TemplateID: "t1"}, {ID: "nx", Title: "Planned one-off", AdHoc: true}}}}
	run := func(lastYear, lastWeek int, at time.Time) AppState {
		now = func() time.Time { return at }
		stateMu.Lock()
		currentState = AppState{TemplatePlan: tpl, NextWeekPlan: next, LastWeekNum: lastWeek, LastWeekYear: lastYear}
		currentState.NextWeekPlan.Monday.Tasks = append([]Task(nil), next.Monday.Tasks...)
		stateMu.Unlock()
		checkWeekTransition()
		stateMu.RLock()
		defer stateMu.RUnlock()
		return currentState
	}

	// Exactly 52 weeks later has the same week number: still a new week.
	st := run(2025, 51, time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local))
	if st.LastWeekYear != 2026 || st.LastWeekNum != 51 {
		t.Errorf("expected 2026-W51, got %d-W%d", st.LastWeekYear, st.LastWeekNum)
	}
	if len(st.WeekPlan.Monday.Tasks) != 1 || st.WeekPlan.Monday.Tasks[0].Title != "Template" {
		t.Errorf("a year later both weeks should be fresh, got %+v", st.WeekPlan.Monday.Tasks)
	}

	// 2026 has a week 53, so W52 -> 2027-W01 is two weeks: fresh, not a shift.
	st = run(2026, 52, time.Date(2027, 1, 4, 12, 0, 0, 0, time.Local))
	if len(st.WeekPlan.Monday.Tasks) != 1 || st.WeekPlan.Monday.Tasks[0].Title != "Template" {
		t.Errorf("W52 -> W01 over a week 53 should be fresh, got %+v", st.WeekPlan.Monday.Tasks)
	}

	// W53 -> 2027-W01 is one week: next week moves forward, not done, one-off dated.
	st = run(2026, 53, time.Date(2027, 1, 4, 12, 0, 0, 0, time.Local))
	if len(st.WeekPlan.Monday.Tasks) != 2 {
		t.Fatalf("W53 -> W01 should shift next week, got %+v", st.WeekPlan.Monday.Tasks)
	}
	for _, task := range st.WeekPlan.Monday.Tasks {
		if task.Done {
			t.Errorf("%q should start the week not done", task.Title)
		}
		if task.AdHoc && task.Date != "2027-01-04" {
			t.Errorf("one-off should be dated 2027-01-04, got %q", task.Date)
		}
	}

	// A file without a year whose week number is past today's is last year's.
	st = run(0, 52, time.Date(2027, 1, 4, 12, 0, 0, 0, time.Local))
	if st.LastWeekYear != 2027 || len(st.WeekPlan.Monday.Tasks) != 1 {
		t.Errorf("2026-W52 -> 2027-W01 should be fresh, got year %d and %+v", st.LastWeekYear, st.WeekPlan.Monday.Tasks)
	}
}

func TestAddQuickTaskDatesAdHoc(t *testing.T) {
	defer func() { now = time.Now }()
	now = func() time.Time { return time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local) }
	currentState = AppState{}
	if task, _ := addQuickTask("wednesday", "", "Cake", "default", "current", false); task.Date != "2026-12-16" {
		t.Errorf("this week's Wednesday should be 2026-12-16, got %q", task.Date)
	}
	if task, _ := addQuickTask("monday", "", "Dentist", "default", "next", false); task.Date != "2026-12-21" {
		t.Errorf("next week's Monday should be 2026-12-21, got %q", task.Date)
	}
	if task, _ := addQuickTask("monday", "", "Read", "default", "current", true); task.Date != "" {
		t.Errorf("recurring tasks get no date, got %q", task.Date)
	}
}

func TestLoadNormalizesStoredTimes(t *testing.T) {
	testPath := filepath.Join(t.TempDir(), "plan.json")
	content := `{
		"settings": {"language": "da"},
		"week_plan": {"tuesday": {"tasks": [
			{"id": "a", "title": "Hjl", "time": "06:26"},
			{"id": "b", "title": "Børste tænder", "time": "0645"},
			{"id": "c", "title": "Morgen", "time": "5"},
			{"id": "d", "title": "Odd", "time": "nu"}
		]}},
		"template_plan": {"tuesday": {"tasks": [
			{"id": "t1", "title": "Børste tænder", "time": "0645"}
		]}}
	}`
	if err := os.WriteFile(testPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	oldPath := planPath
	planPath = testPath
	defer func() { planPath = oldPath }()

	if err := loadPlan(); err != nil {
		t.Fatalf("loadPlan: %v", err)
	}
	stateMu.RLock()
	defer stateMu.RUnlock()

	var got []string
	for _, task := range currentState.WeekPlan.Tuesday.Tasks {
		got = append(got, task.ID+"="+task.Time)
	}
	want := []string{"c=05:00", "a=06:26", "b=06:45", "d=nu"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("week times = %v, want %v", got, want)
	}
	if tpl := currentState.TemplatePlan.Tuesday.Tasks[0].Time; tpl != "06:45" {
		t.Errorf("template time = %q, want 06:45", tpl)
	}
	if id := currentState.WeekPlan.Tuesday.Tasks[2].TemplateID; id != "t1" {
		t.Errorf("week copy linked to %q, want t1", id)
	}
}

func TestNormalizeTheme(t *testing.T) {
	for in, want := range map[string]string{"": "auto", "auto": "auto", "light": "light", "dark": "dark", "Dark": "auto", "blue": "auto"} {
		if got := normalizeTheme(in); got != want {
			t.Errorf("normalizeTheme(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestThemeOnEveryPage checks that every page puts the theme setting on <html>
// for the CSS, and that the settings page selects the saved theme.
func TestThemeOnEveryPage(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": func(key string) int { return getDayIndex(key) },
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "Jun 29" },
	}
	for _, theme := range []string{"auto", "light", "dark"} {
		data := TemplateData{
			Language: "en",
			Trans:    translations["en"],
			State:    AppState{Settings: Settings{Language: "en", Theme: theme}},
		}
		for _, page := range []string{"dashboard.html", "settings.html", "manage_templates.html"} {
			tmpl, err := parsePage(page, funcMap)
			if err != nil {
				t.Fatalf("parse %s: %v", page, err)
			}
			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, data); err != nil {
				t.Fatalf("execute %s (%s): %v", page, theme, err)
			}
			out := buf.String()
			if want := `<html lang="en" data-theme="` + theme + `">`; !strings.Contains(out, want) {
				t.Errorf("%s: missing %q", page, want)
			}
			if page == "settings.html" {
				if want := `<option value="` + theme + `" selected>`; !strings.Contains(out, want) {
					t.Errorf("settings.html: theme %q is not selected", theme)
				}
			}
		}
	}
}

// TestInPlaceFallbackIsRemembered checks that once plan.json can't be saved
// through a temp file, later saves write in place directly and the reason is
// logged only once.
func TestInPlaceFallbackIsRemembered(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions, so the in-place fallback can't be forced")
	}
	dir := t.TempDir()
	testPath := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(testPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0755)

	oldPath := planPath
	planPath = testPath
	defer func() { planPath = oldPath; writeInPlace = false; backupsOff = false }()
	var logs bytes.Buffer
	oldOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(oldOutput)

	if err := loadPlan(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := savePlanAtomic(); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(logs.String(), "can't be saved atomically"); n != 1 {
		t.Errorf("expected the in-place fallback to be logged once, got %d times:\n%s", n, logs.String())
	}
	if !writeInPlace {
		t.Error("expected later saves to write in place")
	}
}

func TestDailyBackups(t *testing.T) {
	dir := t.TempDir()
	testPath := filepath.Join(dir, "plan.json")
	oldPath, oldNow := planPath, now
	planPath = testPath
	defer func() { planPath, now = oldPath, oldNow }()

	day := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	now = func() time.Time { return day }
	if err := loadPlan(); err != nil {
		t.Fatal(err)
	}
	// Ten days with two saves each: one backup per day, only the newest kept.
	for i := 0; i < 10; i++ {
		day = time.Date(2026, 12, 1+i, 10, 0, 0, 0, time.Local)
		for j := 0; j < 2; j++ {
			if err := savePlanAtomic(); err != nil {
				t.Fatal(err)
			}
		}
	}
	backups := listBackups()
	if len(backups) != backupsKept {
		t.Fatalf("expected %d backups, got %v", backupsKept, backups)
	}
	if !strings.HasSuffix(backups[0], "2026-12-10") || !strings.HasSuffix(backups[len(backups)-1], "2026-12-04") {
		t.Errorf("expected the newest backups (12-10 to 12-04), got %v", backups)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(leftovers) != 0 {
		t.Errorf("expected no temp files left, got %v", leftovers)
	}
}

func TestLoadPlanRestoresFromBackup(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "half written": `{"settings": {"lang`} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			testPath := filepath.Join(dir, "plan.json")
			oldPath := planPath
			planPath = testPath
			defer func() { planPath = oldPath }()

			if err := os.WriteFile(testPath+".backup-2026-12-01", []byte(`{"settings": {"language": "da"}}`), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(testPath+".backup-2026-12-02", []byte(`{"settings": {"language": "en"}}`), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(testPath, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
			if err := loadPlan(); err != nil {
				t.Fatalf("expected loadPlan to restore the backup, got %v", err)
			}
			stateMu.RLock()
			lang := currentState.Settings.Language
			stateMu.RUnlock()
			if lang != "en" {
				t.Errorf("expected the newest backup (language en) to be restored, got %q", lang)
			}
			stateMu.Lock()
			from := restoredFrom
			restoredFrom = ""
			stateMu.Unlock()
			if from != "2026-12-02" {
				t.Errorf("expected the restore notice to name the 2026-12-02 backup, got %q", from)
			}
			var check AppState
			saved, _ := os.ReadFile(testPath)
			if err := json.Unmarshal(saved, &check); err != nil || check.Settings.Language != "en" {
				t.Errorf("expected plan.json rewritten from the backup, got %q (%v)", saved, err)
			}
		})
	}
}

func TestDashboardRestoreNotice(t *testing.T) {
	funcMap := template.FuncMap{
		"getDayName":  func(day Day, lang string) string { return day.GetName(lang) },
		"getDayIndex": getDayIndex,
		"getDayDate":  func(key string, lang string, offsetDays int) string { return "1. jan" },
	}
	tmpl, err := parsePage("dashboard.html", funcMap)
	if err != nil {
		t.Fatalf("Failed to parse dashboard.html: %v", err)
	}
	week := namedWeek("this")
	for _, lang := range []string{"da", "en"} {
		td := TemplateData{
			Language: lang, Trans: translations[lang], CurrentDay: "monday",
			State: AppState{Settings: Settings{Language: lang}, WeekPlan: week, NextWeekPlan: namedWeek("next")},
			Weeks: []WeekRenderData{{TargetKey: "current", Title: "x", Plan: week, IsCurrent: true, WeekNum: 40}},
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, td); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), "restore-notice") {
			t.Errorf("%s: expected no restore notice without a restore", lang)
		}

		td.RestoredFrom = formatBackupDate("2026-12-14", lang)
		buf.Reset()
		if err := tmpl.Execute(&buf, td); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		want := map[string]string{"da": "14. dec 2026", "en": "December 14, 2026"}[lang]
		if strings.Contains(out, "docker") || strings.Contains(out, "podman") {
			t.Errorf("%s: expected the restore notice not to name docker or podman", lang)
		}
		for _, s := range []string{`class="restore-notice"`, want, translations[lang]["restore_notice_causes"], translations[lang]["restore_notice_issue"], `href="https://github.com/baqqer/Ugeplanen/issues/new"`, ">github.com/baqqer/Ugeplanen/issues</a>", `action="/dismiss-restore-notice"`} {
			if !strings.Contains(out, s) {
				t.Errorf("%s: expected the restore notice to contain %q", lang, s)
			}
		}
	}
}

func TestHostAllowed(t *testing.T) {
	extra := parseAllowedHosts(" Plan.Example.com ,, other.example.org. ")
	if len(extra) != 2 || extra[0] != "plan.example.com" || extra[1] != "other.example.org" {
		t.Fatalf("parseAllowedHosts = %q", extra)
	}
	cases := []struct {
		host string
		want bool
	}{
		{"", true},
		{"192.168.1.20:9000", true},
		{"192.168.1.20", true},
		{"[fe80::1]:9000", true},
		{"[::1]", true},
		{"localhost:9000", true},
		{"LOCALHOST", true},
		{"ugeplanen:9000", true},
		{"nas", true},
		{"ugeplanen.local:9000", true},
		{"tablet.lan", true},
		{"plan.home.arpa", true},
		{"plan.internal", true},
		{"app.localhost", true},
		{"plan.example.com:9000", true},
		{"PLAN.EXAMPLE.COM.", true},
		{"other.example.org", true},
		{"attacker.example", false},
		{"evil.com:9000", false},
		{"192.168.1.20.nip.io", false},
		{"sub.plan.example.com", false},
	}
	for _, c := range cases {
		if got := hostAllowed(c.host, extra); got != c.want {
			t.Errorf("hostAllowed(%q) = %v, want %v", c.host, got, c.want)
		}
	}
	if !hostAllowed("anything.example.net", []string{"*"}) {
		t.Error(`ALLOWED_HOSTS="*" should allow any host`)
	}
}

func TestSecurityMiddleware(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	})
	h := securityMiddleware(next, parseAllowedHosts("plan.example.com"))

	const body = `{"day":"monday","title":"x"}`
	cases := []struct {
		name    string
		method  string
		path    string
		host    string
		headers map[string]string
		want    int
	}{
		{"dashboard by IP", "GET", "/", "192.168.1.20:9000", nil, http.StatusOK},
		{"API from own page", "POST", "/api/add-task", "192.168.1.20:9000",
			map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "same-origin", "Origin": "http://192.168.1.20:9000"}, http.StatusOK},
		{"JSON with charset", "POST", "/api/add-task", "192.168.1.20:9000",
			map[string]string{"Content-Type": "application/json; charset=utf-8"}, http.StatusOK},
		{"script without browser headers", "POST", "/api/save", "localhost:9000",
			map[string]string{"Content-Type": "application/json"}, http.StatusOK},
		{"form post from own page", "POST", "/reset-week", "192.168.1.20:9000",
			map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"allowed extra host", "POST", "/api/add-task", "plan.example.com",
			map[string]string{"Content-Type": "application/json", "Origin": "https://plan.example.com", "Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"cross-site text/plain", "POST", "/api/add-task", "192.168.1.20:9000",
			map[string]string{"Content-Type": "text/plain", "Origin": "http://evil.example"}, http.StatusForbidden},
		{"text/plain from own page", "POST", "/api/add-task", "192.168.1.20:9000",
			map[string]string{"Content-Type": "text/plain", "Sec-Fetch-Site": "same-origin"}, http.StatusUnsupportedMediaType},
		{"API without content type", "POST", "/api/save-template", "192.168.1.20:9000", nil, http.StatusUnsupportedMediaType},
		{"cross-site JSON", "POST", "/api/save", "192.168.1.20:9000",
			map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site", "Origin": "http://evil.example"}, http.StatusForbidden},
		{"cross-site form post", "POST", "/reset-week", "192.168.1.20:9000",
			map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"old browser, foreign Origin", "POST", "/reset-week", "192.168.1.20:9000",
			map[string]string{"Origin": "http://evil.example"}, http.StatusForbidden},
		{"DNS rebinding read", "GET", "/api/get-template", "attacker.example", nil, http.StatusMisdirectedRequest},
		{"DNS rebinding write", "POST", "/api/add-task", "attacker.example:9000",
			map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, http.StatusMisdirectedRequest},
	}
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reached = false
			req := httptest.NewRequest(c.method, c.path, strings.NewReader(body))
			req.Host = c.host
			for k, v := range c.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, c.want, strings.TrimSpace(rec.Body.String()))
			}
			if reached != (c.want == http.StatusOK) {
				t.Errorf("handler reached = %v with status %d", reached, rec.Code)
			}
		})
	}
}

func TestInputLimits(t *testing.T) {
	if titleTooLong(strings.Repeat("æ", maxTitleLen)) {
		t.Error("a title of exactly maxTitleLen characters should be allowed")
	}
	if !titleTooLong(strings.Repeat("a", maxTitleLen+1)) {
		t.Error("a title over maxTitleLen should be too long")
	}

	var tpl WeekPlan
	if msg := checkTemplateLimits(&tpl); msg != "" {
		t.Errorf("empty template refused: %s", msg)
	}
	tpl.Monday.Tasks = []Task{{Title: strings.Repeat("x", maxTitleLen+1)}}
	if checkTemplateLimits(&tpl) == "" {
		t.Error("expected a long template title to be refused")
	}
	tpl.Monday.Tasks = make([]Task, maxTasksPerDay+1)
	if checkTemplateLimits(&tpl) == "" {
		t.Error("expected too many template tasks on one day to be refused")
	}
	tpl.Monday.Tasks = nil
	tpl.Friday.DayNameEn = strings.Repeat("F", maxDayNameLen+1)
	if checkTemplateLimits(&tpl) == "" {
		t.Error("expected a long day name to be refused")
	}

	// A full day takes no more tasks; other days still do.
	stateMu.Lock()
	currentState = AppState{}
	currentState.WeekPlan.Monday.Tasks = make([]Task, maxTasksPerDay)
	stateMu.Unlock()
	if _, ok := addQuickTask("monday", "", "One too many", "default", "current", false); ok {
		t.Error("expected a full day to refuse a new task")
	}
	if _, ok := addQuickTask("monday", "", "Recurring", "default", "current", true); ok {
		t.Error("expected a recurring task to be refused when this week's day is full")
	}
	if _, ok := addQuickTask("tuesday", "", "Fine", "default", "current", false); !ok {
		t.Error("expected a day with room to take a task")
	}
	stateMu.RLock()
	tplTasks := len(currentState.TemplatePlan.Monday.Tasks)
	stateMu.RUnlock()
	if tplTasks != 0 {
		t.Errorf("a refused recurring task still reached the template (%d tasks)", tplTasks)
	}

	// The forms limit titles to the same length as the server.
	for _, page := range []string{"templates/dashboard.html", "templates/manage_templates.html"} {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf(`maxlength="%d"`, maxTitleLen); strings.Count(string(b), want) != 2 {
			t.Errorf("%s: expected 2 title fields with %s", page, want)
		}
	}
}

func TestSecurityHeadersAndBodyLimit(t *testing.T) {
	var readErr error
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})
	h := securityMiddleware(next, nil)
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)

	for _, host := range []string{"192.168.1.20:9000", "attacker.example"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = host
		h.ServeHTTP(rec, req)
		for k, want := range map[string]string{
			"X-Frame-Options":        "DENY",
			"X-Content-Type-Options": "nosniff",
			"Referrer-Policy":        "same-origin",
		} {
			if got := rec.Header().Get(k); got != want {
				t.Errorf("host %s: %s = %q, want %q", host, k, got, want)
			}
		}
		csp := rec.Header().Get("Content-Security-Policy")
		for _, part := range []string{"script-src 'self'", "style-src 'self'", "frame-ancestors 'none'", "form-action 'self'"} {
			if !strings.Contains(csp, part) {
				t.Errorf("host %s: CSP %q lacks %q", host, csp, part)
			}
		}
	}

	// A body over maxBodyBytes can't be read whole.
	big := strings.NewReader(`{"title":"` + strings.Repeat("a", maxBodyBytes) + `"}`)
	req := httptest.NewRequest("POST", "/api/add-task", big)
	req.Host = "localhost:9000"
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(httptest.NewRecorder(), req)
	var tooLarge *http.MaxBytesError
	if !errors.As(readErr, &tooLarge) {
		t.Errorf("expected a MaxBytesError for a big body, got %v", readErr)
	}
	readErr = nil
	req = httptest.NewRequest("POST", "/api/add-task", strings.NewReader(`{"title":"ok"}`))
	req.Host = "localhost:9000"
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if readErr != nil {
		t.Errorf("small body: %v", readErr)
	}
}

func TestNoInlineStylesOrScripts(t *testing.T) {
	// The CSP allows no inline style attributes, <style> blocks, inline
	// scripts or event handler attributes, so the pages must not use them.
	bad := regexp.MustCompile(`(?i)\sstyle="|<style|<script>|\son[a-z]+="`)
	pages, _ := filepath.Glob("templates/*.html")
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		if m := bad.Find(b); m != nil {
			t.Errorf("%s uses %q, which the Content-Security-Policy blocks", page, m)
		}
	}
}

func TestLocalRedirect(t *testing.T) {
	cases := map[string]string{
		"":                                   "/",
		"http://192.168.1.20:9000/settings":  "/settings",
		"http://192.168.1.20:9000/?a=1&b=2":  "/?a=1&b=2",
		"http://192.168.1.20:9000":           "/",
		"https://evil.example/":              "/",
		"https://evil.example/phish?x=1":     "/phish?x=1",
		"http://192.168.1.20:9000//evil.com": "/",
		"http://192.168.1.20:9000/\\evil":    "/",
		"javascript:alert(1)":                "/",
		"%zz":                                "/",
	}
	for in, want := range cases {
		if got := localRedirect(in); got != want {
			t.Errorf("localRedirect(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoDirListing(t *testing.T) {
	h := http.StripPrefix("/static/", noDirListing(http.FileServer(http.Dir("./static"))))
	for path, want := range map[string]int{
		"/static/":              http.StatusNotFound,
		"/static/css/":          http.StatusNotFound,
		"/static/css/style.css": http.StatusOK,
		"/static/js/app.js":     http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestNewServerTimeouts(t *testing.T) {
	srv := newServer(":0", http.NotFoundHandler())
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 || srv.MaxHeaderBytes <= 0 {
		t.Errorf("server is missing a timeout or header limit: %+v", srv)
	}
}

// captureLog runs f at the given log level and returns what it logged.
func captureLog(t *testing.T, level int, f func()) string {
	t.Helper()
	var buf bytes.Buffer
	oldOut, oldLevel := log.Writer(), logLevel
	log.SetOutput(&buf)
	logLevel = level
	defer func() { log.SetOutput(oldOut); logLevel = oldLevel }()
	f()
	return buf.String()
}

func TestParseLogLevel(t *testing.T) {
	cases := []struct {
		in    string
		level int
		ok    bool
	}{
		{"", levelInfo, true},
		{"info", levelInfo, true},
		{"DEBUG", levelDebug, true},
		{" verbose ", levelDebug, true},
		{"warn", levelWarn, true},
		{"warning", levelWarn, true},
		{"error", levelError, true},
		{"loud", levelInfo, false},
	}
	for _, c := range cases {
		level, ok := parseLogLevel(c.in)
		if level != c.level || ok != c.ok {
			t.Errorf("parseLogLevel(%q) = %d, %v; want %d, %v", c.in, level, ok, c.level, c.ok)
		}
	}
}

func TestLogLevelsFilter(t *testing.T) {
	logAll := func() {
		logDebug("d-line")
		logInfo("i-line")
		logWarn("w-line")
		logError("e-line")
	}
	want := map[int][]string{
		levelDebug: {"Debug: d-line", "i-line", "w-line", "e-line"},
		levelInfo:  {"i-line", "w-line", "e-line"},
		levelWarn:  {"w-line", "e-line"},
		levelError: {"e-line"},
	}
	for level, lines := range want {
		out := captureLog(t, level, logAll)
		if n := strings.Count(out, "\n"); n != len(lines) {
			t.Errorf("level %s logged %d lines, want %d:\n%s", logLevelNames[level], n, len(lines), out)
		}
		for _, l := range lines {
			if !strings.Contains(out, l) {
				t.Errorf("level %s: missing %q in:\n%s", logLevelNames[level], l, out)
			}
		}
	}
}

func TestEditTaskLogsAtDebug(t *testing.T) {
	stateMu.Lock()
	oldState := currentState
	currentState = AppState{}
	currentState.WeekPlan.Monday.Tasks = []Task{{ID: "a", Title: "Water plants", Time: "08:00", Color: "green"}}
	stateMu.Unlock()
	defer func() { stateMu.Lock(); currentState = oldState; stateMu.Unlock() }()

	out := captureLog(t, levelDebug, func() {
		editTask("monday", "current", "a", false, TaskEdit{Title: "Water flowers", Time: "09:00", Color: "blue"})
	})
	if !strings.Contains(out, `"Water plants"`) || !strings.Contains(out, `"Water flowers"`) || !strings.Contains(out, "this week") {
		t.Errorf("edit log = %q", out)
	}
	if out := captureLog(t, levelInfo, func() { editTask("monday", "current", "a", true, TaskEdit{}) }); out != "" {
		t.Errorf("delete logged at info level: %q", out)
	}
}

func TestChangedSettings(t *testing.T) {
	old := Settings{Language: "en", DaysShown: 0, MotivationMessages: []string{strings.Repeat("x", 300)}}
	new := old
	new.Language = "da"
	new.DaysShown = 3
	got := changedSettings(old, new)
	want := []string{`days_shown=3`, `language="da"`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("changedSettings = %v, want %v", got, want)
	}
	new.MotivationMessages = []string{strings.Repeat("y", 300)}
	got = changedSettings(old, new)
	for _, c := range got {
		if strings.HasPrefix(c, "motivation_messages=") && utf8Len(c) > 150 {
			t.Errorf("long value not shortened: %d runes", utf8Len(c))
		}
	}
}

func utf8Len(s string) int { return len([]rune(s)) }

func TestTemplateChanges(t *testing.T) {
	var old, new WeekPlan
	old.Monday.Tasks = []Task{{ID: "1", Title: "A"}, {ID: "2", Title: "B"}, {ID: "3", Title: "C"}}
	new.Monday.Tasks = []Task{{ID: "1", Title: "A"}, {ID: "2", Title: "B2"}, {ID: "4", Title: "D"}}
	new.Tuesday.Tasks = []Task{{ID: "5", Title: "E"}}
	added, changed, removed := templateChanges(old, new)
	if added != 2 || changed != 1 || removed != 1 {
		t.Errorf("templateChanges = %d added, %d changed, %d removed; want 2, 1, 1", added, changed, removed)
	}
}

func TestMotivationLogsPickAtDebug(t *testing.T) {
	td := TemplateData{Language: "en", State: AppState{Settings: Settings{MotivationEnabled: true, MotivationMode: "own", MotivationMessages: []string{"Keep going"}}}}
	out := captureLog(t, levelDebug, func() { td.Motivation() })
	if !strings.Contains(out, `"Keep going"`) {
		t.Errorf("motivation log = %q", out)
	}
	if out := captureLog(t, levelInfo, func() { td.Motivation() }); out != "" {
		t.Errorf("motivation logged at info level: %q", out)
	}
}

func TestEmojiFontFace(t *testing.T) {
	// Symbols like ☀ ❤ ✂ are color emoji on phones but black text glyphs in
	// desktop fonts. style.css maps emoji code points to the device's color
	// emoji font first, and must leave digits, #, *, ©, ® and ™ to the text
	// font (times and the footer would otherwise turn into emoji).
	b, err := os.ReadFile("static/css/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	// The bundled fallback font must be next, for emoji newer than the
	// device's own font, and must exist.
	if !strings.Contains(css, `--font: "Ugeplanen Emoji", "Ugeplanen Emoji Fallback",`) {
		t.Error(`--font must start with "Ugeplanen Emoji", "Ugeplanen Emoji Fallback"`)
	}
	if _, err := os.Stat("static/fonts/noto-color-emoji.woff2"); err != nil {
		t.Error(err)
	}
	faces := regexp.MustCompile(`(?s)font-family: "Ugeplanen Emoji(?: Fallback)?";.*?unicode-range:([^;]*);`).FindAllStringSubmatch(css, -1)
	if len(faces) != 2 {
		t.Fatalf("found %d emoji faces with a unicode-range, want 2", len(faces))
	}
	var ranges [][]string
	for _, f := range faces {
		ranges = append(ranges, regexp.MustCompile(`U\+([0-9A-F]+)(?:-([0-9A-F]+))?`).FindAllStringSubmatch(f[1], -1)...)
	}
	for _, r := range ranges {
		var lo, hi int
		fmt.Sscanf(r[1], "%X", &lo)
		hi = lo
		if r[2] != "" {
			fmt.Sscanf(r[2], "%X", &hi)
		}
		for _, c := range []int{'#', '*', '0', '9', 0xA9, 0xAE, 0x2122, 0x2190, 0xD7} {
			if c >= lo && c <= hi {
				t.Errorf("unicode-range %s covers %q, which must stay in the text font", r[0], rune(c))
			}
		}
	}
}
