package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"math/rand/v2"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Task represents a single duty/task in a day.
type Task struct {
	ID    string `json:"id"`
	Time  string `json:"time"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
	Color string `json:"color"`           // "default", "red", "green", "blue", "yellow", "purple"
	AdHoc bool   `json:"adhoc,omitempty"` // Is this an ad-hoc task added on the fly?
	// Date is the day ("2006-01-02") an ad-hoc task belongs to. An ad-hoc task
	// only ever shows on that day; pruneAdHoc drops it from any other week.
	Date string `json:"date,omitempty"`
	// TemplateID links a week's copy of a template task to the template task it
	// came from, so saving the template can update the copy in place.
	TemplateID string `json:"template_id,omitempty"`
}

// Day represents a single day of the week containing its tasks.
type Day struct {
	DayNameDa string `json:"day_name_da"`
	DayNameEn string `json:"day_name_en"`
	Tasks     []Task `json:"tasks"`
}

// GetName returns the translated day name.
func (d Day) GetName(lang string) string {
	if lang == "en" {
		return d.DayNameEn
	}
	return d.DayNameDa
}

// ShortName returns the first three letters of the translated day name
// ("Man", "Lør", "Wed"), used when the week is shown in narrow columns.
func (d Day) ShortName(lang string) string {
	r := []rune(d.GetName(lang))
	if len(r) > 3 {
		r = r[:3]
	}
	return string(r)
}

// DayByKey returns the day for a lowercase key ("monday"…"sunday"), or nil.
func (wp *WeekPlan) DayByKey(key string) *Day {
	switch key {
	case "monday":
		return &wp.Monday
	case "tuesday":
		return &wp.Tuesday
	case "wednesday":
		return &wp.Wednesday
	case "thursday":
		return &wp.Thursday
	case "friday":
		return &wp.Friday
	case "saturday":
		return &wp.Saturday
	case "sunday":
		return &wp.Sunday
	}
	return nil
}

// WeekPlan holds the seven days of the week.
type WeekPlan struct {
	Monday    Day `json:"monday"`
	Tuesday   Day `json:"tuesday"`
	Wednesday Day `json:"wednesday"`
	Thursday  Day `json:"thursday"`
	Friday    Day `json:"friday"`
	Saturday  Day `json:"saturday"`
	Sunday    Day `json:"sunday"`
}

// DayWithKey pairs a JSON key with Day data to maintain order in templates.
type DayWithKey struct {
	Key string
	Day Day
}

// Days returns a slice of days ordered from Monday to Sunday.
func (wp WeekPlan) Days() []DayWithKey {
	return []DayWithKey{
		{Key: "monday", Day: wp.Monday},
		{Key: "tuesday", Day: wp.Tuesday},
		{Key: "wednesday", Day: wp.Wednesday},
		{Key: "thursday", Day: wp.Thursday},
		{Key: "friday", Day: wp.Friday},
		{Key: "saturday", Day: wp.Saturday},
		{Key: "sunday", Day: wp.Sunday},
	}
}

// Settings stores user configuration like language and layouts.
type Settings struct {
	Language       string `json:"language"`         // "da" or "en"
	Theme          string `json:"theme"`            // "auto" (follow the device), "light" or "dark"
	DesktopLayout  string `json:"desktop_layout"`   // "horizontal" or "vertical"
	MobileLayout   string `json:"mobile_layout"`    // "horizontal" or "vertical"; unused since phones and tablets got the swipe view, kept so old files round-trip
	ShowPassedDays bool   `json:"show_passed_days"` // true or false
	HighlightToday bool   `json:"highlight_today"`  // true or false
	ShowDates      bool   `json:"show_dates"`       // true or false
	ShowWeekNumber bool   `json:"show_week_number"` // true or false
	DaysShown      int    `json:"days_shown"`       // 0 = this week and next week; 1-7 = that many days starting today
	// CompletionWidgets lists the completion widgets shown at the top of the
	// dashboard: "all" and/or any of taskColors. Empty shows none.
	CompletionWidgets   []string `json:"completion_widgets"`
	WidgetsIncludeAdHoc bool     `json:"widgets_include_adhoc"` // true or false (one-off tasks count in the completion widgets)
	MotivationEnabled   bool     `json:"motivation_enabled"`    // true or false (show motivational messages in the dashboard header)
	MotivationMode      string   `json:"motivation_mode"`       // "mix" (own and built-in messages) or "own" (only own messages)
	MotivationMessages  []string `json:"motivation_messages"`   // the user's own motivational messages
}

// maxDaysShown is the largest rolling day count. Seven days from any weekday
// always fit within this week and next week, which are the two weeks stored.
const maxDaysShown = 7

// clampDaysShown keeps DaysShown within 0..maxDaysShown.
func clampDaysShown(n int) int {
	if n < 0 {
		return 0
	}
	if n > maxDaysShown {
		return maxDaysShown
	}
	return n
}

// AppState represents the complete plan.json data structure.
type AppState struct {
	Settings     Settings `json:"settings"`
	WeekPlan     WeekPlan `json:"week_plan"`
	NextWeekPlan WeekPlan `json:"next_week_plan"`
	TemplatePlan WeekPlan `json:"template_plan"`
	LastWeekNum  int      `json:"last_week_num"`  // ISO week number of WeekPlan
	LastWeekYear int      `json:"last_week_year"` // ISO year of WeekPlan (0 in files saved before it existed)
}

// now is time.Now, swappable in tests.
var now = time.Now

// mondayOf returns local midnight on the Monday of t's ISO week.
func mondayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, t.Location())
	wd := int(day.Weekday())
	if wd == 0 {
		wd = 7
	}
	return day.AddDate(0, 0, 1-wd)
}

// isoWeekMonday returns local midnight on the Monday of ISO week (year, week).
func isoWeekMonday(year, week int, loc *time.Location) time.Time {
	// January 4th is always in ISO week 1.
	return mondayOf(time.Date(year, 1, 4, 0, 0, 0, 0, loc)).AddDate(0, 0, (week-1)*7)
}

// weeksBetween counts whole weeks from Monday a to Monday b (DST-safe).
func weeksBetween(a, b time.Time) int {
	return int(math.Round(b.Sub(a).Hours() / (24 * 7)))
}

// pruneAdHoc keeps each ad-hoc task in plan only if it belongs to the week
// starting on monday, on the day it is filed under. A task with a date is kept
// only on that exact date. A task saved before dates existed is dated from the
// creation time in its ID (see taskCreated): an ad-hoc task can only
// be added during its own week or the week before, so one created earlier is
// left over from an older week and is dropped. A task whose ID holds no time
// is kept and dated to its day. It reports whether anything changed.
func pruneAdHoc(plan *WeekPlan, monday time.Time) bool {
	changed := false
	for i, d := range plan.Days() {
		day := plan.DayByKey(d.Key)
		date := monday.AddDate(0, 0, i).Format("2006-01-02")
		kept := day.Tasks[:0]
		for _, t := range day.Tasks {
			if t.AdHoc {
				if t.Date == "" {
					if created, ok := taskCreated(t.ID); ok && (created.Before(monday.AddDate(0, 0, -7)) || !created.Before(monday.AddDate(0, 0, 7))) {
						changed = true
						continue
					}
					t.Date = date
					changed = true
				} else if t.Date != date {
					changed = true
					continue
				}
			}
			kept = append(kept, t)
		}
		day.Tasks = kept
	}
	return changed
}

// taskCreated reads the creation time from a dashboard task ID: today's
// "task_<day>_<unixnano>_<i>", or "task_<unixnano>" from older versions.
func taskCreated(id string) (time.Time, bool) {
	parts := strings.Split(id, "_")
	var field string
	switch {
	case len(parts) == 4 && parts[0] == "task":
		field = parts[2]
	case len(parts) == 2 && parts[0] == "task":
		field = parts[1]
	default:
		return time.Time{}, false
	}
	ns, err := strconv.ParseInt(field, 10, 64)
	if err != nil || ns < 1e18 {
		return time.Time{}, false
	}
	return time.Unix(0, ns), true
}

// version is the build version. Release builds set it with
// -ldflags "-X main.version=<tag>"; local builds report "dev".
var version = "dev"

var (
	currentState AppState
	stateMu      sync.RWMutex
	planPath     = "plan.json"
	// saveMu serializes savePlanAtomic, so two requests never write plan.json
	// at the same time and the newest state is always the one written last.
	saveMu sync.Mutex
	// writeInPlace is set (under saveMu) once plan.json turns out not to be
	// replaceable by rename, e.g. on a single-file bind mount. Later saves then
	// write in place straight away instead of retrying a temp file every time.
	writeInPlace bool
	// restoredFrom is the date (2006-01-02) of the backup plan.json was
	// restored from at startup, shown on the dashboard until someone closes
	// the notice. Empty when there was no restore. Guarded by stateMu.
	restoredFrom string
)

func init() {
	if envPath := os.Getenv("PLAN_PATH"); envPath != "" {
		planPath = envPath
	}
}

// UI Translations
var translations = map[string]map[string]string{
	"da": {
		"title":                      "Ugeplanen",
		"edit_plan":                  "Rediger Ugeplan",
		"back_to_dashboard":          "Tilbage til Dashboard",
		"save":                       "Gem ugeplan",
		"save_settings":              "Gem indstillinger",
		"add_task":                   "Tilføj Opgave",
		"add":                        "Tilføj",
		"add_task_every":             "Tilføj opgave hver %s",
		"add_task_this_day":          "Tilføj opgave til denne dag",
		"every_day":                  "Hver %s",
		"only_this_day":              "Kun denne dag",
		"task_kind":                  "Hvor ofte",
		"time_optional":              "Tid (valgfri)",
		"invalid_time":               "Ugyldigt tidspunkt. Skriv fx 8:30 eller 17:00.",
		"clear_time":                 "Fjern tid",
		"edit_tasks":                 "Rediger dagens opgaver",
		"save_short":                 "Gem",
		"delete":                     "Slet",
		"time":                       "Tid",
		"task":                       "Opgave",
		"done":                       "Udført",
		"no_tasks":                   "Ingen opgaver for denne dag.",
		"toggle_lang":                "English",
		"language_label":             "Sprog",
		"theme_label":                "Farvetema",
		"theme_auto":                 "Automatisk (følg enheden)",
		"theme_light":                "Lyst",
		"theme_dark":                 "Mørkt",
		"other_lang_code":            "en",
		"day":                        "Dag",
		"actions":                    "Handlinger",
		"save_success":               "Ugeplanen blev gemt succesfuldt!",
		"restore_notice_title":       "Ugeplanen er gendannet fra en sikkerhedskopi",
		"restore_notice_text":        "plan.json var tom eller indeholdt ugyldig JSON, da serveren startede. Ugeplanen har gendannet den fra sikkerhedskopien fra %s, så ændringer lavet efter den dag kan mangle.",
		"restore_notice_causes":      "Det skyldes typisk strømsvigt eller nedlukning af serveren under en gemning. Andre mulige årsager er en fuld disk eller ændringer i filen uden for Ugeplanen.",
		"restore_notice_issue":       "Kom det bag på dig, så opret gerne en sag på GitHub og sæt serverloggen ind.",
		"restore_notice_dismiss":     "Luk",
		"confirm_discard":            "Er du sikker på, at du vil forlade siden? Ulæste ændringer vil gå tabt.",
		"today":                      "I dag",
		"apply_template":             "Hent fra skabelon",
		"save_template_success":      "Skabelonen blev gemt succesfuldt!",
		"apply_template_success":     "Skabelon hentet! Husk at gemme din ugeplan.",
		"confirm_apply":              "Dette vil overskrive dine ændringer i editoren. Vil du fortsætte?",
		"copy":                       "Kopier",
		"copy_to":                    "Kopier til...",
		"copy_target_title":          "Vælg dage at kopiere til",
		"select_all":                 "Vælg alle",
		"deselect_all":               "Fravælg alle",
		"cancel":                     "Annuller",
		"copy_success":               "Opgave kopieret!",
		"color":                      "Farve",
		"color_default":              "Standard",
		"color_red":                  "Rød",
		"color_green":                "Grøn",
		"color_blue":                 "Blå",
		"color_yellow":               "Gul",
		"color_purple":               "Lilla",
		"settings":                   "Indstillinger",
		"layout_settings_header":     "Layoutindstillinger",
		"additional_settings_header": "Flere indstillinger",
		"supported_languages_helper": "Understøttede sprog: Dansk (da) og Engelsk (en)",
		"desktop_layout_label":       "Layout på computer",
		"layout_horizontal":          "Vandret (Kolonner)",
		"layout_vertical":            "Lodret (Liste)",
		"show_passed_days_label":     "Vis denne uges dage der er passeret",
		"highlight_today_label":      "Fremhæv nuværende ugedag",
		"show_dates_label":           "Vis datoer på ugedage",
		"show_week_number_label":     "Vis ugenummer på dashboard",
		"week":                       "Uge",
		"manage_templates":           "Rediger skabelon",
		"save_template":              "Gem skabelon",
		"reset_week":                 "Nulstil uge til skabelon",
		"confirm_reset":              "Er du sikker på, at du vil nulstille denne uges plan til skabelon-skabelonen? Dine uge-specifikke tilføjelser vil gå tabt.",
		"reset_success":              "Ugen blev nulstillet succesfuldt!",
		"adhoc":                      "Ad-hoc",
		"this_week":                  "Denne uge",
		"widgets_header":             "Fremskridt",
		"widgets_hint":               "Vælg hvilke cirkler der vises øverst på forsiden. Hver viser, hvor meget af dagens opgaver der er udført, og bliver udfyldt ved 100 %.",
		"widgets_label":              "Udført i dag",
		"widget_all":                 "Alle opgaver",
		"widgets_include_adhoc":      "Medregn ad-hoc-opgaver",
		"motivation_header":          "Motivation",
		"motivation_enabled":         "Vis motiverende beskeder",
		"motivation_hint":            "En kort besked vises i toppen af forsiden og skifter af sig selv hvert 15. minut.",
		"motivation_mode_label":      "Hvilke beskeder",
		"motivation_mode_mix":        "Bland mine egne med de indbyggede",
		"motivation_mode_own":        "Kun mine egne",
		"motivation_own_label":       "Mine egne beskeder",
		"motivation_own_hint":        "Én besked pr. linje.",
		"motivation_own_placeholder": "Fx: Husk at drikke vand!",
		"motivation_label":           "Motiverende besked",
		"next_week":                  "Næste uge",
		"confirm_delete_adhoc":       "Vil du slette denne opgave?",
		"reset_week_button":          "Nulstil denne uge",
		"reset_week_hint":            "Opgaverne fra skabelonen starter forfra som ikke klaret, og ændringer på ugens dage forsvinder. Engangsopgaver bliver.",
		"confirm_reset_week":         "Vil du nulstille denne uge?",
		"back":                       "Tilbage",
		"days_shown_label":           "Dage på oversigten",
		"days_shown_weeks":           "Denne og næste uge",
		"days_shown_today":           "Kun i dag",
		"days_shown_n":               "dage fra i dag",
		"days_shown_hint":            "Gælder computer. Med lodret layout vises disse dage som liste; med vandret layout er det hvor mange dage der højst står side om side. Telefoner og tablets viser i dag og de næste 7 dage med swipe, så mange dage side om side som der er plads til (højst 5).",
		"swipe_days_label":           "Vælg dag",
		"earlier_days":               "Tidligere dage",
		"later_days":                 "Senere dage",
		"footer_version":             "Version",
		"footer_github":              "Kildekoden på GitHub",
	},
	"en": {
		"title":                      "Ugeplanen",
		"edit_plan":                  "Edit Week Plan",
		"back_to_dashboard":          "Back to Dashboard",
		"save":                       "Save Week Plan",
		"save_settings":              "Save settings",
		"add_task":                   "Add Task",
		"add":                        "Add",
		"add_task_every":             "Add task every %s",
		"add_task_this_day":          "Add task for this day",
		"every_day":                  "Every %s",
		"only_this_day":              "Only this day",
		"task_kind":                  "How often",
		"time_optional":              "Time (optional)",
		"invalid_time":               "Invalid time. Type e.g. 8:30 or 17:00.",
		"clear_time":                 "Remove time",
		"edit_tasks":                 "Edit this day's tasks",
		"save_short":                 "Save",
		"delete":                     "Delete",
		"time":                       "Time",
		"task":                       "Task",
		"done":                       "Done",
		"no_tasks":                   "No tasks for this day.",
		"toggle_lang":                "Dansk",
		"language_label":             "Language",
		"theme_label":                "Color theme",
		"theme_auto":                 "Automatic (follow the device)",
		"theme_light":                "Light",
		"theme_dark":                 "Dark",
		"other_lang_code":            "da",
		"day":                        "Day",
		"actions":                    "Actions",
		"save_success":               "Week plan saved successfully!",
		"restore_notice_title":       "Your plan was restored from a backup",
		"restore_notice_text":        "plan.json was empty or not valid JSON when the server started. Ugeplanen restored it from the backup from %s, so changes made after that day may be missing.",
		"restore_notice_causes":      "This is usually caused by a power failure or the server shutting down during a save. Other possible causes are a full disk or changes to the file outside Ugeplanen.",
		"restore_notice_issue":       "If this came as a surprise, please open an issue on GitHub and include the server logs.",
		"restore_notice_dismiss":     "Close",
		"confirm_discard":            "Are you sure you want to leave? Unsaved changes will be lost.",
		"today":                      "Today",
		"apply_template":             "Apply Template",
		"save_template_success":      "Template saved successfully!",
		"apply_template_success":     "Template applied! Remember to save your week plan.",
		"confirm_apply":              "This will overwrite your changes in the editor. Do you want to continue?",
		"copy":                       "Copy",
		"copy_to":                    "Copy to...",
		"copy_target_title":          "Select days to copy to",
		"select_all":                 "Select all",
		"deselect_all":               "Deselect all",
		"cancel":                     "Cancel",
		"copy_success":               "Task copied!",
		"color":                      "Color",
		"color_default":              "Default",
		"color_red":                  "Red",
		"color_green":                "Green",
		"color_blue":                 "Blue",
		"color_yellow":               "Yellow",
		"color_purple":               "Purple",
		"settings":                   "Settings",
		"layout_settings_header":     "Layout Settings",
		"additional_settings_header": "Additional Settings",
		"supported_languages_helper": "Supported languages: Danish (da) and English (en)",
		"desktop_layout_label":       "Desktop Layout",
		"layout_horizontal":          "Horizontal (Columns)",
		"layout_vertical":            "Vertical (List)",
		"show_passed_days_label":     "Show this week's days that have passed",
		"highlight_today_label":      "Highlight current weekday",
		"show_dates_label":           "Show dates on weekdays",
		"show_week_number_label":     "Show week number on dashboard",
		"week":                       "Week",
		"manage_templates":           "Edit Template",
		"save_template":              "Save Template",
		"reset_week":                 "Reset Week to Template",
		"confirm_reset":              "Are you sure you want to reset this week's plan to the template blueprint? Your week-specific additions will be lost.",
		"reset_success":              "Week reset successfully!",
		"adhoc":                      "Ad-hoc",
		"this_week":                  "This week",
		"widgets_header":             "Progress",
		"widgets_hint":               "Choose which circles appear at the top of the dashboard. Each shows how much of today's tasks are done, and fills in at 100%.",
		"widgets_label":              "Done today",
		"widget_all":                 "All tasks",
		"widgets_include_adhoc":      "Count ad-hoc tasks",
		"motivation_header":          "Motivation",
		"motivation_enabled":         "Show motivational messages",
		"motivation_hint":            "A short message is shown at the top of the dashboard and changes by itself every 15 minutes.",
		"motivation_mode_label":      "Which messages",
		"motivation_mode_mix":        "Mix my own with the built-in ones",
		"motivation_mode_own":        "Only my own",
		"motivation_own_label":       "My own messages",
		"motivation_own_hint":        "One message per line.",
		"motivation_own_placeholder": "E.g.: Remember to drink water!",
		"motivation_label":           "Motivational message",
		"next_week":                  "Next week",
		"confirm_delete_adhoc":       "Delete this task?",
		"reset_week_button":          "Reset this week",
		"reset_week_hint":            "Template tasks start over as not done, and changes made on this week's days are lost. One-off tasks stay.",
		"confirm_reset_week":         "Reset this week?",
		"back":                       "Back",
		"days_shown_label":           "Days on the dashboard",
		"days_shown_weeks":           "This week and next week",
		"days_shown_today":           "Today only",
		"days_shown_n":               "days from today",
		"days_shown_hint":            "For desktop browsers. With the vertical layout these days are shown as a list; with the horizontal layout it is the most days shown side by side. Phones and tablets show today and the next 7 days with swipe, as many days side by side as fit (at most 5).",
		"swipe_days_label":           "Choose day",
		"earlier_days":               "Earlier days",
		"later_days":                 "Later days",
		"footer_version":             "Version",
		"footer_github":              "Source code on GitHub",
	},
}

// loadPlan reads the state from the JSON file or initializes a default one.
func loadPlan() error {
	stateMu.Lock()
	defer stateMu.Unlock()

	file, err := os.ReadFile(planPath)
	restored := false
	if err == nil && len(bytes.TrimSpace(file)) == 0 {
		// An empty plan.json is either a new install or a save cut off by a
		// power cut. A backup means it was in use, so restore that.
		if name, data, ok := newestValidBackup(); ok {
			logWarn("Warning: %s is empty. Restoring it from the backup %s.", planPath, name)
			file = data
			restored = true
			restoredFrom = strings.TrimPrefix(name, backupPrefix())
		}
	}
	if err != nil || len(file) == 0 {
		if err == nil || os.IsNotExist(err) {
			// Initialize default plan
			currentYear, currentWeek := now().ISOWeek()
			currentState = AppState{
				Settings: Settings{
					Language:            "en",
					Theme:               "auto",
					DesktopLayout:       "horizontal",
					MobileLayout:        "vertical",
					ShowPassedDays:      true,
					HighlightToday:      true,
					ShowDates:           true,
					ShowWeekNumber:      true,
					CompletionWidgets:   []string{},
					WidgetsIncludeAdHoc: true,
					MotivationMode:      "mix",
					MotivationMessages:  []string{},
				},
				WeekPlan: WeekPlan{
					Monday:    Day{DayNameDa: "Mandag", DayNameEn: "Monday", Tasks: []Task{}},
					Tuesday:   Day{DayNameDa: "Tirsdag", DayNameEn: "Tuesday", Tasks: []Task{}},
					Wednesday: Day{DayNameDa: "Onsdag", DayNameEn: "Wednesday", Tasks: []Task{}},
					Thursday:  Day{DayNameDa: "Torsdag", DayNameEn: "Thursday", Tasks: []Task{}},
					Friday:    Day{DayNameDa: "Fredag", DayNameEn: "Friday", Tasks: []Task{}},
					Saturday:  Day{DayNameDa: "Lørdag", DayNameEn: "Saturday", Tasks: []Task{}},
					Sunday:    Day{DayNameDa: "Søndag", DayNameEn: "Sunday", Tasks: []Task{}},
				},
				NextWeekPlan: WeekPlan{
					Monday:    Day{DayNameDa: "Mandag", DayNameEn: "Monday", Tasks: []Task{}},
					Tuesday:   Day{DayNameDa: "Tirsdag", DayNameEn: "Tuesday", Tasks: []Task{}},
					Wednesday: Day{DayNameDa: "Onsdag", DayNameEn: "Wednesday", Tasks: []Task{}},
					Thursday:  Day{DayNameDa: "Torsdag", DayNameEn: "Thursday", Tasks: []Task{}},
					Friday:    Day{DayNameDa: "Fredag", DayNameEn: "Friday", Tasks: []Task{}},
					Saturday:  Day{DayNameDa: "Lørdag", DayNameEn: "Saturday", Tasks: []Task{}},
					Sunday:    Day{DayNameDa: "Søndag", DayNameEn: "Sunday", Tasks: []Task{}},
				},
				TemplatePlan: WeekPlan{
					Monday:    Day{DayNameDa: "Mandag", DayNameEn: "Monday", Tasks: []Task{}},
					Tuesday:   Day{DayNameDa: "Tirsdag", DayNameEn: "Tuesday", Tasks: []Task{}},
					Wednesday: Day{DayNameDa: "Onsdag", DayNameEn: "Wednesday", Tasks: []Task{}},
					Thursday:  Day{DayNameDa: "Torsdag", DayNameEn: "Thursday", Tasks: []Task{}},
					Friday:    Day{DayNameDa: "Fredag", DayNameEn: "Friday", Tasks: []Task{}},
					Saturday:  Day{DayNameDa: "Lørdag", DayNameEn: "Saturday", Tasks: []Task{}},
					Sunday:    Day{DayNameDa: "Søndag", DayNameEn: "Sunday", Tasks: []Task{}},
				},
				LastWeekNum:  currentWeek,
				LastWeekYear: currentYear,
			}
			stateMu.Unlock()
			errSave := savePlanAtomic()
			stateMu.Lock()
			return errSave
		}
		return err
	}

	repaired := restored
	// Decode into a fresh state, so nothing from an earlier load (in tests)
	// survives a key that the file leaves out.
	currentState = AppState{}
	err = json.Unmarshal(file, &currentState)
	if err != nil {
		valid, ok := trimTrailingData(file)
		if !ok {
			name, data, found := newestValidBackup()
			if !found {
				return err
			}
			logWarn("Warning: %s can't be read (%v). Restoring it from the backup %s.", planPath, err, name)
			restoredFrom = strings.TrimPrefix(name, backupPrefix())
			backupCorruptPlan(file)
			currentState = AppState{}
			if err = json.Unmarshal(data, &currentState); err != nil {
				return err
			}
			valid = data
		} else {
			logWarn("Warning: %s has %d bytes of leftover data after the plan (%v). Loading the plan and dropping the leftover.", planPath, len(file)-len(valid), err)
			backupCorruptPlan(file)
			currentState = AppState{}
			if err = json.Unmarshal(valid, &currentState); err != nil {
				return err
			}
		}
		file = valid
		repaired = true
	}

	// Sanitize and repair missing or empty settings (backward compatibility/migration)
	if currentState.Settings.Language == "" {
		currentState.Settings.Language = "en"
	}
	currentState.Settings.Theme = normalizeTheme(currentState.Settings.Theme)
	if currentState.Settings.DesktopLayout == "" {
		currentState.Settings.DesktopLayout = "horizontal"
	}
	if currentState.Settings.MobileLayout == "" {
		currentState.Settings.MobileLayout = "vertical"
	}
	// A missing days_shown decodes as 0, which keeps the two-week dashboard.
	currentState.Settings.DaysShown = clampDaysShown(currentState.Settings.DaysShown)
	currentState.Settings.CompletionWidgets = normalizeCompletionWidgets(currentState.Settings.CompletionWidgets)
	currentState.Settings.MotivationMode = normalizeMotivationMode(currentState.Settings.MotivationMode)
	currentState.Settings.MotivationMessages = normalizeMotivationMessages(currentState.Settings.MotivationMessages)
	// widgets_include_adhoc defaults to true, but a missing key decodes as false.
	var rawSettings struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if json.Unmarshal(file, &rawSettings) == nil {
		if _, ok := rawSettings.Settings["widgets_include_adhoc"]; !ok {
			currentState.Settings.WidgetsIncludeAdHoc = true
		}
	}

	// Detect if NextWeekPlan is completely uninitialized (e.g. upgrading from an older schema)
	nextWeekUninitialized := currentState.NextWeekPlan.Monday.DayNameDa == ""

	// Sanitize and repair missing Day Names in loaded state (e.g. if modified by APIs or tests)
	sanitizeDayNames := func(dp *Day, daName, enName string) {
		if dp.DayNameDa == "" {
			dp.DayNameDa = daName
		}
		if dp.DayNameEn == "" {
			dp.DayNameEn = enName
		}
	}

	// 1. Repair WeekPlan Day Names
	sanitizeDayNames(&currentState.WeekPlan.Monday, "Mandag", "Monday")
	sanitizeDayNames(&currentState.WeekPlan.Tuesday, "Tirsdag", "Tuesday")
	sanitizeDayNames(&currentState.WeekPlan.Wednesday, "Onsdag", "Wednesday")
	sanitizeDayNames(&currentState.WeekPlan.Thursday, "Torsdag", "Thursday")
	sanitizeDayNames(&currentState.WeekPlan.Friday, "Fredag", "Friday")
	sanitizeDayNames(&currentState.WeekPlan.Saturday, "Lørdag", "Saturday")
	sanitizeDayNames(&currentState.WeekPlan.Sunday, "Søndag", "Sunday")

	// 2. Repair TemplatePlan Day Names
	sanitizeDayNames(&currentState.TemplatePlan.Monday, "Mandag", "Monday")
	sanitizeDayNames(&currentState.TemplatePlan.Tuesday, "Tirsdag", "Tuesday")
	sanitizeDayNames(&currentState.TemplatePlan.Wednesday, "Onsdag", "Wednesday")
	sanitizeDayNames(&currentState.TemplatePlan.Thursday, "Torsdag", "Thursday")
	sanitizeDayNames(&currentState.TemplatePlan.Friday, "Fredag", "Friday")
	sanitizeDayNames(&currentState.TemplatePlan.Saturday, "Lørdag", "Saturday")
	sanitizeDayNames(&currentState.TemplatePlan.Sunday, "Søndag", "Sunday")

	// 3. Repair NextWeekPlan Day Names
	sanitizeDayNames(&currentState.NextWeekPlan.Monday, "Mandag", "Monday")
	sanitizeDayNames(&currentState.NextWeekPlan.Tuesday, "Tirsdag", "Tuesday")
	sanitizeDayNames(&currentState.NextWeekPlan.Wednesday, "Onsdag", "Wednesday")
	sanitizeDayNames(&currentState.NextWeekPlan.Thursday, "Torsdag", "Thursday")
	sanitizeDayNames(&currentState.NextWeekPlan.Friday, "Fredag", "Friday")
	sanitizeDayNames(&currentState.NextWeekPlan.Saturday, "Lørdag", "Saturday")
	sanitizeDayNames(&currentState.NextWeekPlan.Sunday, "Søndag", "Sunday")

	if nextWeekUninitialized {
		// Clone standard templates into next week
		currentState.NextWeekPlan = cloneWeekPlanFromTemplate(currentState.TemplatePlan)
	}

	// Times saved by older versions could be stored as typed ("0645"). Store
	// them as HH:MM like every new time, before linking copies by time.
	normalizeStoredTimes(&currentState.TemplatePlan)
	normalizeStoredTimes(&currentState.WeekPlan)
	normalizeStoredTimes(&currentState.NextWeekPlan)

	// Link template-task copies saved before TemplateID existed, so the next
	// template save keeps their done marks and dashboard edits.
	linkTemplateCopies(&currentState.WeekPlan, currentState.TemplatePlan)
	linkTemplateCopies(&currentState.NextWeekPlan, currentState.TemplatePlan)

	if repaired {
		// Rewrite the file now, so it is valid JSON again on disk.
		stateMu.Unlock()
		errSave := savePlanAtomic()
		stateMu.Lock()
		if errSave != nil {
			logWarn("Warning: could not rewrite repaired %s: %v", planPath, errSave)
		}
	}

	logDebug("Loaded %s: %d tasks this week, %d next week, %d in the template, saved week %d-W%02d, language %s.",
		planPath, countTasks(currentState.WeekPlan), countTasks(currentState.NextWeekPlan), countTasks(currentState.TemplatePlan),
		currentState.LastWeekYear, currentState.LastWeekNum, currentState.Settings.Language)
	return nil
}

// trimTrailingData returns the first JSON value in file, without the bytes
// after it. Older versions could leave such bytes behind when two saves wrote
// plan.json in place at the same time: the shorter write ended before the
// longer one, so the file held a whole plan followed by the longer write's
// tail ("invalid character '}' after top-level value"). ok is false when file
// does not start with a whole JSON object, or has nothing after it to drop.
func trimTrailingData(file []byte) (valid []byte, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(file))
	var first json.RawMessage
	if err := dec.Decode(&first); err != nil {
		return nil, false
	}
	trimmed := bytes.TrimSpace(first)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	end := dec.InputOffset()
	if len(bytes.TrimSpace(file[end:])) == 0 {
		return nil, false
	}
	return file[:end], true
}

// backupCorruptPlan keeps a copy of a damaged plan.json next to it before it
// is rewritten. It is best effort: on a single-file bind mount the directory
// is usually not writable, and the repair goes ahead without a copy.
func backupCorruptPlan(file []byte) {
	backup := fmt.Sprintf("%s.corrupt-%s", planPath, time.Now().Format("20060102-150405"))
	if err := os.WriteFile(backup, file, 0644); err != nil {
		logWarn("Warning: could not save a copy of the damaged plan to %s: %v", backup, err)
		return
	}
	logWarn("Saved a copy of the damaged plan to %s", backup)
}

// savePlanAtomic writes current state atomically to plan.json
func savePlanAtomic() error {
	// Hold saveMu from marshal to write: overlapping in-place writes used to
	// leave the tail of a longer save after a shorter one, corrupting the file.
	saveMu.Lock()
	defer saveMu.Unlock()
	start := time.Now()

	stateMu.RLock()
	data, err := json.MarshalIndent(currentState, "", "  ")
	stateMu.RUnlock()
	if err != nil {
		return err
	}

	if err := writePlan(data); err != nil {
		return err
	}
	how := "atomically"
	if writeInPlace {
		how = "in place"
	}
	logDebug("Saved %s %s (%d bytes, %.3fms).", planPath, how, len(data), float64(time.Since(start).Nanoseconds())/1e6)
	requestSync()
	dailyBackup(data)
	return nil
}

// writePlan writes data to planPath, through a temp file and rename when it
// can and in place otherwise. Call it with saveMu held.
func writePlan(data []byte) error {
	if writeInPlace {
		return writePlanDirect(data, nil)
	}

	// Create the temp file next to planPath so the rename stays on one filesystem.
	tmpFile, err := os.CreateTemp(filepath.Dir(planPath), "plan.*.json")
	if err != nil {
		// The directory may not be writable even though plan.json is
		// (e.g. a single-file bind mount), so fall back to a direct write.
		switchToInPlace(fmt.Sprintf("can't create a temp file next to it (%v)", err))
		return writePlanDirect(data, err)
	}
	tmpName := tmpFile.Name()
	// Always remove the temp file on exit. After a successful rename it no
	// longer exists under this name, so this is a no-op; on every failure
	// path (including a failed direct-write fallback) it cleans up.
	defer os.Remove(tmpName)

	if _, err = tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return err
	}
	// No fsync here or in writePlanDirect: on some hosts each one took about
	// two seconds, which made every save slow. syncLoop flushes plan.json to
	// disk in the background right after the save instead.
	if err = tmpFile.Close(); err != nil {
		return err
	}

	if renameErr := os.Rename(tmpName, planPath); renameErr != nil {
		// If rename fails (e.g. because of Docker single-file bind mount block),
		// fall back to direct file write (truncate and write).
		switchToInPlace(fmt.Sprintf("renaming a temp file over it failed (%v)", renameErr))
		return writePlanDirect(data, renameErr)
	}
	return nil
}

// switchToInPlace makes every later save write plan.json in place, and logs
// why once. Call it with saveMu held.
func switchToInPlace(reason string) {
	writeInPlace = true
	logWarn("Note: %s can't be saved atomically: %s. This is normal when only the file is mounted into a container. Saves now write it in place; mount its folder instead to get atomic saves.", planPath, reason)
}

// syncRequests asks syncLoop to flush plan.json to disk. It holds at most one
// request, so a burst of saves costs one flush.
var syncRequests = make(chan struct{}, 1)

// requestSync asks syncLoop for a flush without waiting for it.
func requestSync() {
	select {
	case syncRequests <- struct{}{}:
	default:
	}
}

// syncLoop flushes plan.json and its folder to disk after each save, in the
// background so a slow disk doesn't slow saves down. That shrinks the time
// in which a power cut can lose a save from the kernel's write-back delay
// (up to about 30 seconds) to the time one flush takes.
func syncLoop() {
	for range syncRequests {
		start := time.Now()
		syncPath(planPath)
		syncPath(filepath.Dir(planPath))
		logDebug("Flushed %s to disk (%.3fms).", planPath, float64(time.Since(start).Nanoseconds())/1e6)
	}
}

func syncPath(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	f.Sync()
	f.Close()
}

const backupsKept = 7

// backupsOff is set (under saveMu) once a backup can't be written, e.g. on
// a single-file bind mount where the folder isn't writable.
var backupsOff bool

// backupPrefix is the name of plan.json's backups without their date.
func backupPrefix() string { return planPath + ".backup-" }

// dailyBackup keeps a copy of data as plan.json.backup-<date>, once a day,
// and removes all but the newest backupsKept copies. It is best effort and
// gives up for good, logging why once, when the folder isn't writable. Call it
// with saveMu held.
func dailyBackup(data []byte) {
	if backupsOff {
		return
	}
	name := backupPrefix() + now().Format("2006-01-02")
	if _, err := os.Stat(name); err == nil {
		return
	}
	// Write through a temp name so a backup is never half written.
	tmp := name + ".tmp"
	err := os.WriteFile(tmp, data, 0644)
	if err == nil {
		err = os.Rename(tmp, name)
	}
	if err != nil {
		os.Remove(tmp)
		backupsOff = true
		logWarn("Note: can't keep daily backups next to %s (%v). This is normal when only the file is mounted into a container; mount its folder instead to get backups.", planPath, err)
		return
	}
	logDebug("Wrote today's backup %s.", name)
	backups := listBackups()
	for i := backupsKept; i < len(backups); i++ {
		os.Remove(backups[i])
		logDebug("Removed old backup %s (keeping the newest %d).", backups[i], backupsKept)
	}
}

// takeDailyBackup makes today's backup of the current state, if there is none.
func takeDailyBackup() {
	saveMu.Lock()
	defer saveMu.Unlock()
	stateMu.RLock()
	data, err := json.MarshalIndent(currentState, "", "  ")
	stateMu.RUnlock()
	if err == nil {
		dailyBackup(data)
	}
}

// listBackups returns plan.json's backups, newest first.
func listBackups() []string {
	backups, _ := filepath.Glob(backupPrefix() + "????-??-??")
	sort.Sort(sort.Reverse(sort.StringSlice(backups)))
	return backups
}

// newestValidBackup returns the newest backup that holds a JSON object.
func newestValidBackup() (name string, data []byte, ok bool) {
	for _, b := range listBackups() {
		data, err := os.ReadFile(b)
		if err != nil {
			continue
		}
		var probe map[string]json.RawMessage
		if json.Unmarshal(data, &probe) == nil {
			return b, data, true
		}
	}
	return "", nil, false
}

// writePlanDirect truncates and writes data to planPath in place. It is the
// fallback when an atomic temp-file rename is not possible. cause is the error
// that forced the fallback and is included in any returned error.
func writePlanDirect(data []byte, cause error) error {
	if cause == nil {
		cause = errors.New("plan.json is saved in place")
	}
	f, err := os.OpenFile(planPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		return fmt.Errorf("direct write fallback failed: %v (original error: %v)", err, cause)
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("direct write fallback write failed: %v (original error: %v)", err, cause)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("direct write fallback close failed: %v (original error: %v)", err, cause)
	}
	return nil
}

func cloneWeekPlanFromTemplate(tpl WeekPlan) WeekPlan {
	cloneTasks := func(src Day, dayKey string) Day {
		cloned := []Task{}
		for i, t := range src.Tasks {
			cloned = append(cloned, templateCopy(t, dayKey, i))
		}
		return Day{
			DayNameDa: src.DayNameDa,
			DayNameEn: src.DayNameEn,
			Tasks:     cloned,
		}
	}

	return WeekPlan{
		Monday:    cloneTasks(tpl.Monday, "monday"),
		Tuesday:   cloneTasks(tpl.Tuesday, "tuesday"),
		Wednesday: cloneTasks(tpl.Wednesday, "wednesday"),
		Thursday:  cloneTasks(tpl.Thursday, "thursday"),
		Friday:    cloneTasks(tpl.Friday, "friday"),
		Saturday:  cloneTasks(tpl.Saturday, "saturday"),
		Sunday:    cloneTasks(tpl.Sunday, "sunday"),
	}
}

// templateCopy makes a week's copy of template task t: a fresh ID, not done,
// and linked to t through TemplateID.
func templateCopy(t Task, dayKey string, i int) Task {
	return Task{
		ID:         fmt.Sprintf("task_%s_%d_%d", dayKey, time.Now().UnixNano(), i),
		Time:       t.Time,
		Title:      t.Title,
		Done:       false,
		Color:      t.Color,
		TemplateID: t.ID,
	}
}

// adHocTasks returns the ad-hoc tasks of a day.
func adHocTasks(d Day) []Task {
	var tasks []Task
	for _, t := range d.Tasks {
		if t.AdHoc {
			tasks = append(tasks, t)
		}
	}
	return tasks
}

// resetWeekPlanKeepAdHoc resets the standard template tasks in target to match tpl (with fresh IDs and unchecked status),
// while preserving any existing ad-hoc tasks in target.
func resetWeekPlanKeepAdHoc(target *WeekPlan, tpl WeekPlan) {
	for _, d := range tpl.Days() {
		targetDay := target.DayByKey(d.Key)
		tasks := []Task{}
		for i, t := range d.Day.Tasks {
			tasks = append(tasks, templateCopy(t, d.Key, i))
		}
		tasks = append(tasks, adHocTasks(*targetDay)...)
		sortTasks(tasks)
		targetDay.Tasks = tasks
	}
}

// resetWeekPlanToTemplate resets currentState.WeekPlan to currentState.TemplatePlan tasks (with fresh IDs) while preserving ad-hoc tasks.
func resetWeekPlanToTemplate() {
	resetWeekPlanKeepAdHoc(&currentState.WeekPlan, currentState.TemplatePlan)
}

// sameTaskContent reports whether two tasks have the same title, time and color.
func sameTaskContent(a, b Task) bool {
	return a.Title == b.Title && a.Time == b.Time && normalizeColor(a.Color) == normalizeColor(b.Color)
}

// applyTemplateChange brings target in line with a saved template (newTpl),
// changing only what changed in the template since oldTpl:
//   - a new template task is added to target, not done;
//   - a changed template task updates its copy's title, time and color, and the copy keeps its done mark;
//   - an unchanged template task leaves its copy alone, so dashboard edits and done marks stay;
//   - a template task removed from the template removes its copy;
//   - a copy deleted on the dashboard is not brought back unless the template task is new.
//
// Ad-hoc tasks are kept as they are.
func applyTemplateChange(target *WeekPlan, oldTpl, newTpl WeekPlan) {
	for _, d := range newTpl.Days() {
		targetDay := target.DayByKey(d.Key)
		oldByID := map[string]Task{}
		for _, t := range oldTpl.DayByKey(d.Key).Tasks {
			oldByID[t.ID] = t
		}
		copies := map[string]Task{}
		for _, t := range targetDay.Tasks {
			if !t.AdHoc && t.TemplateID != "" {
				if _, seen := copies[t.TemplateID]; !seen {
					copies[t.TemplateID] = t
				}
			}
		}

		tasks := []Task{}
		for i, nt := range d.Day.Tasks {
			old, existed := oldByID[nt.ID]
			c, hasCopy := copies[nt.ID]
			switch {
			case hasCopy && existed && sameTaskContent(old, nt):
				tasks = append(tasks, c)
			case hasCopy:
				c.Title, c.Time, c.Color = nt.Title, nt.Time, nt.Color
				tasks = append(tasks, c)
			case !existed:
				tasks = append(tasks, templateCopy(nt, d.Key, i))
			}
		}
		tasks = append(tasks, adHocTasks(*targetDay)...)
		sortTasks(tasks)
		targetDay.Tasks = tasks
	}
}

// ensureTemplateIDs gives every template task a unique ID. The template editor
// sends IDs for its rows, but an empty or repeated ID would break the links
// from the weeks' copies (TemplateID).
// Limits on what the dashboard and the template editor may save, so one
// request can't make plan.json huge (it is rewritten on every tap). The forms
// carry the same maxlength (maxTitleLen) so a normal user never hits them.
const (
	maxBodyBytes   = 1 << 20 // largest request body accepted, in bytes
	maxTitleLen    = 200     // characters in a task title
	maxDayNameLen  = 40      // characters in a day name
	maxTasksPerDay = 100     // tasks on one day of a week or the template
)

// titleTooLong reports whether a task title is longer than maxTitleLen characters.
func titleTooLong(title string) bool {
	return utf8.RuneCountInString(title) > maxTitleLen
}

// checkTemplateLimits returns why a template sent by the template editor is
// too big (a title, a day name or a day's task count over its limit), or ""
// when it is within the limits.
func checkTemplateLimits(tpl *WeekPlan) string {
	for _, d := range tpl.Days() {
		day := tpl.DayByKey(d.Key)
		if utf8.RuneCountInString(day.DayNameDa) > maxDayNameLen || utf8.RuneCountInString(day.DayNameEn) > maxDayNameLen {
			return "Day name is too long"
		}
		if len(day.Tasks) > maxTasksPerDay {
			return "Too many tasks on one day"
		}
		for _, t := range day.Tasks {
			if titleTooLong(t.Title) {
				return "Title is too long"
			}
		}
	}
	return ""
}

// normalizeTemplateTimes checks every task time in a template sent by the
// template editor and saves it as HH:MM (see normalizeTime). It returns false
// when a time isn't a real time, so the template can be refused as a whole.
func normalizeTemplateTimes(tpl *WeekPlan) bool {
	for _, d := range tpl.Days() {
		day := tpl.DayByKey(d.Key)
		for i := range day.Tasks {
			t, ok := normalizeTime(day.Tasks[i].Time)
			if !ok {
				return false
			}
			day.Tasks[i].Time = t
		}
	}
	return true
}

// normalizeStoredTimes rewrites every valid task time in a loaded week as
// HH:MM (see normalizeTime) and re-sorts the days it changed. A time that
// isn't a real time is left as it is, so nothing the user typed is lost.
func normalizeStoredTimes(week *WeekPlan) {
	for _, d := range week.Days() {
		day := week.DayByKey(d.Key)
		changed := false
		for i := range day.Tasks {
			if t, ok := normalizeTime(day.Tasks[i].Time); ok && t != day.Tasks[i].Time {
				day.Tasks[i].Time = t
				changed = true
			}
		}
		if changed {
			sortTasks(day.Tasks)
		}
	}
}

func ensureTemplateIDs(tpl *WeekPlan) {
	seen := map[string]bool{}
	for _, d := range tpl.Days() {
		day := tpl.DayByKey(d.Key)
		for i := range day.Tasks {
			if day.Tasks[i].ID == "" || seen[day.Tasks[i].ID] {
				day.Tasks[i].ID = fmt.Sprintf("task_%s_%d_%d", d.Key, time.Now().UnixNano(), i)
			}
			seen[day.Tasks[i].ID] = true
			day.Tasks[i].Done = false
			day.Tasks[i].AdHoc = false
			day.Tasks[i].TemplateID = ""
		}
	}
}

// linkTemplateCopies sets TemplateID on template-task copies in a week saved
// before TemplateID existed. A copy is matched to a template task on the same
// day with the same title, time and color; each template task is used once.
func linkTemplateCopies(week *WeekPlan, tpl WeekPlan) {
	for _, d := range tpl.Days() {
		day := week.DayByKey(d.Key)
		used := map[string]bool{}
		for _, t := range day.Tasks {
			if t.TemplateID != "" {
				used[t.TemplateID] = true
			}
		}
		for i := range day.Tasks {
			t := &day.Tasks[i]
			if t.AdHoc || t.TemplateID != "" {
				continue
			}
			for _, tt := range d.Day.Tasks {
				if tt.ID != "" && !used[tt.ID] && sameTaskContent(*t, tt) {
					t.TemplateID = tt.ID
					used[tt.ID] = true
					break
				}
			}
		}
	}
}

// startNewWeek moves the plan forward when a new ISO week begins.
// After exactly one week, next week becomes this week with its ad-hoc tasks and
// any edits, but every task starts as not done: a done mark never carries into
// a new week. Next week is then a fresh copy of the template. After more than one week, both planned weeks are in the past, so
// both weeks are fresh copies of the template and old ad-hoc tasks are dropped.
// The caller holds stateMu.
func startNewWeek(oneWeekLater bool) {
	tpl := currentState.TemplatePlan
	switch {
	case !oneWeekLater:
		currentState.WeekPlan = cloneWeekPlanFromTemplate(tpl)
	default:
		currentState.WeekPlan = currentState.NextWeekPlan
		for _, d := range currentState.WeekPlan.Days() {
			day := currentState.WeekPlan.DayByKey(d.Key)
			for i := range day.Tasks {
				day.Tasks[i].Done = false
			}
		}
	}
	currentState.NextWeekPlan = cloneWeekPlanFromTemplate(tpl)
}

// checkWeekTransition moves the plan to the current ISO week (year and week
// number). One week later it shifts NextWeekPlan into WeekPlan; any other gap
// (more than a week, or the clock going back) makes both weeks fresh template
// copies. It then drops ad-hoc tasks that don't belong to the week they sit in
// (pruneAdHoc), and saves if anything changed.
func checkWeekTransition() {
	t := now()
	year, week := t.ISOWeek()
	monday := mondayOf(t)

	stateMu.Lock()
	changed := false
	if currentState.LastWeekNum == 0 {
		currentState.LastWeekNum, currentState.LastWeekYear = week, year
		changed = true
	}
	if currentState.LastWeekYear == 0 {
		// Files saved before the year was kept: the saved week is this year's,
		// or last year's if its number is past the current week.
		currentState.LastWeekYear = year
		if currentState.LastWeekNum > week {
			currentState.LastWeekYear = year - 1
		}
		changed = true
	}
	if currentState.LastWeekNum != week || currentState.LastWeekYear != year {
		gap := weeksBetween(isoWeekMonday(currentState.LastWeekYear, currentState.LastWeekNum, t.Location()), monday)
		logInfo("New week transition detected! From week %d-W%02d to %d-W%02d (%d weeks).", currentState.LastWeekYear, currentState.LastWeekNum, year, week, gap)
		if gap == 1 {
			logInfo("Shifting NextWeekPlan to WeekPlan and generating new NextWeekPlan from template...")
		} else {
			logInfo("Resetting both weeks to template...")
		}
		startNewWeek(gap == 1)
		currentState.LastWeekNum, currentState.LastWeekYear = week, year
		changed = true
	}
	if pruneAdHoc(&currentState.WeekPlan, monday) {
		logDebug("Tidied this week's one-off tasks (dropped ones for other dates, dated older ones).")
		changed = true
	}
	if pruneAdHoc(&currentState.NextWeekPlan, monday.AddDate(0, 0, 7)) {
		logDebug("Tidied next week's one-off tasks (dropped ones for other dates, dated older ones).")
		changed = true
	}
	stateMu.Unlock()
	if changed {
		savePlanAtomic()
	}
}

// todayKey is the server's date ("2006-01-02"). The dashboard keeps the one it
// was rendered on and reloads itself once /api/today reports another day, so a
// tablet left open moves to the new day and, on Monday, the new week.
func todayKey() string {
	return now().Format("2006-01-02")
}

func (td TemplateData) TodayKey() string { return todayKey() }

type WeekRenderData struct {
	TargetKey  string // "current" or "next"
	Title      string // "Denne uge" / "This week" or "Næste uge" / "Next week"
	Plan       WeekPlan
	IsCurrent  bool
	WeekNum    int
	OffsetDays int
}

// DayCard is everything the dashboard's "daycard" template needs for one day.
type DayCard struct {
	Key        string // "monday"…"sunday"
	Day        Day
	WeekTarget string // "current" or "next"
	OffsetDays int    // 0 for this week, 7 for next week (used for the date label)
	IsToday    bool   // today, with HighlightToday on
	IsTodayTab bool   // today in the swipe view, whatever HighlightToday says (its tab reads "I dag"/"Today")
	Passed     bool   // a day of this week before today, in the swipe view with ShowPassedDays on
	IDPrefix   string // "swipe-" in the phone/tablet swipe view, so its ids differ from the week grid's
	Root       *TemplateData
}

// DayOfMonth is the card's day of the month (1-31), shown in the swipe view's day tabs.
func (c DayCard) DayOfMonth() int {
	idx := getDayIndex(c.Key) - 1
	if idx < 0 {
		return 0
	}
	now := time.Now()
	daysFromMonday := (int(now.Weekday()) + 6) % 7
	return now.AddDate(0, 0, idx+c.OffsetDays-daysFromMonday).Day()
}

// EveryDay fills the day name into a translation that takes one, such as
// "add_task_every" ("Tilføj opgave hver mandag" / "Add task every Monday").
// Danish weekdays are lowercase inside a sentence.
func (c DayCard) EveryDay(transKey string) string {
	lang := c.Root.Language
	name := c.Day.GetName(lang)
	if lang != "en" {
		name = strings.ToLower(name)
	}
	return fmt.Sprintf(c.Root.Trans[transKey], name)
}

// Cards returns the week's days to show on the dashboard. In the current week,
// days before today are left out unless ShowPassedDays is on.
func (w WeekRenderData) Cards(root TemplateData) []DayCard {
	settings := root.State.Settings
	todayIdx := getDayIndex(root.CurrentDay)
	cards := []DayCard{}
	for _, d := range w.Plan.Days() {
		if w.IsCurrent && !settings.ShowPassedDays && getDayIndex(d.Key) < todayIdx {
			continue
		}
		cards = append(cards, DayCard{
			Key:        d.Key,
			Day:        d.Day,
			WeekTarget: w.TargetKey,
			OffsetDays: w.OffsetDays,
			IsToday:    settings.HighlightToday && w.IsCurrent && d.Key == root.CurrentDay,
			Root:       &root,
		})
	}
	return cards
}

// UpcomingDays returns Settings.DaysShown days starting today, taken from this
// week and, past Sunday, from next week. It is empty when DaysShown is 0.
func (td TemplateData) UpcomingDays() []DayCard {
	return td.daysFromToday(clampDaysShown(td.State.Settings.DaysShown))
}

// swipeDaysAhead is how many days after today the swipe view always offers.
const swipeDaysAhead = 7

// SwipeDays returns today and the next seven days for the swipe view on phones
// and tablets: as many days as fit side by side (at most 5), the rest a swipe
// away. It ignores DaysShown.
func (td TemplateData) SwipeDays() []DayCard {
	var cards []DayCard
	// With ShowPassedDays on, this week's days before today come first. The view
	// still opens on today; app.js drops them on phones, where the tabs would get
	// too narrow.
	todayIdx := getDayIndex(td.CurrentDay) - 1
	if td.State.Settings.ShowPassedDays && todayIdx > 0 {
		thisWeek := td.State.WeekPlan.Days()
		for i := 0; i < todayIdx; i++ {
			cards = append(cards, DayCard{Key: thisWeek[i].Key, Day: thisWeek[i].Day, WeekTarget: "current", Passed: true, Root: &td})
		}
	}
	upcoming := td.daysFromToday(1 + swipeDaysAhead)
	if len(upcoming) > 0 {
		upcoming[0].IsTodayTab = true
	}
	cards = append(cards, upcoming...)
	for i := range cards {
		cards[i].IDPrefix = "swipe-"
	}
	return cards
}

// daysFromToday returns n days (at most 14) starting today, taken from this week
// and, past Sunday, from next week.
func (td TemplateData) daysFromToday(n int) []DayCard {
	if n > 14 {
		n = 14
	}
	todayIdx := getDayIndex(td.CurrentDay) - 1
	if n == 0 || todayIdx < 0 {
		return nil
	}
	thisWeek := td.State.WeekPlan.Days()
	nextWeek := td.State.NextWeekPlan.Days()
	cards := make([]DayCard, 0, n)
	for i := todayIdx; i < todayIdx+n; i++ {
		card := DayCard{WeekTarget: "current", Root: &td}
		if i < 7 {
			card.Key, card.Day = thisWeek[i].Key, thisWeek[i].Day
		} else {
			card.Key, card.Day = nextWeek[i-7].Key, nextWeek[i-7].Day
			card.WeekTarget, card.OffsetDays = "next", 7
		}
		card.IsToday = td.State.Settings.HighlightToday && i == todayIdx
		cards = append(cards, card)
	}
	return cards
}

// DaysShownChoices lists the multi-day choices for the "days on the dashboard" setting.
func (td TemplateData) DaysShownChoices() []int {
	choices := []int{}
	for n := 2; n <= maxDaysShown; n++ {
		choices = append(choices, n)
	}
	return choices
}

// TemplateData passed to html templates
type TemplateData struct {
	Language       string
	State          AppState
	Trans          map[string]string
	DayKeys        []string
	CurrentDay     string
	CurrentWeekNum int
	Weeks          []WeekRenderData
	// RestoredFrom is the date of the backup plan.json was restored from at
	// startup, formatted for Language; empty when there is nothing to show.
	RestoredFrom string
}

// IssuesURL is where users report problems, linked from the restore notice.
func (TemplateData) IssuesURL() string { return repoURL + "/issues/new" }

// IssuesLabel is IssuesURL as readable link text, without "https://".
func (d TemplateData) IssuesLabel() string {
	return strings.TrimPrefix(repoURL, "https://") + "/issues"
}

// formatBackupDate formats a backup's 2006-01-02 date for lang.
func formatBackupDate(date, lang string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	if lang == "en" {
		return t.Format("January 2, 2006")
	}
	return fmt.Sprintf("%d. %s %d", t.Day(), daMonths[t.Month()-1], t.Year())
}

// TaskColors lists the task colors for templates, in the order they are offered.
func (TemplateData) TaskColors() []string { return taskColors }

// repoURL is the project's GitHub repository, linked from the page footer.
const repoURL = "https://github.com/baqqer/Ugeplanen"

// Version is the build version shown in the page footer.
func (TemplateData) Version() string { return version }

// Year is the current year, for the footer's copyright line.
func (TemplateData) Year() int { return time.Now().Year() }

// RepoURL is the GitHub repository linked from the page footer.
func (TemplateData) RepoURL() string { return repoURL }

// parsePage parses one page from templates/ together with the shared
// footer.html partial that every page includes with {{ template "footer" . }}.
func parsePage(name string, funcs template.FuncMap) (*template.Template, error) {
	return template.New(name).Funcs(funcs).ParseFiles(
		filepath.Join("templates", name),
		filepath.Join("templates", "footer.html"),
	)
}

// Motivation gives the motivational messages for the dashboard header, the
// first one to show (picked at random) and all of them as JSON for app.js.
// Show is empty when messages are turned off or there are none.
func (td TemplateData) Motivation() (m struct{ Show, JSON string }) {
	msgs := motivationMessages(td.State.Settings, td.Language)
	if len(msgs) == 0 {
		return m
	}
	m.Show = msgs[rand.IntN(len(msgs))]
	logDebug("Dashboard shows the motivational message %q (one of %d). The browser picks the next ones itself, every 15 minutes.", m.Show, len(msgs))
	if b, err := json.Marshal(msgs); err == nil {
		m.JSON = string(b)
	}
	return m
}

// WidgetKeys lists every completion widget for the settings page, in the order
// they are shown on the dashboard.
func (TemplateData) WidgetKeys() []string { return completionWidgetKeys() }

// CompletionWidgets gives the enabled completion widgets with today's counts.
func (td TemplateData) CompletionWidgets() []CompletionWidget {
	week := td.State.WeekPlan
	var tasks []Task
	if day := week.DayByKey(td.CurrentDay); day != nil {
		tasks = day.Tasks
	}
	// A color's circle only shows when that color has tasks today; "all" always shows.
	shown := []CompletionWidget{}
	for _, w := range dayCompletion(tasks, td.State.Settings.CompletionWidgets, td.State.Settings.WidgetsIncludeAdHoc) {
		if w.Key == "all" || w.Total > 0 {
			shown = append(shown, w)
		}
	}
	return shown
}

func getTemplateData() TemplateData {
	stateMu.RLock()
	defer stateMu.RUnlock()

	lang := currentState.Settings.Language
	if lang != "da" && lang != "en" {
		lang = "en"
	}

	// Calculate current day
	weekday := time.Now().Weekday()
	var currentDay string
	switch weekday {
	case time.Monday:
		currentDay = "monday"
	case time.Tuesday:
		currentDay = "tuesday"
	case time.Wednesday:
		currentDay = "wednesday"
	case time.Thursday:
		currentDay = "thursday"
	case time.Friday:
		currentDay = "friday"
	case time.Saturday:
		currentDay = "saturday"
	case time.Sunday:
		currentDay = "sunday"
	}

	_, weekNum := time.Now().ISOWeek()

	nextWeekTime := time.Now().AddDate(0, 0, 7)
	_, nextWeekNum := nextWeekTime.ISOWeek()

	weeks := []WeekRenderData{
		{
			TargetKey:  "current",
			Title:      translations[lang]["this_week"],
			Plan:       currentState.WeekPlan,
			IsCurrent:  true,
			WeekNum:    weekNum,
			OffsetDays: 0,
		},
		{
			TargetKey:  "next",
			Title:      translations[lang]["next_week"],
			Plan:       currentState.NextWeekPlan,
			IsCurrent:  false,
			WeekNum:    nextWeekNum,
			OffsetDays: 7,
		},
	}

	return TemplateData{
		Language:       lang,
		State:          currentState,
		Trans:          translations[lang],
		DayKeys:        []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"},
		CurrentDay:     currentDay,
		CurrentWeekNum: weekNum,
		Weeks:          weeks,
		RestoredFrom:   formatRestoredFrom(lang),
	}
}

// formatRestoredFrom returns restoredFrom formatted for lang. Call it with
// stateMu held.
func formatRestoredFrom(lang string) string {
	if restoredFrom == "" {
		return ""
	}
	return formatBackupDate(restoredFrom, lang)
}

var daMonths = []string{"jan", "feb", "mar", "apr", "maj", "jun", "jul", "aug", "sep", "okt", "nov", "dec"}

func getWeekDateString(dayIndex int, lang string, offsetDays int) string {
	now := time.Now()
	weekday := int(now.Weekday())
	daysFromMonday := weekday - 1
	if weekday == 0 {
		daysFromMonday = 6
	}
	mondayDate := now.AddDate(0, 0, -daysFromMonday)
	targetDate := mondayDate.AddDate(0, 0, dayIndex+offsetDays)

	if lang == "en" {
		return targetDate.Format("Jan 2")
	}
	monthIdx := int(targetDate.Month()) - 1
	return fmt.Sprintf("%d. %s", targetDate.Day(), daMonths[monthIdx])
}

func getDayIndex(key string) int {
	switch key {
	case "monday":
		return 1
	case "tuesday":
		return 2
	case "wednesday":
		return 3
	case "thursday":
		return 4
	case "friday":
		return 5
	case "saturday":
		return 6
	case "sunday":
		return 7
	}
	return 0
}

// timePattern matches "8", "08", "830", "0830", "8:30" and "8.30".
var timePattern = regexp.MustCompile(`^(\d{1,2})(?:[:.]?(\d{2}))?$`)

// normalizeTime turns a typed time into "HH:MM". An empty time is fine (time is
// optional) and stays empty. It returns false for anything that isn't a real
// time of day. app.js has the same rules in normalizeTime.
func normalizeTime(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	m := timePattern.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	h, _ := strconv.Atoi(m[1])
	min := 0
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	}
	if h > 23 || min > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, min), true
}

// taskColors are the task colors the UI offers ("default" is no color).
var taskColors = []string{"default", "red", "green", "blue", "yellow", "purple"}

// builtinMotivation holds the built-in motivational messages shown in the
// dashboard header, per language. Each list is written for its own language
// and need not match the other.
var builtinMotivation = map[string][]string{
	"da": {
		"Små skridt tæller også.",
		"Én ting ad gangen.",
		"Det går godt i dag.",
		"Godt gået!",
		"Flot klaret!",
		"Sådan!",
		"Det kan du være stolt af.",
		"Hvert flueben er en lille sejr.",
		"Det er dejligt at sætte et flueben.",
		"Lidt orden giver meget ro.",
		"Du klarer det fint.",
		"Tag det i dit eget tempo.",
		"Husk at være god ved dig selv.",
		"Små pauser er også vigtige.",
		"Du gør en forskel.",
		"Det, du laver, betyder noget.",
		"Fejr de små sejre.",
		"Lidt hver dag bliver til meget.",
		"Små vaner gør en stor forskel.",
		"Du har fortjent en kop te.",
		"Hver dag har sine små glæder.",
		"Nyd de små øjeblikke.",
		"Håber du får en dejlig dag.",
		"Stolt af dig!",
		"Du er på rette vej.",
		"Det behøver ikke være perfekt.",
		"Godt begyndt er halvt fuldendt.",
		"Rom blev ikke bygget på én dag.",
		"Du kan mere, end du tror.",
		"Du gør det rigtig godt.",
		"Hverdagen er fuld af små sejre.",
		"Det er de små ting, der tæller.",
		"Det går rigtig fint!",
		"Der er ingen grund til at skynde sig.",
		"En god vane er guld værd.",
		"Alt tæller – også det små.",
		"Du er sej!",
		"Godt arbejde!",
		"Ro på – du klarer det.",
		"Det er helt okay at holde fri.",
		"Dagens bedste følelse: færdig!",
		"Ingen opgave er for lille til at tælle.",
		"Glæd dig over det, du har nået.",
		"Du er god til det her.",
		"En hyggelig dag er også en god dag.",
		"Vær stolt af dig selv.",
	},
	"en": {
		"Small steps count too.",
		"One thing at a time.",
		"Well done!",
		"Nice work!",
		"You've got this!",
		"Proud of you!",
		"Every tick is a small win.",
		"Ticking things off feels good.",
		"Celebrate the small wins.",
		"A little every day goes a long way.",
		"Small habits make a big difference.",
		"You're doing great.",
		"You're doing just fine.",
		"Go at your own pace.",
		"Be kind to yourself today.",
		"Little breaks matter too.",
		"You make a difference.",
		"What you do matters.",
		"Enjoy the little moments.",
		"Hope you're having a lovely day.",
		"You're on the right track.",
		"It doesn't have to be perfect.",
		"Done is better than perfect.",
		"Rome wasn't built in a day.",
		"Slow and steady wins the race.",
		"You can do more than you think.",
		"Every day has its small joys.",
		"It's the little things that count.",
		"No task is too small to count.",
		"There's no rush.",
		"A tidy space, a calm mind.",
		"You've earned a cup of tea.",
		"Good habits pay off.",
		"Take a moment to enjoy what you've done.",
		"That's the spirit!",
		"Little by little adds up to a lot.",
		"Today is going well.",
		"Nicely done!",
		"You're a star.",
		"One small win at a time.",
		"It's okay to take a day off.",
		"Best feeling of the day: done!",
		"Be proud of yourself.",
		"Way to go!",
		"Every little bit helps.",
		"High five!",
	},
}

// maxMotivationMessages and maxMotivationLen cap the user's own messages.
const (
	maxMotivationMessages = 200
	maxMotivationLen      = 140
)

// normalizeTheme keeps Theme to "light", "dark" or "auto" (the default, which
// follows the device's light/dark setting).
func normalizeTheme(theme string) string {
	switch theme {
	case "light", "dark":
		return theme
	}
	return "auto"
}

// normalizeMotivationMode returns "own" or, for anything else, "mix".
func normalizeMotivationMode(mode string) string {
	if mode == "own" {
		return "own"
	}
	return "mix"
}

// normalizeMotivationMessages trims each message, drops empty and repeated
// ones and caps their number and length. It never returns nil.
func normalizeMotivationMessages(msgs []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range msgs {
		m = strings.Join(strings.Fields(m), " ")
		if r := []rune(m); len(r) > maxMotivationLen {
			m = string(r[:maxMotivationLen])
		}
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
		if len(out) == maxMotivationMessages {
			break
		}
	}
	return out
}

// motivationMessages returns the messages the dashboard header picks from:
// none when turned off, the user's own with "own", or the user's own plus
// the built-in ones in lang with "mix".
func motivationMessages(s Settings, lang string) []string {
	if !s.MotivationEnabled {
		return nil
	}
	msgs := append([]string{}, s.MotivationMessages...)
	if s.MotivationMode != "own" {
		msgs = append(msgs, builtinMotivation[lang]...)
	}
	return msgs
}

// completionWidgetKeys returns "all" followed by every task color: every
// completion widget there is, in dashboard order.
func completionWidgetKeys() []string {
	return append([]string{"all"}, taskColors...)
}

// normalizeCompletionWidgets drops unknown and repeated keys and puts the rest
// in completionWidgetKeys order. It never returns nil, so the JSON stays a list.
func normalizeCompletionWidgets(keys []string) []string {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	out := []string{}
	for _, k := range completionWidgetKeys() {
		if want[k] {
			out = append(out, k)
		}
	}
	return out
}

// CompletionWidget is one completion widget on the dashboard: how many of
// today's tasks of one color (or of all colors, for Key "all") are done.
type CompletionWidget struct {
	Key   string // "all" or a task color
	Done  int
	Total int
}

// Percent is Done as a whole percentage of Total, rounded down, or 0 with no tasks.
func (cw CompletionWidget) Percent() int {
	if cw.Total == 0 {
		return 0
	}
	return cw.Done * 100 / cw.Total
}

// dayCompletion counts done and total tasks (one day's) for each widget key.
// Ad-hoc (one-off) tasks count only when includeAdHoc is set.
func dayCompletion(tasks []Task, keys []string, includeAdHoc bool) []CompletionWidget {
	widgets := make([]CompletionWidget, 0, len(keys))
	for _, k := range keys {
		widgets = append(widgets, CompletionWidget{Key: k})
	}
	for _, t := range tasks {
		if t.AdHoc && !includeAdHoc {
			continue
		}
		color := normalizeColor(t.Color)
		for i := range widgets {
			if widgets[i].Key != "all" && widgets[i].Key != color {
				continue
			}
			widgets[i].Total++
			if t.Done {
				widgets[i].Done++
			}
		}
	}
	return widgets
}

// normalizeColor returns color if it is one of taskColors, and "default" otherwise.
func normalizeColor(color string) string {
	for _, c := range taskColors {
		if color == c {
			return c
		}
	}
	return "default"
}

// TaskEdit is the new content for a task edited on the dashboard.
type TaskEdit struct {
	Title string
	Time  string
	Color string
}

func (e TaskEdit) apply(t *Task) {
	t.Title = e.Title
	t.Time = e.Time
	t.Color = e.Color
}

// editTask changes or (with remove set) deletes one task of one day on the
// dashboard. It never touches the template or the other week. It returns false
// if the task isn't found. It takes stateMu itself; the caller saves the plan.
func editTask(dayKey, weekTarget, taskID string, remove bool, e TaskEdit) bool {
	stateMu.Lock()
	defer stateMu.Unlock()

	plan := &currentState.WeekPlan
	if weekTarget == "next" {
		plan = &currentState.NextWeekPlan
	}
	day := plan.DayByKey(dayKey)
	if day == nil {
		return false
	}
	for i := range day.Tasks {
		if day.Tasks[i].ID != taskID {
			continue
		}
		old := day.Tasks[i]
		if remove {
			day.Tasks = append(day.Tasks[:i], day.Tasks[i+1:]...)
			logDebug("Deleted task %q on %s (%s).", old.Title, dayKey, weekName(weekTarget))
		} else {
			e.apply(&day.Tasks[i])
			t := day.Tasks[i]
			logDebug("Edited task on %s (%s): %q at %q in %s is now %q at %q in %s.", dayKey, weekName(weekTarget), old.Title, old.Time, old.Color, t.Title, t.Time, t.Color)
			sortTasks(day.Tasks)
		}
		return true
	}
	return false
}

// addQuickTask adds a task from the dashboard's quick-add form. An ad-hoc task
// (with the given color) goes on that day of this week or next week (weekTarget). A recurring task goes
// on that weekday in the template, this week and next week. It returns false
// for an unknown day, or when one of those days already has maxTasksPerDay tasks. It takes stateMu itself; the caller saves the plan.
func addQuickTask(dayKey, timeStr, title, color, weekTarget string, recurring bool) (Task, bool) {
	stateMu.Lock()
	defer stateMu.Unlock()

	plans := []*WeekPlan{&currentState.WeekPlan}
	if weekTarget == "next" {
		plans = []*WeekPlan{&currentState.NextWeekPlan}
	}
	if recurring {
		plans = []*WeekPlan{&currentState.TemplatePlan, &currentState.WeekPlan, &currentState.NextWeekPlan}
	}

	days := make([]*Day, 0, len(plans))
	for _, plan := range plans {
		day := plan.DayByKey(dayKey)
		if day == nil || len(day.Tasks) >= maxTasksPerDay {
			return Task{}, false
		}
		days = append(days, day)
	}

	// An ad-hoc task is dated to its own day, in this week or next week.
	date := ""
	if !recurring {
		monday := mondayOf(now())
		if weekTarget == "next" {
			monday = monday.AddDate(0, 0, 7)
		}
		date = monday.AddDate(0, 0, getDayIndex(dayKey)-1).Format("2006-01-02")
	}

	// Each copy gets its own unique timestamp ID. For a recurring task the
	// first day is the template's; the weeks' copies link to it.
	var newTask Task
	templateID := ""
	for i, day := range days {
		newTask = Task{
			ID:         fmt.Sprintf("task_%s_%d_%d", dayKey, time.Now().UnixNano(), i),
			Time:       timeStr,
			Title:      title,
			Done:       false,
			Color:      color,
			AdHoc:      !recurring,
			Date:       date,
			TemplateID: templateID,
		}
		if recurring && i == 0 {
			templateID = newTask.ID
		}
		day.Tasks = append(day.Tasks, newTask)
		sortTasks(day.Tasks)
	}
	return newTask, true
}

func sortTasks(tasks []Task) {
	for i := 0; i < len(tasks); i++ {
		for j := i + 1; j < len(tasks); j++ {
			if tasks[i].Time > tasks[j].Time {
				tasks[i], tasks[j] = tasks[j], tasks[i]
			}
		}
	}
}

// getLocalIP returns the first non-loopback local IP address
func getLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "localhost"
	}
	for _, address := range addrs {
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "localhost"
}

type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (lrw *loggingResponseWriter) WriteHeader(code int) {
	lrw.statusCode = code
	lrw.ResponseWriter.WriteHeader(code)
}

func (lrw *loggingResponseWriter) Write(b []byte) (int, error) {
	return lrw.ResponseWriter.Write(b)
}

// Log levels, chosen at startup with the LOG_LEVEL environment variable. Each
// level logs its own lines and those of every level above it.
const (
	levelDebug = iota // what each change did, saves, backups, the motivational message picked
	levelInfo         // requests, startup, week changes (the default)
	levelWarn         // warnings and notes about plan.json only
	levelError        // errors only
)

var logLevelNames = []string{"debug", "info", "warn", "error"}

// logLevel is set once in main, before the server starts.
var logLevel = levelInfo

// parseLogLevel reads a LOG_LEVEL value. An empty value is info; an unknown
// one is info too, with ok false so main can say so.
func parseLogLevel(s string) (level int, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug", "verbose", "trace":
		return levelDebug, true
	case "", "info":
		return levelInfo, true
	case "warn", "warning":
		return levelWarn, true
	case "error":
		return levelError, true
	}
	return levelInfo, false
}

func logAt(level int, format string, args ...any) {
	if logLevel <= level {
		log.Printf(format, args...)
	}
}

// logDebug logs details that only help when looking into a problem. Its lines
// start with "Debug:" so they stand out from the default ones.
func logDebug(format string, args ...any) { logAt(levelDebug, "Debug: "+format, args...) }
func logInfo(format string, args ...any)  { logAt(levelInfo, format, args...) }
func logWarn(format string, args ...any)  { logAt(levelWarn, format, args...) }
func logError(format string, args ...any) { logAt(levelError, format, args...) }

// weekName names a week_target in log lines.
func weekName(weekTarget string) string {
	if weekTarget == "next" {
		return "next week"
	}
	return "this week"
}

// doneName says whether a task is done, for log lines.
func doneName(done bool) string {
	if done {
		return "done"
	}
	return "not done"
}

// countTasks counts the tasks in a week, for log lines.
func countTasks(wp WeekPlan) int {
	n := 0
	for _, d := range wp.Days() {
		n += len(d.Day.Tasks)
	}
	return n
}

// changedSettings names the settings that differ between old and new, as
// their plan.json keys with the new value, for the debug log.
func changedSettings(old, new Settings) []string {
	var a, b map[string]json.RawMessage
	oldJSON, _ := json.Marshal(old)
	newJSON, _ := json.Marshal(new)
	json.Unmarshal(oldJSON, &a)
	json.Unmarshal(newJSON, &b)
	var changed []string
	for k, v := range b {
		if !bytes.Equal(a[k], v) {
			val := string(v)
			if r := []rune(val); len(r) > 120 {
				val = string(r[:120]) + "…"
			}
			changed = append(changed, k+"="+val)
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			changed = append(changed, k+" removed")
		}
	}
	sort.Strings(changed)
	return changed
}

// templateChanges counts the template tasks added, changed and removed
// between old and new, matched by ID, for the debug log.
func templateChanges(old, new WeekPlan) (added, changed, removed int) {
	oldTasks := map[string]Task{}
	for _, d := range old.Days() {
		for _, t := range d.Day.Tasks {
			oldTasks[d.Key+"/"+t.ID] = t
		}
	}
	for _, d := range new.Days() {
		for _, t := range d.Day.Tasks {
			k := d.Key + "/" + t.ID
			o, ok := oldTasks[k]
			switch {
			case !ok:
				added++
			case o.Title != t.Title || o.Time != t.Time || o.Color != t.Color:
				changed++
			}
			delete(oldTasks, k)
		}
	}
	return added, changed, len(oldTasks)
}

// loggingMiddleware logs incoming HTTP requests to stdout
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lrw := &loggingResponseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK, // default status
		}

		next.ServeHTTP(lrw, r)

		duration := time.Since(start)
		durationMs := float64(duration.Nanoseconds()) / 1e6

		logInfo("[%s] %s %s %s - %d %s (%.3fms)",
			start.Format("2006-01-02 15:04:05"),
			r.RemoteAddr,
			r.Method,
			r.RequestURI,
			lrw.statusCode,
			http.StatusText(lrw.statusCode),
			durationMs,
		)
	})
}

// localHostSuffixes are domain endings that only resolve on a home network,
// so a public website can't point one of them at Ugeplanen (DNS rebinding).
var localHostSuffixes = []string{".local", ".lan", ".home", ".home.arpa", ".internal", ".localhost"}

// hostAllowed reports whether a request's Host header names Ugeplanen in a
// way a public website can't take over: an IP address, localhost, a name
// without dots, a home-network name (localHostSuffixes) or a name listed in
// allowed (from ALLOWED_HOSTS; "*" allows any name). This stops DNS
// rebinding, where a website points its own domain at this server so the
// browser treats the server as that website's own origin.
func hostAllowed(host string, allowed []string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host == "" || net.ParseIP(host) != nil || host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range localHostSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	for _, a := range allowed {
		if a == "*" || a == host {
			return true
		}
	}
	return false
}

// parseAllowedHosts reads ALLOWED_HOSTS: extra host names, separated by
// commas, that may reach Ugeplanen (e.g. "plan.example.com" behind a reverse
// proxy), or "*" to allow any name.
func parseAllowedHosts(env string) []string {
	var hosts []string
	for _, h := range strings.Split(env, ",") {
		h = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
		if h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// contentSecurityPolicy only lets pages load scripts, styles and images from
// Ugeplanen itself (no inline scripts or style attributes), never be framed by
// another site, and only post forms back to Ugeplanen. Inline SVG icons and
// styles set from app.js are allowed by it.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// setSecurityHeaders adds the browser security headers every response gets:
// the CSP above, no framing (clickjacking), no MIME sniffing and no full
// Referer to other sites.
func setSecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
}

// noDirListing serves files but answers 404 for a folder, so /static/ doesn't
// list its contents.
func noDirListing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// localRedirect turns a Referer into a redirect target on this server: its
// path and query only, so a Referer from another site can't send the browser
// there (open redirect). Anything unusable gives "/".
func localRedirect(referer string) string {
	u, err := url.Parse(referer)
	if err != nil || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") {
		return "/"
	}
	target := u.EscapedPath()
	if u.RawQuery != "" {
		target += "?" + u.RawQuery
	}
	return target
}

// newServer sets up the HTTP server with timeouts, so a slow or stuck client
// can't hold connections open forever (slowloris).
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
}

// refusedHosts remembers which unknown Host names have been logged, so a
// refused name is logged once rather than on every request.
var refusedHosts sync.Map

// securityMiddleware keeps other websites out of Ugeplanen. Ugeplanen has
// no login, so without it any page open in a browser on the home network
// could change the plan, or read it through DNS rebinding. It:
//   - refuses requests whose Host isn't allowed (hostAllowed), with 421;
//   - refuses cross-site POSTs (the standard library's
//     CrossOriginProtection, using Sec-Fetch-Site and Origin), with 403;
//   - refuses a POST to /api/ whose body isn't JSON, with 415. A web page can
//     send text/plain to another site without asking first, but not JSON;
//   - caps every request body at maxBodyBytes;
//   - sets the security headers (setSecurityHeaders) on every response.
func securityMiddleware(next http.Handler, allowedHosts []string) http.Handler {
	crossOrigin := http.NewCrossOriginProtection()
	crossOrigin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logDebug("Refused a cross-site %s %s (Origin %q, Sec-Fetch-Site %q).", r.Method, r.URL.Path, r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site"))
		http.Error(w, "cross-origin request detected", http.StatusForbidden)
	}))
	checked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/") {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				logDebug("Refused %s %s: Content-Type is %q, not application/json.", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
				http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
	protected := crossOrigin.Handler(checked)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w.Header())
		if !hostAllowed(r.Host, allowedHosts) {
			if _, seen := refusedHosts.LoadOrStore(r.Host, true); !seen {
				logWarn("Refused request for unknown host %q. To allow it, add it to ALLOWED_HOSTS.", r.Host)
			}
			http.Error(w, "Unknown host name. Open Ugeplanen by its IP address, or add this name to ALLOWED_HOSTS.", http.StatusMisdirectedRequest)
			return
		}
		protected.ServeHTTP(w, r)
	})
}

func main() {
	level, ok := parseLogLevel(os.Getenv("LOG_LEVEL"))
	logLevel = level
	if !ok {
		logWarn("Warning: unknown LOG_LEVEL %q, using info. Use debug, info, warn or error.", os.Getenv("LOG_LEVEL"))
	}
	if err := loadPlan(); err != nil {
		log.Fatalf("Error loading plan database: %v", err)
	}
	go syncLoop()
	takeDailyBackup()
	// Catch up on missed weeks and drop stale ad-hoc tasks right away.
	checkWeekTransition()

	// Serve static files
	fs := http.FileServer(http.Dir("./static"))
	http.Handle("/static/", http.StripPrefix("/static/", noDirListing(fs)))

	// Template mapping with a dynamic Day Name Translation func
	funcMap := template.FuncMap{
		"getDayName": func(day Day, lang string) string {
			return day.GetName(lang)
		},
		"getDayIndex": func(key string) int {
			return getDayIndex(key)
		},
		"getDayDate": func(key string, lang string, offsetDays int) string {
			idx := getDayIndex(key) - 1
			if idx < 0 || idx > 6 {
				return ""
			}
			return getWeekDateString(idx, lang, offsetDays)
		},
	}

	// Dashboard Handler
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		// Check and trigger calendar week transition resets if applicable
		checkWeekTransition()

		tmpl, err := parsePage("dashboard.html", funcMap)
		if err != nil {
			logError("Template error: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		data := getTemplateData()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(w, data); err != nil {
			logError("Error rendering dashboard: %v", err)
		}
	})

	// Application Settings Page Handler
	http.HandleFunc("/settings", func(w http.ResponseWriter, r *http.Request) {
		tmpl, err := parsePage("settings.html", funcMap)
		if err != nil {
			logError("Template error: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		data := getTemplateData()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(w, data); err != nil {
			logError("Error rendering settings: %v", err)
		}
	})

	// Edit Standard Template Page Handler
	http.HandleFunc("/templates", func(w http.ResponseWriter, r *http.Request) {
		tmpl, err := parsePage("manage_templates.html", funcMap)
		if err != nil {
			logError("Template error: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		data := getTemplateData()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(w, data); err != nil {
			logError("Error rendering template editor: %v", err)
		}
	})

	// API: Toggle task checkbox status
	http.HandleFunc("/api/toggle-task", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Day        string `json:"day"`
			TaskID     string `json:"task_id"`
			Done       bool   `json:"done"`
			WeekTarget string `json:"week_target"` // "current" or "next"
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		stateMu.Lock()
		var found bool

		updateTasks := func(day *Day) {
			for i, t := range day.Tasks {
				if t.ID == req.TaskID {
					day.Tasks[i].Done = req.Done
					found = true
					logDebug("Task %q on %s (%s) marked %s.", t.Title, req.Day, weekName(req.WeekTarget), doneName(req.Done))
					break
				}
			}
		}

		plan := &currentState.WeekPlan
		if req.WeekTarget == "next" {
			plan = &currentState.NextWeekPlan
		}

		switch req.Day {
		case "monday":
			updateTasks(&plan.Monday)
		case "tuesday":
			updateTasks(&plan.Tuesday)
		case "wednesday":
			updateTasks(&plan.Wednesday)
		case "thursday":
			updateTasks(&plan.Thursday)
		case "friday":
			updateTasks(&plan.Friday)
		case "saturday":
			updateTasks(&plan.Saturday)
		case "sunday":
			updateTasks(&plan.Sunday)
		}
		stateMu.Unlock()

		if !found {
			http.Error(w, "Task not found", http.StatusNotFound)
			return
		}

		if err := savePlanAtomic(); err != nil {
			logError("Error saving plan: %v", err)
			http.Error(w, "Failed to save to database", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})
	})

	// API: Save layout and application settings
	// Closes the dashboard's restore notice (a plain form post, then back to "/").
	http.HandleFunc("/dismiss-restore-notice", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		stateMu.Lock()
		restoredFrom = ""
		stateMu.Unlock()
		logDebug("The restore notice was closed.")
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	http.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req Settings
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, fmt.Sprintf("Invalid JSON: %v", err), http.StatusBadRequest)
			return
		}

		req.Theme = normalizeTheme(req.Theme)
		req.DaysShown = clampDaysShown(req.DaysShown)
		req.CompletionWidgets = normalizeCompletionWidgets(req.CompletionWidgets)
		req.MotivationMode = normalizeMotivationMode(req.MotivationMode)
		req.MotivationMessages = normalizeMotivationMessages(req.MotivationMessages)

		stateMu.Lock()
		changes := changedSettings(currentState.Settings, req)
		currentState.Settings = req
		stateMu.Unlock()
		if len(changes) == 0 {
			logDebug("Settings saved, nothing changed.")
		} else {
			logDebug("Settings saved, changed: %s", strings.Join(changes, ", "))
		}

		if err := savePlanAtomic(); err != nil {
			logError("Error saving settings: %v", err)
			http.Error(w, "Failed to save to database", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})
	})

	// API: Quick-add task from dashboard (ad-hoc or recurring, see addQuickTask)
	http.HandleFunc("/api/add-task", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Day        string `json:"day"`
			Time       string `json:"time"`
			Title      string `json:"title"`
			WeekTarget string `json:"week_target"` // "current" or "next"
			Recurring  bool   `json:"recurring"`
			Color      string `json:"color"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		req.Title = strings.TrimSpace(req.Title)
		if req.Title == "" {
			http.Error(w, "Title is required", http.StatusBadRequest)
			return
		}
		if titleTooLong(req.Title) {
			http.Error(w, "Title is too long", http.StatusBadRequest)
			return
		}

		timeStr, ok := normalizeTime(req.Time)
		if !ok {
			http.Error(w, "Invalid time", http.StatusBadRequest)
			return
		}

		newTask, added := addQuickTask(req.Day, timeStr, req.Title, normalizeColor(req.Color), req.WeekTarget, req.Recurring)
		if !added {
			logDebug("Did not add task %q: unknown day %q, or the day is full.", req.Title, req.Day)
			http.Error(w, "Invalid day, or the day is full", http.StatusBadRequest)
			return
		}
		if req.Recurring {
			logDebug("Added recurring task %q (time %q, color %s) every %s, in the template and both weeks.", newTask.Title, newTask.Time, newTask.Color, req.Day)
		} else {
			logDebug("Added one-off task %q (time %q, color %s) on %s %s (%s).", newTask.Title, newTask.Time, newTask.Color, req.Day, newTask.Date, weekName(req.WeekTarget))
		}

		if err := savePlanAtomic(); err != nil {
			logError("Error saving plan: %v", err)
			http.Error(w, "Failed to save to database", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": "success", "task": newTask})
	})

	// API: Delete task from dashboard
	http.HandleFunc("/api/delete-task", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Day        string `json:"day"`
			TaskID     string `json:"task_id"`
			WeekTarget string `json:"week_target"` // "current" or "next"
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if !editTask(req.Day, req.WeekTarget, req.TaskID, true, TaskEdit{}) {
			http.Error(w, "Task not found", http.StatusNotFound)
			return
		}

		if err := savePlanAtomic(); err != nil {
			logError("Error saving plan: %v", err)
			http.Error(w, "Failed to save to database", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})
	})

	// API: Edit a task on one day from the dashboard (see editTask)
	http.HandleFunc("/api/update-task", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Day        string `json:"day"`
			TaskID     string `json:"task_id"`
			WeekTarget string `json:"week_target"` // "current" or "next"
			Title      string `json:"title"`
			Time       string `json:"time"`
			Color      string `json:"color"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		title := strings.TrimSpace(req.Title)
		if title == "" {
			http.Error(w, "Title is required", http.StatusBadRequest)
			return
		}
		if titleTooLong(title) {
			http.Error(w, "Title is too long", http.StatusBadRequest)
			return
		}
		timeStr, ok := normalizeTime(req.Time)
		if !ok {
			http.Error(w, "Invalid time", http.StatusBadRequest)
			return
		}

		edit := TaskEdit{Title: title, Time: timeStr, Color: normalizeColor(req.Color)}
		if !editTask(req.Day, req.WeekTarget, req.TaskID, false, edit) {
			http.Error(w, "Task not found", http.StatusNotFound)
			return
		}

		if err := savePlanAtomic(); err != nil {
			logError("Error saving plan: %v", err)
			http.Error(w, "Failed to save to database", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})
	})

	// POST: Reset this week back to the template (ad-hoc tasks stay), from the settings page
	http.HandleFunc("/reset-week", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		stateMu.Lock()
		resetWeekPlanToTemplate()
		n := countTasks(currentState.WeekPlan)
		stateMu.Unlock()
		logDebug("This week was reset to the template (one-off tasks kept), %d tasks now.", n)

		if err := savePlanAtomic(); err != nil {
			logError("Error saving plan: %v", err)
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// API: Get standard template week plan
	// API: today's date, polled by an open dashboard to reload on a new day
	http.HandleFunc("/api/today", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]string{"date": todayKey()})
	})

	http.HandleFunc("/api/get-template", func(w http.ResponseWriter, r *http.Request) {
		stateMu.RLock()
		tmpl := currentState.TemplatePlan
		stateMu.RUnlock()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tmpl)
	})

	// API: Save standard template week plan
	http.HandleFunc("/api/save-template", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req WeekPlan
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, fmt.Sprintf("Invalid JSON: %v", err), http.StatusBadRequest)
			return
		}

		if msg := checkTemplateLimits(&req); msg != "" {
			http.Error(w, msg, http.StatusBadRequest)
			return
		}
		if !normalizeTemplateTimes(&req) {
			http.Error(w, "Invalid time", http.StatusBadRequest)
			return
		}
		ensureTemplateIDs(&req)
		stateMu.Lock()
		oldTpl := currentState.TemplatePlan
		currentState.TemplatePlan = req
		// Carry only what changed in the template into both weeks (see applyTemplateChange)
		applyTemplateChange(&currentState.WeekPlan, oldTpl, req)
		applyTemplateChange(&currentState.NextWeekPlan, oldTpl, req)
		stateMu.Unlock()
		added, changed, removed := templateChanges(oldTpl, req)
		logDebug("Template saved: %d tasks added, %d changed, %d removed (%d in all), carried into both weeks.", added, changed, removed, countTasks(req))

		if err := savePlanAtomic(); err != nil {
			logError("Error saving template plan: %v", err)
			http.Error(w, "Failed to save to database", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})
	})

	// POST/GET: Language switch toggle
	http.HandleFunc("/set-language", func(w http.ResponseWriter, r *http.Request) {
		// POST only: a GET that changes state can be triggered by any web page
		// (e.g. an <img> pointing here), and CrossOriginProtection only checks POSTs.
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		lang := r.FormValue("lang")
		if lang != "da" && lang != "en" {
			lang = "en"
		}

		stateMu.Lock()
		currentState.Settings.Language = lang
		stateMu.Unlock()
		logDebug("Language set to %s.", lang)

		if err := savePlanAtomic(); err != nil {
			logError("Error saving language: %v", err)
		}

		// Redirect back to the referring page, or the dashboard
		http.Redirect(w, r, localRedirect(r.Header.Get("Referer")), http.StatusSeeOther)
	})

	port := "9000"
	localIP := getLocalIP()

	logInfo("Ugeplanen %s server is running!", version)
	logInfo("-> Local access: http://localhost:%s", port)
	if localIP != "localhost" {
		logInfo("-> Network access: http://%s:%s", localIP, port)
	}
	logInfo("Serving on 0.0.0.0:%s to support local network devices.", port)

	allowedHosts := parseAllowedHosts(os.Getenv("ALLOWED_HOSTS"))
	if len(allowedHosts) > 0 {
		logInfo("Extra allowed host names (ALLOWED_HOSTS): %s", strings.Join(allowedHosts, ", "))
	}
	logInfo("Log level: %s (set LOG_LEVEL to debug, info, warn or error).", logLevelNames[logLevel])

	srv := newServer("0.0.0.0:"+port, loggingMiddleware(securityMiddleware(http.DefaultServeMux, allowedHosts)))
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
