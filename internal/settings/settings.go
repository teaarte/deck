// Package settings reads the settings the owner changes on the General tab, and the choices kept beside them, by the
// queries it is given, as inside a transaction; every other value of the configuration stays in code.
package settings

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

// agentLimit is how many agent turns a workspace runs at once unless the owner set it.
const agentLimit = 3

// journalKept is how many days a run keeps its whole input and result and the journal its rows; cachesKept, how
// many a cache of a module stays untouched. spec: OPS-018
const (
	journalKept = 180
	cachesKept  = 30
)

// def is a setting the owner changes in Settings. A number lies from min to max, steps the values offered to pick; a
// text is one of options.
type def struct {
	name, title    string
	min, max       int64
	steps, options []string
	// zone marks a setting whose value is the name of a time zone; link one whose value is an https address, cleared
	// by an empty one; keep a term of keeping, which a module may set otherwise.
	zone, link, keep bool
	// budget marks a daily budget, set only for a module, none when empty; money one of dollars.
	budget, money bool
	// of is its default; ttl is deck's own wait of a confirmation.
	of func(ttl time.Duration) any
}

var defs = []def{
	{name: "confirm_hours", title: "How long a confirmation or a question of an agent waits for the owner, hours", min: 1, max: 720,
		steps: []string{"1", "2", "6", "12", "24", "48", "72", "168", "336", "720"},
		of:    func(ttl time.Duration) any { return int64(ttl / time.Hour) }},
	{name: "agent_limit", title: "Agent processes that run at once; scripts and tools do not count", min: 1, max: 20,
		steps: []string{"1", "2", "3", "4", "5", "6", "8", "10", "15", "20"},
		of:    func(time.Duration) any { return int64(agentLimit) }},
	{name: "language", title: "Language of the interface; auto follows the device", options: []string{"auto", "en", "ru"},
		of: func(time.Duration) any { return "auto" }},
	{name: "push_text", title: "What a push shows on a locked screen", options: []string{"full", "hidden"},
		of: func(time.Duration) any { return "full" }},
	{name: "time_zone", title: "Time zone of schedules and of the day, such as Europe/Oslo; deck's own when not set", zone: true,
		steps: []string{"UTC", "Europe/London", "Europe/Berlin", "Europe/Oslo", "Europe/Kyiv", "Europe/Moscow", "Asia/Dubai", "Asia/Kolkata",
			"Asia/Shanghai", "Asia/Tokyo", "Australia/Sydney", "America/Sao_Paulo", "America/New_York", "America/Chicago", "America/Los_Angeles"},
		of: func(time.Duration) any { return "" }},
	{name: "module_library", title: "Address of the library of modules, an https link to its index; none when empty", link: true,
		of: func(time.Duration) any { return "" }},
	keeping("keep_undo_days", "Days the copy to undo a change made without you stays; the change's line stays after", 7, 365, days),
	keeping("keep_trigger_runs", "Runs of each trigger kept, the failed ones besides", 100, 10000,
		[]string{"10", "50", "100", "500", "1000", "10000"}),
	keeping("keep_deleted_days", "Days a deleted document or chat topic stays with its revisions or summary", 30, 3650, days),
	keeping("keep_topics_days", "Days a chat topic untouched stays whole; after, its summary stays", 365, 3650, days),
	keeping("keep_runs_days", "Days a run keeps its whole input and result, and the journal of calls, spend and notes its rows; after, a run's start", journalKept, 3650, days),
	keeping("keep_transcripts_days", "Days the transcripts of the agents' programs stay", 30, 3650, days),
	keeping("keep_caches_days", "Days a cache of a module stays untouched", cachesKept, 3650, days),
	{name: "budget_tokens", title: "Tokens a day the module's models may use, every call counted; none when empty", min: 1, max: 1e12,
		steps: []string{"100000", "1000000", "10000000", "100000000"}, budget: true, of: func(time.Duration) any { return "" }},
	{name: "budget_usd", title: "Dollars a day the module's paid calls of models may cost; none when empty", min: 0, max: 1e6,
		steps: []string{"1", "5", "10", "50"}, budget: true, money: true, of: func(time.Duration) any { return "" }},
}

// days are the terms of keeping offered to pick.
var days = []string{"1", "7", "14", "30", "90", "180", "365", "730", "3650"}

// keeping is a term of keeping: a number of days, or of runs, from 1 to max.
func keeping(name, title string, of, max int64, steps []string) def {
	return def{name: name, title: title, min: 1, max: max, steps: steps, keep: true, of: func(time.Duration) any { return of }}
}

// get is the value of a setting of a workspace, its default when the owner set none.
func get(ctx context.Context, q *db.Queries, workspace int64, name string, ttl time.Duration) any {
	d := defs[slices.IndexFunc(defs, func(d def) bool { return d.name == name })]
	v, err := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: "setting:" + name})
	switch {
	case err != nil || v == "":
		return d.of(ttl)
	case d.options != nil || d.zone || d.link:
		return v
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
		return n
	}
	return d.of(ttl)
}

// moduleKey is where a module's own setting is kept; ModulePrefix, the same without the module.
func moduleKey(name string, project int64) string {
	return fmt.Sprintf("%s%d", ModulePrefix(name), project)
}

// ModulePrefix is the key of a module's own setting name before the module's id.
func ModulePrefix(name string) string { return "setting:" + name + "@" }

// Keep is a term of keeping of a module: its own when the owner set one, else that of the workspace, else its default.
// spec: OPS-018
func Keep(ctx context.Context, q *db.Queries, workspace, project int64, name string) int64 {
	if v, err := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: moduleKey(name, project)}); err == nil {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return get(ctx, q, workspace, name, 0).(int64)
}

// OfModule says a module may set a setting of its own: a term of keeping or a daily budget.
func OfModule(name string) bool {
	i := slices.IndexFunc(defs, func(d def) bool { return d.name == name })
	return i >= 0 && (defs[i].keep || defs[i].budget)
}

// Budgets says a setting is a daily budget, which only a module has.
func Budgets(name string) bool {
	i := slices.IndexFunc(defs, func(d def) bool { return d.name == name })
	return i >= 0 && defs[i].budget
}

// Budget is the daily budget the owner set a module, in tokens and in dollars, zero for none. spec: MDL-051
func Budget(ctx context.Context, q *db.Queries, workspace, project int64) (tokens int64, usd float64) {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: moduleKey("budget_tokens", project)})
	tokens, _ = strconv.ParseInt(v, 10, 64)
	v, _ = q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: moduleKey("budget_usd", project)})
	usd, _ = strconv.ParseFloat(v, 64)
	return max(tokens, 0), max(usd, 0)
}

// addedKey keeps how many more daily budgets the owner added a module for one day: "<day> <n>".
const addedKey = "budget_added"

// Added is how many more daily budgets the owner added a module for day, a date of the workspace's zone.
func Added(ctx context.Context, q *db.Queries, workspace, project int64, day string) int64 {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: moduleKey(addedKey, project)})
	on, n, _ := strings.Cut(v, " ")
	if on != day {
		return 0
	}
	added, _ := strconv.ParseInt(n, 10, 64)
	return added
}

// AddBudget adds a module one more daily budget for day.
func AddBudget(ctx context.Context, q *db.Queries, workspace, project int64, day string) error {
	n := Added(ctx, q, workspace, project, day) + 1
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: moduleKey(addedKey, project), Value: fmt.Sprintf("%s %d", day, n)})
}

// SetOf stores a module's own setting Value gave; empty takes a term back to that of the workspace, a budget to none.
func SetOf(ctx context.Context, q *db.Queries, workspace, project int64, name, value string) error {
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: moduleKey(name, project), Value: value})
}

// Language is the language of the interface the workspace picked: auto, en or ru.
func Language(ctx context.Context, q *db.Queries, workspace int64) string {
	return fmt.Sprint(get(ctx, q, workspace, "language", 0))
}

// PushHidden says the pushes of the workspace show only the module they are of, not their text.
func PushHidden(ctx context.Context, q *db.Queries, workspace int64) bool {
	return get(ctx, q, workspace, "push_text", 0) == "hidden"
}

// AgentSlots is how many agent turns the workspace runs at once.
func AgentSlots(ctx context.Context, q *db.Queries, workspace int64) int {
	return int(get(ctx, q, workspace, "agent_limit", 0).(int64))
}

// Library is the address of the index of the library of modules the owner set; empty when none. spec: MOD-028
func Library(ctx context.Context, q *db.Queries, workspace int64) string {
	return fmt.Sprint(get(ctx, q, workspace, "module_library", 0))
}

// Zone is the owner's time zone of the workspace, whose wall clock schedules and the day read; deck's own when unset.
func Zone(ctx context.Context, q *db.Queries, workspace int64) *time.Location {
	name := fmt.Sprint(get(ctx, q, workspace, "time_zone", 0))
	if loc, err := time.LoadLocation(name); err == nil && name != "" {
		return loc
	}
	return time.Local
}

// ConfirmTTL is how long a confirmation of the workspace waits for the owner unless its tool sets its own; ttl when
// the owner set none.
func ConfirmTTL(ctx context.Context, q *db.Queries, workspace int64, ttl time.Duration) time.Duration {
	return time.Duration(get(ctx, q, workspace, "confirm_hours", ttl).(int64)) * time.Hour
}

// autoKey keeps auto mode of a workspace: the end of its term in RFC 3339, or "on" until the owner turns it off.
const autoKey = "auto_mode"

// Auto says auto mode of a workspace is on at now, and until when; a zero until is on until the owner turns it off.
// spec: GATE-041
func Auto(ctx context.Context, q *db.Queries, workspace int64, now time.Time) (until time.Time, on bool) {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: autoKey})
	if v == "on" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339, v)
	return t, err == nil && now.Before(t)
}

// SetAuto turns auto mode of a workspace on until a time, zero for until turned off, or off.
func SetAuto(ctx context.Context, q *db.Queries, workspace int64, on bool, until time.Time) error {
	value := ""
	switch {
	case on && until.IsZero():
		value = "on"
	case on:
		value = until.UTC().Format(time.RFC3339)
	}
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: autoKey, Value: value})
}

// The owner's choices kept beside the settings of the list: the theme a workspace wears, the accounts it turned off
// or removed and the names of its accounts.
const themeKey = "theme"

func offKey(provider string) string { return "off:" + provider }

// Theme is the name of the theme the workspace picked; empty when it picked none.
func Theme(ctx context.Context, q *db.Queries, workspace int64) string {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: themeKey})
	return v
}

// SetTheme puts a theme on the workspace.
func SetTheme(ctx context.Context, q *db.Queries, workspace int64, name string) error {
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: themeKey, Value: name})
}

// Removed is the state of an account the owner removed while deck keeps it itself: a CLI's built-in login, one on a
// node, an agent deck ships.
const Removed = "removed"

// Offs are the accounts of the workspace the owner turned off, each "1", or Removed; one read.
func Offs(ctx context.Context, q *db.Queries, workspace int64) map[string]string {
	rows, _ := q.ListOffSettings(ctx, workspace)
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[strings.TrimPrefix(r.Key, offKey(""))] = r.Value
	}
	return out
}

// SetProviderOff turns an account of the workspace off or on again; on brings a removed one back too.
func SetProviderOff(ctx context.Context, q *db.Queries, workspace int64, account string, off bool) error {
	value := ""
	if off {
		value = "1"
	}
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: offKey(account), Value: value})
}

// RemoveProvider removes an account deck keeps itself: it is off and shows no card until it is turned on again.
func RemoveProvider(ctx context.Context, q *db.Queries, workspace int64, account string) error {
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: offKey(account), Value: Removed})
}

func titleKey(account string) string { return "title:" + account }

// Title is the name the owner gave an account of the workspace; empty when it has none.
func Title(ctx context.Context, q *db.Queries, workspace int64, account string) string {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: titleKey(account)})
	return v
}

// SetTitle names an account of the workspace for the owner; empty takes the name away.
func SetTitle(ctx context.Context, q *db.Queries, workspace int64, account, title string) error {
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: titleKey(account), Value: title})
}

// mascotKey keeps the name the owner gave the mascot. spec: SCR-038
const mascotKey = "mascot_name"

// MascotName is the name the mascot and the master are shown by: the owner's, else Deki in lang.
func MascotName(ctx context.Context, q *db.Queries, workspace int64, lang string) string {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: mascotKey})
	return cmp.Or(v, words.In(lang)["Deki"], "Deki")
}

// Named puts the owner's name of the mascot for its default, Deki or its word in ws, in a text of deck's words; the
// setting is read once, at the first text that names Deki. spec: SCR-038
func Named(ctx context.Context, q *db.Queries, workspace int64) func(ws map[string]string, text string) string {
	var name *string
	return func(ws map[string]string, text string) string {
		def := cmp.Or(ws["Deki"], "Deki")
		if !strings.Contains(text, def) && !strings.Contains(text, "Deki") {
			return text
		}
		if name == nil {
			v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: mascotKey})
			name = &v
		}
		if *name == "" {
			return text
		}
		return strings.NewReplacer(def, *name, "Deki", *name).Replace(text)
	}
}

// SetMascotName names the mascot of the workspace.
func SetMascotName(ctx context.Context, q *db.Queries, workspace int64, name string) error {
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: mascotKey, Value: name})
}

// dockKey keeps the ids of the projects pinned to the dock, in the order pinned. spec: SCR-039
const dockKey = "dock"

// Dock are the ids of the projects of the workspace pinned to the dock, in the order pinned; none on a new deck.
func Dock(ctx context.Context, q *db.Queries, workspace int64) []int64 {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: dockKey})
	var ids []int64
	if v != "" {
		_ = json.Unmarshal([]byte(v), &ids)
	}
	return ids
}

// SetDock keeps the projects pinned to the dock of the workspace, in order.
func SetDock(ctx context.Context, q *db.Queries, workspace int64, ids []int64) error {
	raw, _ := json.Marshal(append([]int64{}, ids...))
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: dockKey, Value: string(raw)})
}

// Marks are what the owner said Got it to on Today, a key each, hidden until it changes; settings_list leaves them
// out. spec: SCR-023
const (
	SeenPauses = "seen_pauses"
	SeenAside  = "seen_aside"
)

// marks are the names of the marks; maxMark bounds the text of one.
var marks = []string{SeenPauses, SeenAside}

const maxMark = 8000

// Seen are the keys a mark of the workspace holds.
func Seen(ctx context.Context, q *db.Queries, workspace int64, mark string) map[string]bool {
	v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: "setting:" + mark})
	out := map[string]bool{}
	for _, k := range strings.Fields(v) {
		out[k] = true
	}
	return out
}

// PauseSeen is the key of a module's pause in the mark SeenPauses: its name and the end of its pause.
func PauseSeen(name, until string) string { return name + "@" + until }

// UnseePause takes every pause of a module out of SeenPauses, whatever its end, so its next pause shows again.
func UnseePause(ctx context.Context, q *db.Queries, workspace int64, name string) error {
	seen := Seen(ctx, q, workspace, SeenPauses)
	n := len(seen)
	maps.DeleteFunc(seen, func(k string, _ bool) bool { return strings.HasPrefix(k, PauseSeen(name, "")) })
	if len(seen) == n {
		return nil
	}
	keys := slices.Sorted(maps.Keys(seen))
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: "setting:" + SeenPauses, Value: strings.Join(keys, " ")})
}

// Value is the stored text of a setting given as text, checked against its definition.
func Value(name, text string) (string, error) {
	if slices.Contains(marks, name) {
		if len(text) > maxMark {
			return "", registry.Invalid("%s is at most %d characters", name, maxMark)
		}
		return strings.Join(strings.Fields(text), " "), nil
	}
	i := slices.IndexFunc(defs, func(d def) bool { return d.name == name })
	if i < 0 {
		return "", registry.Invalid("no setting %q; deck.settings_list names them", name)
	}
	v, err := defs[i].value(text)
	if err != nil {
		return "", err
	}
	if v == "" && !defs[i].link {
		return "", registry.Invalid("give %s a value", name)
	}
	return v, nil
}

// Set stores the value of a setting Value gave.
func Set(ctx context.Context, q *db.Queries, workspace int64, name, value string) error {
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: "setting:" + name, Value: value})
}

// value is the stored text of a setting given as text; empty when it is not given.
func (d def) value(text string) (string, error) {
	text = strings.TrimSpace(text)
	if d.link {
		u, err := url.Parse(text)
		if text != "" && (err != nil || u.Scheme != "https" || u.Hostname() == "") {
			return "", registry.Invalid("%s is an https address, or empty for none", d.name)
		}
		return text, nil
	}
	if d.zone {
		loc, err := time.LoadLocation(text)
		if err != nil || text == "" {
			return "", registry.Invalid("%s is the name of a time zone, such as Europe/Oslo or UTC, or Local for deck's own", d.name)
		}
		return loc.String(), nil
	}
	if text == "" || text == "0" && d.options == nil {
		return "", nil
	}
	if d.options != nil {
		if !slices.Contains(d.options, text) {
			return "", registry.Invalid("%s is one of %s", d.name, strings.Join(d.options, ", "))
		}
		return text, nil
	}
	if d.money {
		f, err := strconv.ParseFloat(strings.TrimPrefix(text, "$"), 64)
		if err != nil || !(f > 0) || f > float64(d.max) {
			return "", registry.Invalid("%s is a sum of dollars above 0, up to %d", d.name, d.max)
		}
		return strconv.FormatFloat(f, 'f', -1, 64), nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < d.min || n > d.max {
		return "", registry.Invalid("%s is from %d to %d", d.name, d.min, d.max)
	}
	return strconv.FormatInt(n, 10), nil
}

// View is a setting of the workspace with its value and its default.
type View struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Value   any    `json:"value"`
	Default any    `json:"default"`
	// Options are the values a setting takes from a list, or those offered for a number.
	Options []string `json:"options,omitempty"`
}

// List is every setting of the workspace, titled in lang; ttl is deck's own wait of a confirmation.
func List(ctx context.Context, q *db.Queries, workspace int64, ttl time.Duration, lang string) []View {
	out := make([]View, 0, len(defs))
	ws := words.In(lang)
	for _, d := range defs {
		if !d.budget {
			out = append(out, View{Name: d.name, Title: cmp.Or(ws[d.title], d.title), Value: get(ctx, q, workspace, d.name, ttl), Default: d.of(ttl), Options: append(d.options, d.steps...)})
		}
	}
	return out
}

// ListOf is the terms of keeping of a module, titled in lang: its own or the workspace's, whose is its default; then
// its daily budgets, empty for none.
func ListOf(ctx context.Context, q *db.Queries, workspace, project int64, lang string) []View {
	out := []View{}
	ws := words.In(lang)
	for _, d := range defs {
		if d.budget {
			v, _ := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: moduleKey(d.name, project)})
			out = append(out, View{Name: d.name, Title: cmp.Or(ws[d.title], d.title), Value: v, Default: "", Options: d.steps})
		}
		if d.keep {
			out = append(out, View{Name: d.name, Title: cmp.Or(ws[d.title], d.title), Value: Keep(ctx, q, workspace, project, d.name),
				Default: get(ctx, q, workspace, d.name, 0), Options: d.steps})
		}
	}
	return out
}

// Names are the names of the settings and of the marks.
func Names() []string {
	out := make([]string, 0, len(defs)+len(marks))
	for _, d := range defs {
		out = append(out, d.name)
	}
	return append(out, marks...)
}
