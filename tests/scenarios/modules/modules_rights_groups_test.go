package modules

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/store/db"
	"deck2/tests/harness"
)

// group is a row of deck.right_groups_list.
type group struct {
	Right          string
	Given, Unused  int
	Text, Title    string
	Icon           string
	Subjects       []string
	UnusedDays     int `json:"unused_days"`
	Answer, Module string
}

// TestRightsShowByGroupsWithTheirCounts: a card a group with its given and unused opens its modules, like rights folded,
// answers from deck, a revoke of the unused; a module's rights only in its window. spec: GATE-019, DGATE-012
func TestRightsShowByGroupsWithTheirCounts(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`))
	e.Clock.Add(15 * 24 * time.Hour)
	e.Project("fresh", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["c.example"], "why": "reads the weather"}`))
	var cols []string
	for _, c := range []string{"a", "b", "c", "d", "e", "f"} {
		cols = append(cols, `{"name": "`+c+`", "description": "Notes", "key": "title", "schema": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}`)
	}
	e.Project("store", harness.Manifest(`{"collections": [`+strings.Join(cols, ", ")+`], "commands": [`+harness.AgentCommand("work", "")+`]}`))
	shelf := e.Project("shelf", harness.Declare(harness.PlainManifest,
		`{"right": "data", "what": ["store.a", "store.b", "store.c", "store.d", "store.e", "store.f"], "why": "sorts the store"}`,
		`{"right": "send", "what": ["work", "deck.model_delete"], "why": "acts for you"}`))
	// The mark a run that wrote a page into the module's data leaves; the runs tests make it by a real run.
	if err := e.App.Store.Tx(t.Context(), func(ctx context.Context, q *db.Queries) error {
		return q.MarkProjectUntrusted(ctx, db.MarkProjectUntrustedParams{Untrusted: "a page it read", ID: shelf})
	}); err != nil {
		t.Fatal(err)
	}

	var groups []group
	e.Must("deck.right_groups_list", nil, &groups)
	byRight := map[string]group{}
	for _, g := range groups {
		byRight[g.Right] = g
	}
	if len(groups) != 7 || byRight["network"].Given != 3 || byRight["network"].Unused != 2 || byRight["data"].Given != 6 || byRight["data"].Unused != 0 {
		t.Fatalf("a group a right of the catalog, with the subjects given and those unused 14 days, deck's own apart: %+v", groups)
	}

	tab := map[string]any{"tab": "Rights"}
	v := e.View("", "settings", tab)
	for _, b := range v.All() {
		if b.Kind == "list" && b.Title == "Rights" && b.In["dialog"] == nil {
			t.Fatal("Settings → Rights lays out no list of every right by module outside a module's window")
		}
	}
	cards := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Rights by group", tab)["items"])
	i := slices.IndexFunc(cards, func(it harness.ListItem) bool { return it.Title == "Network" })
	if len(cards) != 7 || i < 0 || cards[i].Text != "given: 3 · unused 14 days or more: 2" || cards[i].Tone != "warn" || !harness.HasVerb(cards[i].Actions, "open") {
		t.Fatalf("a card a group says how many are given and unused and opens the group: %+v", cards)
	}

	network := map[string]any{"tab": "Rights", "dialog": "right", "params": `{"right": "network"}`}
	d := dialogBlock(e, "By module", network)
	items := harness.BlockData[[]harness.ListItem](t, d["items"])
	if len(items) != 2 || items[0].Group == items[1].Group {
		t.Fatalf("the network's modules, the hosts of one a line: %+v", items)
	}
	for _, it := range items {
		if !slices.ContainsFunc(it.Actions, func(a map[string]any) bool { return a["command"] == "deck.right_set" && a["verb"] == "revoke" }) {
			t.Fatalf("each line revokes at one tap: %+v", it)
		}
	}
	var head []map[string]any
	_ = json.Unmarshal(d["head"], &head)
	revoke := slices.IndexFunc(head, func(a map[string]any) bool { return a["command"] == "deck.right_revoke" })
	if revoke < 0 {
		t.Fatalf("the group revokes what it left unused: %+v", head)
	}
	if code, out := e.Press(head[revoke]); code != 200 {
		t.Fatalf("the revoke of the unused: %d %s", code, out)
	}
	var rows []group
	e.Must("deck.rights_list", nil, &rows)
	for _, r := range rows {
		if r.Right == "network" && r.Module == "reach" && r.Answer != "" || r.Right == "network" && r.Module == "fresh" && r.Answer != "always" {
			t.Fatalf("the unused hosts are revoked, the fresh one stays: %+v", r)
		}
	}

	data := harness.BlockData[[]harness.ListItem](t, dialogBlock(e, "By module", map[string]any{"tab": "Rights", "dialog": "right", "params": `{"right": "data"}`})["items"])
	var folded, trust []harness.ListItem
	for _, it := range data {
		if strings.Contains(it.Title, "and 3 more") {
			folded = append(folded, it)
		}
		if slices.ContainsFunc(it.Actions, func(a map[string]any) bool { return a["command"] == "deck.project_trust" }) {
			trust = append(trust, it)
		}
	}
	if len(folded) != 1 || len(strings.Split(folded[0].Details, "\n")) != 6 {
		t.Fatalf("the six collections of one module are one line that unfolds: %+v", data)
	}
	if len(trust) != 1 || !strings.Contains(trust[0].Text, "asks you before it goes out of deck") {
		t.Fatalf("trusting a module's data is said in words: %+v", trust)
	}

	mine := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("shelf", "settings", "Rights", nil)["items"])
	i = slices.IndexFunc(mine, func(it harness.ListItem) bool { return it.Group == "Sending in your name" })
	if i < 0 || mine[i].Title != "it acts in your name: Work, Remove model" || mine[i].Details != "" ||
		!labelled(mine[i].Actions, "Allow always") || !labelled(mine[i].Actions, "Say no") || !labelled(mine[i].Actions, "Details") {
		t.Fatalf("a module's rights say its commands by their titles, the names in its one Details, its answers from deck: %+v", mine)
	}
}

// TestTheRevokeCardIsTrueAboutUnusedRights: the card Revoke? stands only while a right went unused for 14 days, and a
// right not given yet is not called never used. spec: GATE-019, DGATE-012
func TestTheRevokeCardIsTrueAboutUnusedRights(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example"], "why": "reads the news"}`,
		`{"right": "send", "what": ["work"], "why": "acts for you"}`))
	tab := map[string]any{"tab": "Rights"}
	revoke := e.SettingsBlock("Revoke?", tab)
	if v := string(revoke["value"]); (v != "" && v != "null") || !strings.Contains(string(revoke["empty"]), "No right has gone unused for 14 days yet") {
		t.Fatalf("a right given today is not offered to revoke, and the card says so truly: %s %s", v, revoke["empty"])
	}
	var rows []struct{ Right, Answer, State string }
	e.Must("deck.rights_list", map[string]any{"project": "reach"}, &rows)
	for _, r := range rows {
		if r.Right == "network" && (r.Answer != "always" || !strings.Contains(r.State, "never used")) || r.Right == "send" && (r.Answer != "" || strings.Contains(r.State, "never used")) {
			t.Fatalf("a right given and not used says so; one not given is not called never used: %+v", rows)
		}
	}
	e.Clock.Add(15 * 24 * time.Hour)
	got := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Unused rights", map[string]any{"tab": "Rights", "dialog": "unused"})["items"])
	if len(got) != 1 || !strings.Contains(got[0].Title, "a.example") || !harness.HasVerb(got[0].Actions, "revoke") {
		t.Fatalf("a right unused for 15 days stands in Revoke? with its revoke: %+v", got)
	}
}

// labelled says a button of acts bears the label.
func labelled(acts []map[string]any, label string) bool {
	return slices.ContainsFunc(acts, func(a map[string]any) bool { return a["label"] == label })
}

// dialogBlock is the data of the block of Settings with this title in the dialog extra opens.
func dialogBlock(e *harness.Env, title string, extra map[string]any) harness.Data {
	e.T.Helper()
	b := e.Read("", "settings", extra).Find(title)
	if b == nil {
		e.T.Fatalf("settings %v has no block %q", extra, title)
	}
	return b.Data
}
