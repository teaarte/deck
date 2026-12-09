package modules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestModuleSettingsStartWithItsRights: a module's Rights tab opens with the rights it was granted, each with revoke, and
// its trust block names whose data holds text from outside in one line, with no process or chain. spec: GATE-019, SCR-034
func TestModuleSettingsStartWithItsRights(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", harness.Declare(harness.IdeasManifest, `{"right": "network", "what": ["example.com"], "why": "reads the news"}`))
	e.Must("deck.right_set", map[string]any{"project": "notes", "right": "network", "subject": "example.com", "answer": "always"}, nil)
	_, tok := e.Token("board", "deck.record_upsert")
	s, err := e.Terminal(tok)
	if err != nil {
		t.Fatal(err)
	}
	if out, failed := harness.Use(s, "record_upsert", map[string]any{"project": "notes", "collection": "ideas", "records": `{"title": "a", "score": 1}`}); failed {
		t.Fatal(out)
	}

	id, _ := e.FindBlock("notes", "settings", "Rights")
	if first := firstBlock(e); id == "" || id != first {
		t.Fatalf("the rights are the first block of the Rights tab: %q, the first is %q", id, first)
	}
	rights := string(e.ScreenBlock("notes", "settings", "Rights", nil)["items"])
	if !strings.Contains(rights, "reads the news") || !strings.Contains(rights, `"deck.right_set"`) || !strings.Contains(rights, `"revoke"`) {
		t.Fatalf("the granted right is listed with its revoke: %s", rights)
	}

	trust := func() string {
		t.Helper()
		var items []struct{ Details any }
		if err := json.Unmarshal(e.ScreenBlock("notes", "settings", "Module", nil)["items"], &items); err != nil || len(items) != 1 {
			t.Fatalf("the module block: %v %+v", err, items)
		}
		d, _ := items[0].Details.(string)
		return d
	}
	if d := trust(); !strings.Contains(d, "notes") || strings.Contains(d, "token") || strings.Contains(d, "\n") {
		t.Fatalf("the trust block names the module whose data holds text from outside, in one line: %q", d)
	}
	// The mark a process leaves on the files it keeps names it and what it read (process.keptBy).
	e.SQL(`UPDATE project SET untrusted = 'the files of process 12, which read deck.web_fetch {"url": "https://example.com/#a"}' WHERE name = 'notes'`)
	if d := trust(); !strings.Contains(d, "notes") || strings.Contains(d, "process ") || strings.Contains(d, "#") {
		t.Fatalf("no process id or chain of provenance in the trust block: %q", d)
	}
}

// firstBlock is the id of the first block the Rights tab of the settings of notes draws, dialogs left out.
func firstBlock(e *harness.Env) string {
	e.T.Helper()
	for _, b := range e.Read("notes", "settings", map[string]any{"tab": "Rights"}).All() {
		if b.Title != "" && b.In["dialog"] == nil && b.In["tab"] == "Rights" && !slices.Contains([]string{"columns", "tabs", "dialog"}, b.Kind) {
			return b.ID
		}
	}
	return ""
}
