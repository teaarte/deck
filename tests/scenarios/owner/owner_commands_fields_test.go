package owner

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode"

	"deck2/tests/harness"
)

// TestFieldsMeanOneThing: fields are paths from the root in records_list as in any read; refusals, health and rights
// speak plainly. spec: CMD-033
func TestFieldsMeanOneThing(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithACP(harness.NewACP(t), harness.AcpLLM(t)))
	e.Project("notes", harness.Manifest(`{"collections": [
    {"name": "notes", "description": "A note.", "key": "title", "display": "'Note ' + title",
     "schema": {"type": "object", "properties": {"title": {"type": "string"}, "body": {"type": "string"}}, "required": ["title"]}},
    {"name": "tags", "description": "A tag.", "key": "name",
     "schema": {"type": "object", "properties": {"name": {"type": "string"}}, "required": ["name"]}}],
  "rights": [{"right": "network", "what": ["example.com"], "why": "reads pages"}]}`))
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes",
		"records": "{\"title\": \"a\", \"body\": \"one\"}\n{\"title\": \"b\", \"body\": \"two\"}"}, nil)

	var rows []map[string]any
	e.Must("deck.records_list", map[string]any{"project": "notes", "collection": "notes", "fields": []string{"data.title"}}, &rows)
	if len(rows) != 2 {
		t.Fatalf("records_list gives both records: %v", rows)
	}
	for _, r := range rows {
		d, _ := r["data"].(map[string]any)
		if len(r) != 1 || len(d) != 1 || d["title"] == nil {
			t.Fatalf("records_list with data.title gives each row only that path: %v", rows)
		}
	}
	var titles []map[string]any
	e.Must("deck.records_list", map[string]any{"project": "notes", "collection": "notes", "fields": []string{"title"}}, &titles)
	for _, r := range titles {
		if _, ok := r["data"]; ok || len(r) != 1 || !strings.HasPrefix(fmt.Sprint(r["title"]), "Note ") {
			t.Fatalf("records_list with title gives the title of the row and nothing of the data: %v", titles)
		}
	}
	e.Refused("deck.records_list", map[string]any{"project": "notes", "collection": "nope"}, http.StatusUnprocessableEntity, "its collections are notes, tags")

	// Ok rows with notes as their writers leave them, beside the scripts row deck writes at start.
	for _, q := range []string{
		`INSERT OR REPLACE INTO health (subject, status, error) VALUES ('update', 'ok', 'deck v0.2.0 is the latest')`,
		`INSERT OR REPLACE INTO health (subject, status, error) VALUES ('snapshot', 'ok', 'deck-20261204.tar.gz')`,
		`INSERT OR REPLACE INTO health (workspace_id, subject, status, error) VALUES (1, 'limit:acp', 'ok', '30 percent of the limit used')`,
		`INSERT OR REPLACE INTO health (workspace_id, subject, status, error) VALUES (1, 'model:spare', 'warning', 'the model is slow')`,
	} {
		e.SQL(q)
	}
	var all, problems []map[string]any
	e.Must("deck.health_list", nil, &all)
	for _, subject := range []string{"scripts", "update", "snapshot", "limit:acp"} {
		if !slices.ContainsFunc(all, func(h map[string]any) bool { return h["subject"] == subject && h["status"] == "ok" && h["text"] != nil }) {
			t.Fatalf("the ok row %s says its note in text: %v", subject, all)
		}
	}
	for _, h := range all {
		if h["status"] == "ok" && h["error"] != "" {
			t.Fatalf("no ok row has an error: %v", h)
		}
	}
	e.Must("deck.health_list", map[string]any{"problems": true}, &problems)
	i := slices.IndexFunc(all, func(h map[string]any) bool { return h["subject"] == "provider:acp" })
	if i < 0 {
		t.Fatalf("the agent's self-check has a row: %v", all)
	}
	if h := all[i]; h["status"] != "ok" || h["error"] != "" || !strings.Contains(fmt.Sprint(h["text"]), "tokens/s") {
		t.Fatalf("the green self-check is an ok row without an error, its model's speed in its text: %v", h)
	}
	for _, h := range problems {
		if h["status"] == "ok" {
			t.Fatalf("problems holds no ok row: %v", problems)
		}
	}
	if len(problems) >= len(all) {
		t.Fatalf("problems leaves the ok rows out: %d of %d", len(problems), len(all))
	}

	var en, ru []struct{ Says string }
	e.Must("deck.rights_list", map[string]any{"project": "notes"}, &en)
	e.Must("deck.rights_list", map[string]any{"project": "notes", "lang": "ru"}, &ru)
	if len(ru) == 0 || len(ru) != len(en) || ru[0].Says == en[0].Says || !strings.ContainsFunc(ru[0].Says, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
		t.Fatalf("rights_list with lang ru gives Russian says: %v, in English %v", ru, en)
	}
}
