package owner

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestRevokingTheUnusedAsksThenSaysWhatItDid: the yes lists first what the revoke takes, taking nothing; the revoke
// takes just that and says in a line how many rights of how many modules, or none. spec: GATE-019, DGATE-012
func TestRevokingTheUnusedAsksThenSaysWhatItDid(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`))
	e.Project("post", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["c.example"], "why": "posts the news"}`))
	e.Clock.Add(15 * 24 * time.Hour)
	e.Project("fresh", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["d.example"], "why": "reads the weather"}`))

	var parts []struct{ Kind, Name, Project string }
	e.Must("deck.right_unused_list", map[string]any{}, &parts)
	if len(parts) != 2 || !slices.ContainsFunc(parts, func(p struct{ Kind, Name, Project string }) bool {
		return p.Project == "reach" && p.Kind == "right" && p.Name == "reach: its programs reach a.example, b.example and may send its data there"
	}) || slices.ContainsFunc(parts, func(p struct{ Kind, Name, Project string }) bool { return p.Project == "fresh" }) {
		t.Fatalf("the yes lists each unused right by its module and what it lets it do, not the fresh one: %+v", parts)
	}
	given := func(project string) bool {
		var rows []struct{ Right, Answer string }
		e.Must("deck.rights_list", map[string]any{"project": project}, &rows)
		return slices.ContainsFunc(rows, func(r struct{ Right, Answer string }) bool { return r.Right == "network" && r.Answer == "always" })
	}
	if !given("reach") || !given("post") {
		t.Fatal("listing what a revoke takes revokes nothing")
	}

	var groups []struct{ Unused int }
	e.Must("deck.right_groups_list", map[string]any{"by": "module"}, &groups)
	unused := 0
	for _, g := range groups {
		unused += g.Unused
	}
	var did struct {
		Revoked, Modules int
		Line             string
	}
	ru := words.In("ru")["Rights revoked: %d, of modules: %d; each asks again when it next needs it"]
	e.In("ru").Must("deck.right_revoke", map[string]any{}, &did)
	if unused != 3 || did.Revoked != unused || did.Modules != 2 || ru == "" || did.Line != fmt.Sprintf(ru, 3, 2) {
		t.Fatalf("the revoke takes what the yes listed and counts it as the cards do, in the owner's language: %d %+v", unused, did)
	}
	if given("reach") || given("post") || !given("fresh") {
		t.Fatal("the unused rights are revoked, the fresh one stays")
	}
	parts, did = nil, struct {
		Revoked, Modules int
		Line             string
	}{}
	e.Must("deck.right_unused_list", map[string]any{}, &parts)
	e.Must("deck.right_revoke", map[string]any{}, &did)
	if len(parts) != 0 || did.Revoked != 0 || did.Line != "Nothing to revoke: every right given was used in the last 14 days" {
		t.Fatalf("with nothing unused the list is empty and the line says nothing went: %+v %+v", parts, did)
	}
}

// TestRightsReadByModule: right_groups_list by module is one row a module that declares a right, with how many
// subjects it was given and how many went unused; deck's own master apart. spec: GATE-019, DGATE-012
func TestRightsReadByModule(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`))
	e.Clock.Add(15 * 24 * time.Hour)
	e.Project("fresh", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["c.example"], "why": "reads the weather"}`,
		`{"right": "send", "what": ["work"], "why": "acts for you"}`))

	var rows []struct {
		Right, Project, Title, Icon, Text string
		Given, Unused                     int
	}
	e.Must("deck.right_groups_list", map[string]any{"by": "module"}, &rows)
	if len(rows) != 2 {
		t.Fatalf("one row a module with rights, the master apart: %+v", rows)
	}
	for _, r := range rows {
		ok := r.Right == "" && r.Title == r.Project && r.Icon != "" && map[string][2]int{"reach": {2, 2}, "fresh": {1, 0}}[r.Project] == [2]int{r.Given, r.Unused}
		if !ok || r.Text != map[string]string{"reach": "given: 2 · unused 14 days or more: 2", "fresh": "given: 1"}[r.Project] {
			t.Fatalf("a module's row counts what it was given and what went unused: %+v", rows)
		}
	}
	rows = nil
	e.Must("deck.right_groups_list", map[string]any{"by": "module", "project": "fresh"}, &rows)
	if len(rows) != 1 || rows[0].Project != "fresh" {
		t.Fatalf("by module of one project is its row alone: %+v", rows)
	}
	rows = nil
	e.Must("deck.right_groups_list", nil, &rows)
	if len(rows) != 7 || rows[0].Right == "" || rows[0].Project != "" {
		t.Fatalf("by right stays a group a right of the catalog: %+v", rows)
	}
}
