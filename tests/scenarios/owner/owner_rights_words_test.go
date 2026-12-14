package owner

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestARightSaysItsStateAndNoZeroCount: a refused right's day says it was refused, each right of a module has one
// Details, and the cards of Rights draw no count of zero. spec: GATE-019, DGATE-012, SCR-034
func TestARightSaysItsStateAndNoZeroCount(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("shelf", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example", "c.example"], "why": "reads the news"}`))
	e.Must("deck.right_set", map[string]any{"project": "shelf", "right": "network", "subject": "c.example", "answer": "no"}, nil)

	day := regexp.MustCompile(`^refused \d{4}-\d{2}-\d{2}$`)
	state := func(lang string) map[string]string {
		var rows []struct{ Subject, Answer, State string }
		e.Must("deck.rights_list", map[string]any{"project": "shelf", "lang": lang}, &rows)
		out := map[string]string{}
		for _, r := range rows {
			out[r.Answer] = r.State
		}
		return out
	}
	en := state("")
	if !day.MatchString(en["no"]) || !strings.Contains(en["always"], "given ") {
		t.Fatalf("a refused right says the day it was refused, a given one the day it was given: %+v", en)
	}
	refused, given := words.In("ru")["refused %s"], words.In("ru")["given %s"]
	if ru := state("ru"); refused == "" || !strings.HasPrefix(ru["no"], strings.TrimSuffix(refused, "%s")) || strings.Contains(ru["no"], strings.TrimSuffix(given, " %s")) {
		t.Fatalf("in Russian a refused right says so too: %+v", ru)
	}

	raw, _ := json.Marshal(map[string]any{"module": "shelf"})
	window := e.Read("", "settings", map[string]any{"tab": "Rights", "dialog": "module-rights", "params": string(raw)}).Block("Rights").Items()
	own := e.View("shelf", "settings", map[string]any{"tab": "Rights"}).Block("Rights").Items()
	var folded map[string]any
	for _, items := range [][]harness.ListItem{window, own} {
		if len(items) != 2 {
			t.Fatalf("the given hosts fold into one line, the refused one apart: %+v", items)
		}
		for _, it := range items {
			var details []map[string]any
			for _, a := range it.Actions {
				if a["label"] == "Details" {
					details = append(details, a)
				}
			}
			if it.Details != "" || len(details) != 1 {
				t.Fatalf("each right has one Details, its button, and no second one folded under it: %+v", it)
			}
			params, _ := details[0]["params"].(map[string]any)
			if strings.Contains(it.Meta, "refused") != (params["subject"] == "c.example") {
				t.Fatalf("a right of one subject opens the Details of that subject: %+v", params)
			}
			if !strings.Contains(it.Meta, "refused") {
				folded = params
			}
		}
	}
	if folded["subject"] != "" {
		t.Fatalf("a folded right opens the Details of every subject it holds: %+v", folded)
	}
	raw, _ = json.Marshal(folded)
	said, _ := json.Marshal(e.View("shelf", "settings", map[string]any{"tab": "Rights", "dialog": "right_details", "params": string(raw)}).Block("Details of a right").Items())
	if !strings.Contains(string(said), "a.example") || !strings.Contains(string(said), "b.example") {
		t.Fatalf("the Details of a folded right name each of its subjects: %s", said)
	}

	zero := regexp.MustCompile(`: 0\b`)
	for _, title := range []string{"Rights by group", "Rights by module"} {
		for _, it := range e.Read("", "settings", map[string]any{"tab": "Rights"}).Block(title).Items() {
			if zero.MatchString(it.Text) {
				t.Fatalf("%s draws no count of zero: %+v", title, it)
			}
			if it.Title == "Network" && it.Text != "given: 2" || it.Title == "Money" && it.Text != "" {
				t.Fatalf("%s says what is given and nothing of what is not: %+v", title, it)
			}
		}
	}
}
