package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// askManifest is a module of one screen with three tabs.
var askManifest = harness.Manifest(`{"commands": [{"name": "work", "title": "Work", "description": "Does work",
    "executor": {"type": "agent", "prompt": "Do the work."}}],
  "screens": [{"name": "main", "title": "Main", "blocks": [{"type": "tabs", "title": "Views", "tabs": [
    {"title": "All", "blocks": [{"type": "actions", "title": "Run", "actions": [{"label": "Work", "command": "work"}]}]},
    {"title": "Old", "blocks": [{"type": "actions", "title": "Again", "actions": [{"label": "Work", "command": "work"}]}]},
    {"title": "Older", "blocks": [{"type": "actions", "title": "Once", "actions": [{"label": "Work", "command": "work"}]}]}]}]}],
  "menu": ["main"]}`)

// TestTheReviewAsksBeforeItHidesWhatIsUnused (MST-034): the review's skill asks the owner once before it hides what is
// unused; the module stays as it was while the question waits and loses only the part the owner allowed.
func TestTheReviewAsksBeforeItHidesWhatIsUnused(t *testing.T) {
	t.Parallel()
	clock := &harness.Clock{At: harness.T0}
	var said sync.Map
	e := harness.New(t, harness.WithClock(clock), harness.WithConfig(func(c *app.Config) { c.QuestionWait = 5 * time.Minute }),
		harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
			if c.Command() != "review" {
				return provider.Result{Text: "ok"}
			}
			said.Store("skill", c.Req.Skills["adapt-modules/SKILL.md"])
			out, bad := c.Tool(ctx, "module_use_list", map[string]any{"project": "notes", "fields": []string{"tabs"}})
			var use struct {
				Tabs []struct {
					Screen, Name string
					Last         string `json:"last_used"`
				}
			}
			if bad || json.Unmarshal([]byte(out), &use) != nil {
				return provider.Result{Text: "no use: " + out}
			}
			eight := clock.Now().AddDate(0, 0, -8*7).UTC().Format(time.DateOnly)
			options := []any{map[string]any{"label": "Do all"}, map[string]any{"label": "Keep all"}}
			var stale []string
			for _, tab := range use.Tabs {
				if tab.Screen == "main" && tab.Last != "" && tab.Last < eight {
					stale = append(stale, tab.Name)
					options = append(options, map[string]any{"label": "Hide tab " + tab.Name})
				}
			}
			q := "Hide what was not used for 9 weeks? notes: tab " + strings.Join(stale, ", tab ")
			d := c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []any{
				map[string]any{"question": q, "multiSelect": true, "options": options}}})
			upd, _ := d["updatedInput"].(map[string]any)
			answers, _ := upd["answers"].(map[string]any)
			answer := fmt.Sprint(answers[q])
			said.Store("answer", answer)
			got, bad := c.Tool(ctx, "manifest_get", map[string]any{"project": "notes"})
			var cur struct{ Manifest string }
			var m map[string]any
			if bad || json.Unmarshal([]byte(got), &cur) != nil || json.Unmarshal([]byte(cur.Manifest), &m) != nil {
				return provider.Result{Text: "no manifest: " + got}
			}
			b := m["screens"].([]any)[0].(map[string]any)["blocks"].([]any)[0].(map[string]any)
			var hid []string
			b["tabs"] = slices.DeleteFunc(b["tabs"].([]any), func(x any) bool {
				title := fmt.Sprint(x.(map[string]any)["title"])
				allowed := slices.Contains(stale, title) && !strings.Contains(answer, "Keep all") &&
					(strings.Contains(answer, "Do all") || slices.Contains(strings.Split(answer, ", "), "Hide tab "+title))
				if allowed {
					hid = append(hid, title)
				}
				return allowed
			})
			if len(hid) == 0 {
				return provider.Result{Text: "nothing to change"}
			}
			next, _ := json.Marshal(m)
			saved, bad := c.Tool(ctx, "manifest_save", map[string]any{"project": "notes", "manifest": string(next),
				"reason": "Hidden tab " + strings.Join(hid, ", tab ") + ": not used for 9 weeks"})
			said.Store("save", fmt.Sprint(bad, " ", saved))
			return provider.Result{Text: "0 findings, 1 module changed"}
		}))
	e.Project("notes", harness.Declared(askManifest))
	current := func() []string {
		var cur struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "notes"}, &cur)
		return mainTabs(t, cur.Manifest)
	}

	// The owner opens the tabs Old and Older once, then for nine weeks only the screen.
	tabs := e.Read("notes", "main", nil).Tabs()
	if len(tabs) != 3 {
		t.Fatalf("main shows three tabs: %+v", tabs)
	}
	for _, tab := range tabs[1:] {
		e.Read("notes", "main", map[string]any{"block": tab.ID, "tab": tab.Key})
	}
	e.Tick()
	clock.Add(9 * 7 * 24 * time.Hour)
	e.Read("notes", "main", nil)
	e.Tick()

	var r struct{ Process int64 }
	e.Must("master.review", map[string]any{}, &r)
	a := e.WaitAsk()
	skill, _ := said.Load("skill")
	if s := fmt.Sprint(skill); !strings.Contains(s, "Ask before you hide or remove anything") ||
		!strings.Contains(s, "question tool") || !strings.Contains(s, `"Do all", "Keep all"`) {
		t.Fatalf("the review's skill asks the owner once before a hide or a removal: %q", s)
	}
	if as := e.Asks(); len(as) != 1 || as[0].Kind != "question" || as[0].Process != r.Process ||
		!strings.Contains(as[0].Text, "tab Old, tab Older") {
		t.Fatalf("what the review would hide reaches the owner as one question: %+v", as)
	}
	if got := current(); !slices.Equal(got, []string{"All", "Old", "Older"}) {
		t.Fatalf("nothing is hidden while the question waits: %v", got)
	}

	e.Answer(a.ID, "Hide tab Older")
	e.WaitState(r.Process, "done")
	if v, _ := said.Load("save"); !strings.HasPrefix(fmt.Sprint(v), "false ") {
		ans, _ := said.Load("answer")
		t.Fatalf("the review saves what the owner allowed: %v (answer %v)", v, ans)
	}
	if got := current(); !slices.Equal(got, []string{"All", "Old"}) {
		t.Fatalf("only the tab the owner allowed is hidden: %v", got)
	}
	var changes []struct {
		Text    string
		CanUndo bool `json:"can_undo"`
	}
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &changes)
	if len(changes) != 1 || !changes[0].CanUndo || !strings.Contains(changes[0].Text, "Hidden tab Older") {
		t.Fatalf("the hiding is one line of the changes with its undo: %+v", changes)
	}
}
