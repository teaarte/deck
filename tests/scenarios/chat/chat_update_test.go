package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// changeLine is a dated line of master/changes.md with its Modules: part.
var changeLine = regexp.MustCompile(`(?ms)^- (\d{4}-\d{2}-\d{2})[^\n]*\n(?:  [^\n]*\n)*?  Modules: ([^\n]*(?:\n  [^\n-][^\n]*)*)`)

// shortRows is the script of a module that reads a field a list no longer gives in brief.
const shortRows = "import deck\nrows = deck.call(\"records_list\", {\"collection\": \"ideas\"})\nprint(sum(r[\"data\"][\"score\"] for r in rows))\n"

// TestAfterAnUpdateTheMastersTurnIsGivenTheNewChanges (MOD-004, CMD-033): after an update the review's turn is given
// the line of changes.md it read last and the skill's step; its edit of a module's script is a revision with undo.
func TestAfterAnUpdateTheMastersTurnIsGivenTheNewChanges(t *testing.T) {
	t.Parallel()
	var said sync.Map
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() != "review" {
			return provider.Result{Text: "ok"}
		}
		said.Store("skill", c.Req.Skills["adapt-modules/SKILL.md"])
		said.Store("prompt", c.Req.Prompt)
		out, bad := c.Tool(ctx, "document_get", map[string]any{"project": "master", "name": "changes.md"})
		var changes struct{ Text string }
		if bad || json.Unmarshal([]byte(out), &changes) != nil {
			said.Store("changes", out)
			return provider.Result{Text: "no changes"}
		}
		var asks []string
		for _, m := range changeLine.FindAllStringSubmatch(changes.Text, -1) {
			if m[1] > "2026-12-05" && !strings.HasPrefix(m[2], "nothing.") {
				asks = append(asks, m[1]+": "+m[2])
			}
		}
		said.Store("asks", asks)
		got, bad := c.Tool(ctx, "document_get", map[string]any{"project": "notes", "name": "scripts/sum.py"})
		if bad || !strings.Contains(got, `records_list\", {\"collection\": \"ideas\"}`) {
			said.Store("save", fmt.Sprint("read ", bad, " ", got))
			return provider.Result{Text: "no script"}
		}
		saved, bad := c.Tool(ctx, "document_save", map[string]any{"project": "notes", "name": "scripts/sum.py",
			"old": []string{`{"collection": "ideas"}`}, "new": []string{`{"collection": "ideas", "fields": ["id", "data"]}`},
			"reason": "After deck's update of 2026-12-06: a list gives data only when fields names it"})
		said.Store("save", fmt.Sprint(bad, " ", saved))
		out, bad = c.Tool(ctx, "owner_notify", map[string]any{"project": "master",
			"text": "After deck's update: notes, scripts/sum.py now asks records_list for data."})
		said.Store("notify", fmt.Sprint(bad, " ", out))
		return provider.Result{Text: "0 findings, 1 module changed"}
	}))
	e.MasterAwake()
	e.Project("notes", harness.PlainManifest)
	e.SaveScript("notes", "scripts/sum.py", shortRows)
	e.Must("deck.document_save", map[string]any{"project": "master", "name": "memory/review-changes-read.md", "kind": "memory",
		"text": lesson("review-changes-read", "process:1", "review", "", "Read changes.md up to the line of 2026-12-05")}, nil)
	e = e.Restart()

	e.WaitState(e.Start("master", "review", nil), "done")
	if v, _ := said.Load("prompt"); !strings.Contains(fmt.Sprint(v), "up to the line of 2026-12-05") ||
		!strings.Contains(fmt.Sprint(v), "Keep modules in line after an update") {
		t.Fatalf("the review's turn is given the line it read last and the master's step after an update:\n%s", v)
	}
	if v, _ := said.Load("skill"); !strings.Contains(fmt.Sprint(v), "## 6. After an update of deck") ||
		!strings.Contains(fmt.Sprint(v), "`review-changes-read`") {
		t.Fatalf("the review's turn is given the skill's step after an update: %q", v)
	}
	v, _ := said.Load("asks")
	asks, _ := v.([]string)
	if !strings.Contains(strings.Join(asks, "\n"), `"fields": ["id", "key", "data"]`) {
		c, _ := said.Load("changes")
		t.Fatalf("the turn reads the new lines whose Modules: part asks a change, short lists among them: %q %v", asks, c)
	}
	if v, _ := said.Load("save"); !strings.HasPrefix(fmt.Sprint(v), "false ") {
		t.Fatalf("the master saves the module's script: %v", v)
	}
	if v, _ := said.Load("notify"); !strings.HasPrefix(fmt.Sprint(v), "false ") {
		t.Fatalf("the master tells the owner in one note: %v", v)
	}
	script := func() struct {
		Text     string
		Revision int64
	} {
		var d struct {
			Text     string
			Revision int64
		}
		e.Must("deck.document_get", map[string]any{"project": "notes", "name": "scripts/sum.py"}, &d)
		return d
	}
	if d := script(); !strings.Contains(d.Text, `"fields": ["id", "data"]`) || d.Revision != 2 {
		t.Fatalf("the script's change is a new revision: %+v", d)
	}

	type line struct {
		ID      int64
		Text    string
		CanUndo bool `json:"can_undo"`
	}
	var changes, notes []line
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &changes)
	e.Must("deck.feed_list", map[string]any{"kind": "note"}, &notes)
	if len(changes) != 1 || !changes[0].CanUndo || !strings.Contains(changes[0].Text, "After deck's update of 2026-12-06") {
		t.Fatalf("the edit is one line of the changes with its reason and its undo: %+v", changes)
	}
	if len(notes) != 1 || !strings.Contains(notes[0].Text, "notes, scripts/sum.py") {
		t.Fatalf("one note names the module and its file: %+v", notes)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": changes[0].ID}, nil)
	if d := script(); d.Text != shortRows {
		t.Fatalf("the owner's undo puts the script back: %q", d.Text)
	}
}
