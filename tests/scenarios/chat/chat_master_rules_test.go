package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

// ruleCall is what a reply of the master got from its one tool call.
type ruleCall struct {
	Out string
	Bad bool
}

// TestTheMastersRulesAreItsGrants: the master deletes a draft, tells a work an earlier reply started and carries the
// owner's word as the yes to a module's changes by its grant modules, not by its kind. spec: GATE-002, MST-029, PROC-030
func TestTheMastersRulesAreItsGrants(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	var mu sync.Mutex
	var work int64
	got := map[string]ruleCall{}
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "work" {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return provider.Result{Text: "done"}
		}
		var in struct{ Topic int64 }
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		mu.Lock()
		w := work
		mu.Unlock()
		var key, tool string
		var input map[string]any
		switch {
		case strings.Contains(c.Req.Prompt, "DELETE keep"), strings.Contains(c.Req.Prompt, "DELETE sketch"):
			name := "sketch"
			if strings.Contains(c.Req.Prompt, "DELETE keep") {
				name = "keep"
			}
			key, tool, input = "delete", "project_delete", map[string]any{"project": name}
		case strings.Contains(c.Req.Prompt, "TELL it"):
			key, tool, input = "tell", "process_tell", map[string]any{"process": w, "text": "only the header"}
		case strings.Contains(c.Req.Prompt, "START site"):
			key, tool, input = "start", "master__work", map[string]any{"task": "Rebuild site.", "topic": in.Topic, "project": "site"}
		default:
			return provider.Result{Text: "ok"}
		}
		out, bad := c.Tool(ctx, tool, input)
		mu.Lock()
		got[key] = ruleCall{Out: out, Bad: bad}
		if key == "start" {
			var s struct{ Process int64 }
			_ = json.Unmarshal([]byte(out), &s)
			work = s.Process
		}
		mu.Unlock()
		return provider.Result{Text: "ok"}
	}))
	e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "6"}, nil)
	e.Project("site", harness.WebNotes)
	for _, name := range []string{"sketch", "keep"} {
		if _, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: registry.MasterIn(1), Command: "deck.project_create",
			Input: []byte(fmt.Sprintf(`{"name": %q, "manifest": %q}`, name, harness.WebNotes))}); err != nil {
			t.Fatal(err)
		}
	}
	// round has the master start a work for site, tell it in a later reply and delete a draft; it gives what each got
	// and the yes the work holds.
	round := func(draft string) (start, tell, del ruleCall, allows string) {
		t.Helper()
		topic := e.Say(0, "START site")
		e.MasterSaid(topic, 1)
		mu.Lock()
		w := work
		mu.Unlock()
		if w == 0 {
			t.Fatalf("the master started a work: %+v", got)
		}
		e.WaitState(w, "running")
		e.MasterSaid(e.Say(topic, "TELL it"), 2)
		e.MasterSaid(e.Say(topic, "DELETE "+draft), 3)
		// The yes a work holds, which deck shows nowhere.
		e.SQLRow(`SELECT allows FROM process WHERE id = ?`, w).Scan(&allows)
		mu.Lock()
		defer mu.Unlock()
		start, tell, del = got["start"], got["tell"], got["delete"]
		work, got = 0, map[string]ruleCall{}
		return start, tell, del, allows
	}

	start, tell, del, allows := round("sketch")
	if start.Bad || tell.Bad || del.Bad || !strings.Contains(allows, gateway.Instructs) {
		t.Fatalf("with its grant modules the master starts site's work with the owner's yes, tells it and deletes a draft: %+v %+v %+v %s", start, tell, del, allows)
	}

	// A built-in manifest whose grant modules is gone: deck grants it again only at its start.
	e.SQL(`DELETE FROM right_grant WHERE name = 'modules' AND project_id = (SELECT id FROM project WHERE builtin = 1)`)
	start, tell, del, allows = round("keep")
	if start.Bad || strings.Contains(allows, gateway.Instructs) {
		t.Fatalf("without its grant modules the owner's word is no yes to site's changes: %+v %s", start, allows)
	}
	if !tell.Bad || !strings.Contains(tell.Out, "right modules") {
		t.Fatalf("without its grant modules the master does not tell a work an earlier reply started: %+v", tell)
	}
	if !del.Bad || !strings.Contains(del.Out, "right modules on keep") {
		t.Fatalf("without its grant modules the master does not delete a draft: %+v", del)
	}
	var ps []struct{ Name string }
	e.ProjectsOf(&ps)
	if len(ps) != 2 || ps[0].Name != "keep" || ps[1].Name != "site" {
		t.Fatalf("only the draft deleted with the grant is gone: %+v", ps)
	}
}
