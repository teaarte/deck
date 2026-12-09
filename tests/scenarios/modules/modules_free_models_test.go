package modules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	deckhome "deck2/internal/home"
	"deck2/tests/harness"
)

// TestFreeModelsRemovesItsSpareModelBrokenForAWeek: the starter removes a model deck marks spare for it once broken for
// a week, with an undo; an assigned, a fresh, a tested and the owner's model stay, and the owner is asked nothing.
func TestFreeModelsRemovesItsSpareModelBrokenForAWeek(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "mine", "kind": "text", "free": true}, nil)
	var imported struct{ ID int64 }
	e.Must("deck.project_import", map[string]any{"starter": "free-models"}, &imported)
	e.Must("deck.project_enable", map[string]any{"project": "free-models", "revision": e.ManifestRevision("free-models")}, nil)
	// Sending asks the first time; the owner lets the module remove its own models always.
	e.Grant("free-models", "send", "deck.model_delete")

	names := []string{"spare", "used", "fresh", "tested"}
	var recs []map[string]any
	for _, n := range names {
		recs = append(recs, map[string]any{"source": "openrouter", "model_id": n, "name": n, "status": "rated"})
	}
	var w struct{ IDs []int64 }
	e.Must("deck.record_upsert", map[string]any{"project": "free-models", "collection": "models", "records": harness.Jsonl(recs...)}, &w)
	for _, id := range w.IDs {
		e.WaitState(e.Start("free-models", "add", map[string]any{"id": id}), "done")
		e.Answer(e.WaitAsk().ID, "allow")
	}
	// an assignment of a project the module never read
	e.Project("films", harness.PlainManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/used"}}, nil)
	today, week := time.Now().Format(time.DateOnly), time.Now().AddDate(0, 0, -8).Format(time.DateOnly)
	var trials []map[string]any
	for _, n := range append(names, "mine") {
		trials = append(trials, map[string]any{"target": "films/-/text", "model": "openrouter/" + n, "day": week, "until": week, "whole": true})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "free-models", "collection": "trials", "records": harness.Jsonl(trials...)}, nil)
	e.Must("deck.record_upsert", map[string]any{"project": "free-models", "collection": "proposals", "records": harness.Jsonl(map[string]any{
		"target": "films/-/text", "project": "films", "role": "text", "status": "ready", "proposed": "openrouter/tested", "test": "ok", "day": today})}, nil)
	path := filepath.Join(deckhome.Layout(e.Home).Data(imported.ID), "idle.json")
	idle, _ := json.Marshal(map[string]string{"openrouter/spare": week, "openrouter/used": week, "openrouter/tested": week, "openrouter/mine": week})
	if err := os.WriteFile(path, idle, 0o600); err != nil {
		t.Fatal(err)
	}

	var out struct{ Removed, Asked, Refused []string }
	p := e.WaitState(e.Start("free-models", "prune", nil), "done", "error")
	if json.Unmarshal(p.Result, &out) != nil || !slices.Equal(out.Removed, []string{"openrouter/spare"}) || len(out.Asked)+len(out.Refused) != 0 {
		t.Fatalf("only its spare model broken for a week goes: %+v", p)
	}
	var list struct{ Models []struct{ Name string } }
	e.Must("deck.models_list", nil, &list)
	for _, n := range []string{"openrouter/used", "openrouter/fresh", "openrouter/tested", "openrouter/mine"} {
		if !slices.ContainsFunc(list.Models, func(m struct{ Name string }) bool { return m.Name == n }) {
			t.Fatalf("%s stays: %+v", n, list.Models)
		}
	}
	var feed []struct {
		Text    string `json:"text"`
		CanUndo bool   `json:"can_undo"`
	}
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != 1 || !feed[0].CanUndo || !strings.Contains(feed[0].Text, "openrouter/spare") {
		t.Fatalf("the owner sees the removal with its undo: %+v", feed)
	}
	if asks := e.Asks(); len(asks) != 0 {
		t.Fatalf("a model deck does not mark spare is never asked for: %+v", asks)
	}
	b, _ := os.ReadFile(path)
	if string(b) != `{"openrouter/fresh": "`+today+`"}` {
		t.Fatalf("the week of a fresh one counts from today; a tested, assigned or foreign one is forgotten: %s", b)
	}
}

// freeModelsCard is what widget_get gives of the starter's card: its node, skin, blocks and their data.
type freeModelsCard struct {
	Root  string
	Nodes map[string]struct {
		Kind     string
		Title    string
		Children []string
		Props    struct{ Topics []string }
		Widget   struct {
			Sizes []string
			Skin  *struct{ Look struct{ Glow float64 } }
		}
	}
	Data map[string]struct {
		State string
		Value any
		Items []struct{ Title string }
	}
}

// TestTheFreeModelsCardIsALivingWidget: the starter's card is a widget of what it tracks, read from its own records
// with the skin it ships, read again after a record, and its button runs its own command.
func TestTheFreeModelsCardIsALivingWidget(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.project_import", map[string]any{"starter": "free-models"}, nil)
	e.Must("deck.project_enable", map[string]any{"project": "free-models", "revision": e.ManifestRevision("free-models")}, nil)
	read := func(lang string) freeModelsCard {
		var c freeModelsCard
		e.Must("deck.widget_get", map[string]any{"project": "free-models", "lang": lang}, &c)
		return c
	}
	c := read("ru")
	node := c.Nodes[c.Root]
	w := node.Widget
	kinds := []string{}
	for _, id := range node.Children {
		kinds = append(kinds, c.Nodes[id].Kind)
	}
	if !slices.Equal(w.Sizes, []string{"1x1", "2x1", "2x2"}) || !slices.Equal(kinds, []string{"stat", "list", "chart", "actions"}) ||
		c.Nodes[node.Children[0]].Title == "" || c.Nodes[node.Children[0]].Title == "Strong free models" {
		t.Fatalf("the card is a widget of blocks, in the owner's language: %+v", c)
	}
	strong, alert, rated, buttons := node.Children[0], node.Children[1], node.Children[2], node.Children[3]
	if w.Skin == nil || w.Skin.Look.Glow != 0.35 {
		t.Fatalf("the card wears the skin the starter ships: %+v", w.Skin)
	}
	if c.Data[alert].State != "empty" || !slices.Contains(node.Props.Topics, "collection") {
		t.Fatalf("a module with no records yet gives empty blocks that follow its collections: %+v %v", c.Data, node.Props.Topics)
	}

	put := func(collection string, recs ...map[string]any) {
		e.Must("deck.record_upsert", map[string]any{"project": "free-models", "collection": collection, "records": harness.Jsonl(recs...)}, nil)
	}
	put("models", map[string]any{"source": "openrouter", "model_id": "a", "name": "A", "status": "rated", "score": 8},
		map[string]any{"source": "openrouter", "model_id": "b", "name": "B", "status": "rated", "score": 4},
		map[string]any{"source": "openrouter", "model_id": "c", "name": "C", "status": "new"})
	put("alerts", map[string]any{"model": "openrouter/old", "active": true, "day": "2026-12-01"},
		map[string]any{"model": "openrouter/newer", "active": true, "day": "2026-12-05"},
		map[string]any{"model": "openrouter/fixed", "active": false, "day": "2026-12-06"})
	put("digests", map[string]any{"day": "2026-12-05", "text": "x", "rated": 3}, map[string]any{"day": "2026-12-04", "text": "x", "rated": 5})
	d := read("").Data
	if d[strong].Value != 1.0 || len(d[alert].Items) != 1 || d[alert].Items[0].Title != "openrouter/newer" ||
		!strings.Contains(fmt.Sprint(d[rated].Value), "[5 3]") {
		t.Fatalf("the blocks are what the module tracks: strong models, the newest alert, rated by day: %+v", d)
	}
	put("models", map[string]any{"source": "nvidia", "model_id": "d", "name": "D", "status": "rated", "score": 9})
	if d := read("").Data; d[strong].Value != 2.0 {
		t.Fatalf("a record written changes the blocks: %+v", d[strong])
	}

	acts, _ := read("").Data[buttons].Value.([]any)
	act, _ := slices.Concat(acts, []any{nil})[0].(map[string]any)
	if len(acts) != 1 || act["command"] != "free-models.collect" {
		t.Fatalf("one button of its own commands: %+v", acts)
	}
	params, _ := act["params"].(map[string]any)
	var run struct{ Process int64 }
	e.Must("free-models.collect", params, &run)
	if run.Process == 0 {
		t.Fatalf("the button runs its command")
	}
	e.WaitState(run.Process, "done", "error")
}
