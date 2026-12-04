package chat

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheMasterNamesAModelForAWork: spec: MST-033. A work runs on the model the master names; a name that does not fit
// is refused with those that fit, before any process; a named model that fails hands on, and the journal says so.
func TestTheMasterNamesAModelForAWork(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	refusals := map[string]string{}
	var masterWorked atomic.Bool
	master := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "work" {
			masterWorked.Store(true)
			return provider.Result{Text: "the master's model did the work"}
		}
		var in struct{ Topic int64 }
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		for word, call := range map[string]map[string]any{
			"on-second":   {"task": "WORKSECOND", "model": "second"},
			"on-nothing":  {"task": "WORKNOTHING", "model": "nosuch"},
			"fail-second": {"task": "WORKFAIL", "model": "second"},
		} {
			if strings.Contains(c.Req.Prompt, word) {
				call["topic"] = in.Topic
				if out, bad := c.Tool(ctx, "master__work", call); bad {
					mu.Lock()
					refusals[word] = out
					mu.Unlock()
					return provider.Result{Text: "refused: " + out}
				}
			}
		}
		return provider.Result{Text: "ok"}
	}}
	second := &harness.Fake{ProviderName: "second", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "WORKFAIL") {
			return provider.Fail(fault.ModelUnavailable, "API Error: Can't reach the API server (ENOTFOUND)")
		}
		return provider.Result{Text: "second did it"}
	}}
	third := &harness.Fake{ProviderName: "third", Script: func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "third did it"}
	}}
	e := harness.New(t, harness.WithProvider(master, second, third))
	e.UseModels("master.work", "fake", "second", "third")

	works := func() []int64 {
		var list []struct{ ID int64 }
		e.Must("deck.processes_list", map[string]any{"project": "master", "command": "work", "brief": true}, &list)
		var ids []int64
		for _, p := range list {
			ids = append([]int64{p.ID}, ids...)
		}
		return ids
	}
	type proc struct {
		Provider string
		Input    map[string]any
	}
	get := func(id int64) proc {
		var p proc
		e.Must("deck.process_get", map[string]any{"process": id}, &p)
		return p
	}

	e.MasterSaid(e.Say(0, "do it on-second"), 1)
	var ids []int64
	e.Until("the work started", func() bool { ids = works(); return len(ids) == 1 })
	e.WaitState(ids[0], "done", "error")
	if p := get(ids[0]); p.Provider != "second" || p.Input["model"] != "second" {
		t.Fatalf("the work runs on the model the master named: %+v", p)
	}
	if masterWorked.Load() {
		t.Fatal("the master's own model does not take the work it named another for")
	}

	e.MasterSaid(e.Say(0, "do it on-nothing"), 1)
	mu.Lock()
	refused := refusals["on-nothing"]
	mu.Unlock()
	if !strings.Contains(refused, `"nosuch"`) || !strings.Contains(refused, "fake, second, third") {
		t.Fatalf("an unknown model is refused with the models that fit: %q", refused)
	}
	if got := works(); len(got) != 1 {
		t.Fatalf("a refused name starts no process: %v", got)
	}

	e.MasterSaid(e.Say(0, "do it fail-second"), 1)
	e.Until("the failing work started", func() bool { ids = works(); return len(ids) >= 2 })
	failed := ids[1]
	e.WaitState(failed, "error")
	next := e.Following(failed)
	e.WaitState(next, "done", "error")
	if p := get(next); p.Provider != "third" || e.Fault(next).Follows != failed {
		t.Fatalf("the hand-on goes to the next model of the assignment: %+v %+v", p, e.Fault(next))
	}
	if n := e.WaitNote("second did not finish"); !strings.Contains(n.Text, "third goes on with it") {
		t.Fatalf("the journal says the work went on on the next model: %+v", n)
	}
}
