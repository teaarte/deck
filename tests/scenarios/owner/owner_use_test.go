package owner

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"deck2/internal/store/db"
	"deck2/tests/harness"
)

// useScreens are a module's screens: one with two tabs and one plain.
const useScreens = `, "screens": [
    {"name": "home", "title": "Home", "blocks": [{"type": "tabs", "tabs": [
      {"title": "One", "blocks": [{"type": "table", "title": "Items", "source": {"collection": "items"}, "columns": [{"label": "Name", "bind": "name"}]}]},
      {"title": "Two", "blocks": [{"type": "table", "title": "More", "source": {"collection": "items"}, "columns": [{"label": "Size", "bind": "size"}]}]}]}]},
    {"name": "other", "title": "Other", "blocks": [{"type": "table", "title": "All", "source": {"collection": "items"}, "columns": [{"label": "Name", "bind": "name"}]}]}]`

type moduleUse struct {
	Project string
	Since   string
	Screens []usedRow
	Tabs    []usedRow
	// Commands are the commands of the manifest with their use.
	Commands []usedRow
}

type usedRow struct {
	Screen string
	Name   string
	Last   string `json:"last_used"`
	Weeks  []int64
}

func (u moduleUse) of(rows []usedRow, screen, name string) usedRow {
	for _, r := range rows {
		if r.Screen == screen && r.Name == name {
			return r
		}
	}
	return usedRow{Name: "missing " + name}
}

// TestDeckKeepsWhatTheOwnerUses: deck counts the screens and tabs the owner reads and the commands the owner calls a
// day of the owner's time zone, gives them by week, counts nothing a script does and keeps 13 weeks.
func TestDeckKeepsWhatTheOwnerUses(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	id := e.Project("used", harness.ScriptManifest("main", "", useScreens))
	e.SaveScript("used", "scripts/main.py", harness.DeckCallScript)
	e.Project("spy", harness.ScriptManifest("main", "", ""))
	e.SaveScript("spy", "scripts/main.py", harness.DeckCallScript)
	// A zone whose day is not UTC's now: a day behind before noon, a day ahead after.
	zone := "Etc/GMT+12"
	if e.App.Store.Now().UTC().Hour() >= 12 {
		zone = "Etc/GMT-14"
	}
	e.Must("deck.setting_set", map[string]any{"name": "time_zone", "value": zone}, nil)
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}

	v := e.Read("used", "home", nil)
	e.Read("used", "home", nil)
	tabs := v.Tabs()
	if len(tabs) != 2 {
		t.Fatalf("home shows two tabs: %+v", tabs)
	}
	e.Read("used", "home", map[string]any{"block": tabs[1].ID, "tab": tabs[1].Key})
	// The owner calls main once; its script calls main again, whose script reads the manifest: neither counts. A script
	// reads no screen (deck.screen_get is the owner's and the master's).
	read, _ := json.Marshal(map[string]any{"project": "used"})
	c := e.ScriptCall("used", "used.main", map[string]any{"method": "deck.manifest_get", "form": string(read)})
	var inner struct{ Process int64 }
	if c.Status != 200 || json.Unmarshal([]byte(c.Body), &inner) != nil || inner.Process == 0 {
		t.Fatalf("the script starts main: %+v", c)
	}
	if p := e.WaitState(inner.Process, "done", "error"); !strings.Contains(string(p.Result), `"status": 200`) && !strings.Contains(string(p.Result), `"status":200`) {
		t.Fatalf("the inner script reads the manifest: %s", p.Result)
	}
	e.Tick()

	today := e.App.Store.Now().In(loc).Format(time.DateOnly)
	if today == e.App.Store.Now().UTC().Format(time.DateOnly) {
		t.Fatalf("the day of %s is UTC's: %s", zone, today)
	}
	var u moduleUse
	e.Must("deck.module_use_list", map[string]any{"project": "used"}, &u)
	for _, w := range []struct {
		row        usedRow
		last       string
		count, all int64
	}{
		{u.of(u.Screens, "", "home"), today, 2, 2},
		{u.of(u.Screens, "", "other"), "", 0, 0},
		{u.of(u.Tabs, "home", "One"), "", 0, 0},
		{u.of(u.Tabs, "home", "Two"), today, 1, 1},
		{u.of(u.Commands, "", "main"), today, 1, 1},
		{u.of(u.Commands, "", "publish"), "", 0, 0},
	} {
		var all int64
		for _, n := range w.row.Weeks {
			all += n
		}
		if len(w.row.Weeks) != 13 || w.row.Weeks[0] != w.count || all != w.all || w.row.Last != w.last {
			t.Errorf("%s %s: want %d this week, last %q; got %+v", w.row.Screen, w.row.Name, w.count, w.last, w.row)
		}
	}

	if c := e.ScriptCall("spy", "deck.module_use_list", map[string]any{"project": "used"}); c.Status == 200 {
		t.Errorf("a module without the right reads another's use: %+v", c)
	}

	e.Clock.Add(14 * 7 * 24 * time.Hour)
	e.Tick()
	rows, err := e.App.Store.Q.ListUse(context.Background(), db.ListUseParams{ProjectID: id})
	if err != nil || len(rows) != 0 {
		t.Errorf("the use of 14 weeks ago is gone after a tick: %+v %v", rows, err)
	}
}
