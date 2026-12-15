package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// tabOf is the tab of a view by its key.
func tabOf(t *testing.T, v *harness.View, key string) *harness.Tab {
	t.Helper()
	for _, tab := range v.Tabs() {
		if tab.Key == key {
			return tab
		}
	}
	t.Fatalf("no tab %q", key)
	return nil
}

// TestAModuleSettingsSayWhatFailedAndWhatItsAgentsRemember: Schedule opens on what did not pass, then the next
// runs; Memory lists a lesson its agent wrote, apart from its files. spec: SCR-025, DSCR-021, SCR-024, MST-017
func TestAModuleSettingsSayWhatFailedAndWhatItsAgentsRemember(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if !strings.Contains(c.Req.Prompt, "Do work.") {
			return harness.Ok(ctx, c)
		}
		// A lesson of its command, which an agent's run writes by itself.
		pid := regexp.MustCompile(`as deck process (\d+)`).FindStringSubmatch(c.Req.Prompt)[1]
		lesson := "---\nname: site-waits\ndescription: the site answers after a minute\ntype: lesson\nsource: process:" + pid +
			"\ncommand: work\n---\n\nThe site answers after a minute.\n"
		if out, bad := c.Tool(ctx, "document_save", map[string]any{"name": "memory/site-waits.md", "kind": "memory", "text": lesson}); bad {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", ""), harness.AgentCommand("sum", `{"type": "object", "properties": {"process": {"type": "integer", "format": "process"}}}`)},
		[]string{`{"command": "work", "cron": "0 9 * * *"}`, `{"command": "sum", "after": "work"}`}))
	var ts []struct {
		ID          int64
		Command     string
		LastProcess int64 `json:"last_process"`
	}
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	head := ts[slices.IndexFunc(ts, func(x struct {
		ID          int64
		Command     string
		LastProcess int64 `json:"last_process"`
	}) bool {
		return x.Command == "work"
	})]
	e.Must("deck.trigger_run", map[string]any{"trigger": head.ID}, nil)
	e.Must("deck.triggers_list", map[string]any{"project": "digest"}, &ts)
	for _, x := range ts {
		if x.Command == "work" {
			e.WaitState(x.LastProcess, "error")
		}
	}

	v := e.View("digest", "settings", nil)
	var keys []string
	for _, tab := range v.Tabs() {
		keys = append(keys, tab.Key)
	}
	if fmt.Sprint(keys) != "[General Models Memory Files Schedule Access Rights Health]" {
		t.Fatalf("a module's settings have Memory after Models and no tab of Deki: %v", keys)
	}

	r := e.View("digest", "settings", map[string]any{"tab": "Schedule"})
	runs := tabOf(t, r, "Schedule")
	var shown []*harness.Block
	for _, b := range runs.Blocks {
		if b.Kind == "dialog" {
			if b.Fields["button"] != false {
				t.Fatalf("a dialog of the schedule opens by its address, with no button of its own: %+v", b.Fields)
			}
			continue
		}
		shown = append(shown, b)
	}
	if len(shown) == 0 || shown[0].Title != "Did not pass" {
		t.Fatalf("Schedule opens on what did not pass: %+v", shown)
	}
	failed := shown[0].Items()
	if len(failed) != 1 || failed[0].Title != "work" || failed[0].Tone != "error" || failed[0].Text == "" {
		t.Fatalf("what did not pass is the failed command with why: %+v", failed)
	}
	if !slices.ContainsFunc(failed[0].Actions, func(a map[string]any) bool { return a["command"] == "deck.trigger_run" && a["primary"] == true }) {
		t.Fatalf("a failed command runs again by its first button: %+v", failed[0].Actions)
	}
	next := r.Block("Next runs").Rows()
	if len(next) != 1 {
		t.Fatalf("Next is a row a chain, its follower on the head's line: %+v", next)
	}
	if b, _ := json.Marshal(next[0]); !strings.Contains(string(b), "work → sum") {
		t.Fatalf("the head of a chain says what runs after it: %s", b)
	}

	m := e.View("digest", "settings", map[string]any{"tab": "Memory"})
	memory := tabOf(t, m, "Memory")
	if len(memory.Blocks) == 0 || memory.Blocks[0].Title != "Memory" {
		t.Fatalf("the Memory tab lists the module's memory: %+v", memory.Blocks)
	}
	items := m.Block("Memory").Items()
	if !slices.ContainsFunc(items, func(it harness.ListItem) bool { return it.Title == "site-waits" }) {
		t.Fatalf("the Memory tab lists the lesson the module's agent wrote: %+v", items)
	}
	var folder struct{ Entries []struct{ Name string } }
	e.Must("deck.files_folder_list", map[string]any{"path": "digest/documents"}, &folder)
	for _, f := range folder.Entries {
		if strings.Contains(f.Name, "site-waits") {
			t.Fatalf("a module's files no longer list its memory: %+v", folder.Entries)
		}
	}
}

// TestTheMastersSettingsOpenOnDeki: the master's settings open on Deki's name and look in place of General, whose Rename names
// Deki and which offers no reset; a module keeps General. spec: SCR-025, SCR-038
func TestTheMastersSettingsOpenOnDeki(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))
	v := e.View("master", "settings", nil)
	tabs := v.Tabs()
	if len(tabs) == 0 || tabs[0].Key != "Name and look" || slices.ContainsFunc(tabs, func(t *harness.Tab) bool { return t.Key == "General" }) {
		t.Fatalf("the master's first tab is Deki's, in place of General: %+v", tabs)
	}
	if first := e.View("digest", "settings", nil).Tabs(); first[0].Key != "General" || slices.ContainsFunc(first, func(t *harness.Tab) bool { return t.Key == "Name and look" }) {
		t.Fatalf("a module's settings keep General and show no tab of Deki: %+v", first)
	}
	var form struct {
		Commands []struct {
			Name  string
			Input struct{ Properties map[string]any }
		}
	}
	if err := json.Unmarshal(e.ScreenForm("master", "settings", "deck.mascot_set")["value"], &form); err != nil || len(form.Commands) != 1 {
		t.Fatalf("Deki's tab is the form of its name: %v %+v", err, form)
	}
	if fields := slices.Sorted(maps.Keys(form.Commands[0].Input.Properties)); !slices.Equal(fields, []string{"name"}) {
		t.Fatalf("the form of Deki's tab shows its name alone, no frame and no reset: %v", fields)
	}
	var acts []map[string]any
	for _, b := range v.Kind("actions") {
		var as []map[string]any
		_ = json.Unmarshal(b.Data["value"], &as)
		acts = append(acts, as...)
	}
	if n := len(slices.DeleteFunc(slices.Clone(acts), func(a map[string]any) bool { return a["chat"] != true || a["draft"] == nil })); n != 2 {
		t.Fatalf("Deki's tab asks Deki in the chat for a new look, from words or a picture: %+v", acts)
	}
	e.Must(form.Commands[0].Name, map[string]any{"name": "Bat"}, nil)
	var m struct{ Name string }
	e.Must("deck.mascot_get", nil, &m)
	if m.Name != "Bat" {
		t.Fatalf("Rename on Deki's tab names Deki: %+v", m)
	}
	renamed := tabOf(t, e.View("master", "settings", nil), "Name and look")
	var reset map[string]any
	for _, b := range renamed.Blocks {
		var as []map[string]any
		_ = json.Unmarshal(b.Data["value"], &as)
		for _, a := range as {
			if params, _ := a["params"].(map[string]any); fmt.Sprint(params["reset"]) == "true" {
				reset = a
			}
		}
	}
	if f := formIn(t, e, "master", "Name and look", "deck.mascot_set", nil); f.Values["name"] != "Bat" || reset != nil {
		t.Fatalf("the Name field holds the new name and the tab offers no reset of Deki: %+v %+v", f.Values, reset)
	}
}

// TestAModulesRightsHoldItsBudgetAndOpenTheirDetails: Rights holds the module's own daily budget, and a row of a
// right opens the dialog of its details, as a request's Details does. spec: MDL-051, DMDL-032, GATE-042, DGATE-029
func TestAModulesRightsHoldItsBudgetAndOpenTheirDetails(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("reach", harness.ScriptManifest("go", "", `, "rights": [{"right": "network", "what": ["*"], "why": "reads the news"}]`))
	v := e.View("reach", "settings", map[string]any{"tab": "Rights"})
	if !slices.ContainsFunc(v.Dialogs(), func(d *harness.Block) bool { return d.Fields["name"] == "budget" && d.Fields["button"] != false }) {
		t.Fatalf("the budget opens from Rights by its own button: %v", v.Paths())
	}
	budget := e.View("reach", "settings", map[string]any{"tab": "Rights", "dialog": "budget"}).Block("Daily budget").Rows()
	var names []string
	for _, r := range budget {
		names = append(names, fmt.Sprint(r.Cells[0]))
	}
	if len(budget) != 2 {
		t.Fatalf("Rights shows the module's budget of tokens and of dollars: %v", names)
	}
	edit := budget[0].Actions[0]
	params, _ := edit["params"].(map[string]any)
	if edit["command"] != "deck.setting_set" || params["project"] != "reach" {
		t.Fatalf("a budget set on Rights is the module's own: %+v", edit)
	}
	in := map[string]any{"value": "100000"}
	for k, x := range params {
		in[k] = x
	}
	e.Must("deck.setting_set", in, nil)
	var own, ws []struct {
		Name  string
		Value any
	}
	e.Must("deck.settings_list", map[string]any{"project": "reach"}, &own)
	e.Must("deck.settings_list", nil, &ws)
	set := slices.ContainsFunc(own, func(r struct {
		Name  string
		Value any
	}) bool {
		return r.Name == params["name"] && fmt.Sprint(r.Value) == "100000"
	})
	if !set || slices.ContainsFunc(ws, func(r struct {
		Name  string
		Value any
	}) bool {
		return strings.HasPrefix(r.Name, "budget_")
	}) {
		t.Fatalf("the budget is the module's, the workspace has none: own %+v, workspace %+v", own, ws)
	}

	var details map[string]any
	for _, a := range v.Block("Rights").Actions() {
		if a["label"] == "Details" {
			details, _ = a["params"].(map[string]any)
		}
	}
	// The params the Details press of a request carries (asks/said.go).
	asked := map[string]any{"tab": "Rights", "dialog": "right_details", "right": "network", "subject": "*"}
	if fmt.Sprint(details) != fmt.Sprint(asked) {
		t.Fatalf("a row of Rights opens the dialog of its details as a request's Details does: %+v", details)
	}
	raw, _ := json.Marshal(asked)
	d := e.View("reach", "settings", map[string]any{"tab": "Rights", "dialog": "right_details", "params": string(raw)}).Block("Details of a right")
	b, _ := json.Marshal(d.Items())
	if !strings.Contains(string(b), "any site") || !strings.Contains(string(b), "items") {
		t.Fatalf("the details of the network say any site and the module's collection: %s", b)
	}
	ru := e.View("reach", "settings", map[string]any{"tab": "Rights", "dialog": "right_details", "params": string(raw), "lang": "ru"}).Block(words.In("ru")["Details of a right"])
	if b, _ := json.Marshal(ru.Items()); strings.Contains(string(b), "Its data") || !strings.Contains(string(b), words.In("ru")["Its data that may go out"]) {
		t.Fatalf("the details say their words in the owner's language: %s", b)
	}
}

// TestAModulesRightsRevokeTheUnusedAfterAYesThatListsThem: the module's own Rights tab asks before it revokes what the
// module left unused, listing it as the Rights of Settings do, and the press says what it did.
func TestAModulesRightsRevokeTheUnusedAfterAYesThatListsThem(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`))
	e.Clock.Add(15 * 24 * time.Hour)
	var head []map[string]any
	_ = json.Unmarshal(e.View("reach", "settings", map[string]any{"tab": "Rights"}).Block("Rights").Data["head"], &head)
	var revoke map[string]any
	for _, a := range head {
		if a["label"] == "Revoke the unused" {
			revoke = a
		}
	}
	params, _ := revoke["params"].(map[string]any)
	if revoke["confirm"] != true || revoke["parts"] != "deck.right_unused_list" || params["project"] != "reach" {
		t.Fatalf("the tab revokes what the module left unused after a yes that lists it: %+v", head)
	}
	var parts []map[string]any
	e.Must("deck.right_unused_list", params, &parts)
	if len(parts) != 1 || !strings.Contains(fmt.Sprint(parts[0]["name"]), "a.example, b.example") {
		t.Fatalf("the yes lists the right the revoke takes, with both its sites: %+v", parts)
	}
	if code, out := e.Press(revoke); code != 200 || !strings.Contains(string(out), "Rights revoked: 2") {
		t.Fatalf("the revoke says what it did: %d %s", code, out)
	}
}

// TestAModulesDialogsARowOpensHaveNoButtonOfTheirOwn: a dialog a row opens with its params draws no head button, which
// would open its form with none.
func TestAModulesDialogsARowOpensHaveNoButtonOfTheirOwn(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("reach", harness.PlainManifest)
	seen := map[string]any{}
	for _, tab := range []string{"Models", "Access"} {
		for _, b := range tabOf(t, e.View("reach", "settings", map[string]any{"tab": tab}), tab).Blocks {
			if name := fmt.Sprint(b.Fields["name"]); b.Kind == "dialog" {
				seen[name] = b.Fields["button"]
			}
		}
	}
	if seen["assign"] != false || seen["edit-folder"] != false {
		t.Fatalf("the fallbacks of a role and the change of a folder open from their row alone: %v", seen)
	}
	if _, ok := seen["secret"]; !ok || seen["secret"] == false {
		t.Fatalf("a secret of a free name is set from the head of Access: %v", seen)
	}
}
