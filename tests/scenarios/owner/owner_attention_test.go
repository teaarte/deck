package owner

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAttentionIsOneRead: what waits, fails and runs is one read; the menu's pulse counts the same and Today's lines
// follow it, each changes once as a thing is cleared, and the read names the topics that change it.
func TestAttentionIsOneRead(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	defer close(release)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		var in struct{ Clip string }
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		switch in.Clip {
		case "slow":
			select {
			case <-release:
			case <-ctx.Done():
			}
		case "broken":
			return provider.Fail(fault.TaskFailed, "the cutter is down")
		case "which":
			c.Approve(ctx, "AskUserQuestion", map[string]any{"questions": []map[string]any{
				{"question": "Which one?", "header": "One", "options": []map[string]any{{"label": "a"}, {"label": "b"}}}}})
		}
		return provider.Result{Text: "cut"}
	}))

	e.Project("clips", harness.Declared(strings.Replace(strings.Replace(cutModule, harness.Manifest(`{`), harness.Manifest(`{"tools": {"http": [
    {"name": "photos", "description": "d", "method": "GET", "url": "https://example.com/p", "headers": {"X-Key": "$secret.pexels"}}]},`), 1),
		`"commands": [`, `"commands": [{"name": "pick", "title": "Pick", "description": "Picks a clip.",
      "input": {"type": "object", "properties": {"clip": {"type": "string"}}},
      "executor": {"type": "agent", "prompt": "Pick the clip."}},`, 1)))
	broken := e.Start("clips", "cut", map[string]any{"clip": "broken"})
	e.WaitState(broken, "error")
	slow := e.Start("clips", "cut", map[string]any{"clip": "slow"})
	e.WaitState(slow, "running")
	e.Start("clips", "pick", map[string]any{"clip": "which"})
	asked := e.WaitAsk()

	type item struct {
		Project, State, Line string
		Count                int64
		Open                 *struct{ Verb, Screen string }
	}
	type attention struct {
		State                              string
		Count, Asks, Errors, Chat, Working int64
		Items                              []item
	}
	type pulse struct{ Asks, Errors, Failed int64 }
	read := func() attention {
		var a, after attention
		var m struct{ Pulse pulse }
		var lines []struct{ Kind, Title string }
		// The three reads are one view only when the attention did not move between them.
		for range 50 {
			e.Must("deck.attention_get", nil, &a)
			e.Must("deck.menu_get", nil, &m)
			e.Must("deck.today_get", nil, &lines)
			e.Must("deck.attention_get", nil, &after)
			if reflect.DeepEqual(a, after) {
				break
			}
		}
		p := m.Pulse
		if p.Asks != a.Asks || p.Errors+p.Failed != a.Errors {
			t.Fatalf("the pulse counts what the attention counts: %+v; %+v", a, p)
		}
		asks := slices.IndexFunc(lines, func(l struct{ Kind, Title string }) bool { return l.Kind == "asks" })
		fails := slices.IndexFunc(lines, func(l struct{ Kind, Title string }) bool { return l.Kind == "failures" })
		if (asks >= 0) != (a.Asks > 0) || (fails >= 0) != (a.Errors > 0) {
			t.Fatalf("the lines of Today come from the attention: %+v; %+v", lines, a)
		}
		return a
	}
	type counts struct{ asks, errors, working int64 }
	want := func(what string, state string, c counts) attention {
		t.Helper()
		var a attention
		e.Until(what, func() bool {
			a = read()
			return a.State == state && a.Asks == c.asks && a.Errors == c.errors && a.Working == c.working
		})
		return a
	}

	a := want("an ask, a failed run, a failing check and two runs", "ask", counts{1, 2, 2})
	if a.Count != 1 || len(a.Items) == 0 || a.Items[0].Project != "clips" || a.Items[0].Open == nil || a.Items[0].Open.Screen != "cockpit" {
		t.Fatalf("the ask comes first, with its project and the press that opens it: %+v", a)
	}
	if i := slices.IndexFunc(a.Items, func(x item) bool { return x.State == "error" }); i < 0 || a.Items[i].Count != 2 || a.Items[i].Open == nil {
		t.Fatalf("the failed run and the failing check are one item of the project: %+v", a.Items)
	}

	e.Answer(asked.ID, "a")
	want("the ask answered, its run ended", "error", counts{0, 2, 1})
	e.Must("deck.process_dismiss", map[string]any{"process": broken}, nil)
	a = want("the failed run dismissed", "error", counts{0, 1, 1})
	var fails []struct{ Project, Check string }
	e.Must("deck.feed_list", map[string]any{"kind": "failure"}, &fails)
	if len(fails) != 1 || fails[0].Check == "" {
		t.Fatalf("the failing check is left: %+v", fails)
	}
	var today []harness.ListItem
	_ = json.Unmarshal(e.ScreenBlock("", "cockpit", "What was", nil)["items"], &today)
	health := false
	for _, it := range today {
		for _, a := range it.Actions {
			if s, _ := a["screen"].(string); strings.HasPrefix(s, "deck/") {
				t.Fatalf("a button of Today opens deck's screen by its name, not deck/<name>: %+v", a)
			}
			health = health || a["screen"] == "settings"
		}
	}
	if !health {
		t.Fatalf("the failing check on Today opens Settings' Health: %+v", today)
	}
	e.Must("deck.health_mark_seen", map[string]any{"subject": fails[0].Check, "project": fails[0].Project}, nil)
	want("the failing check read", "working", counts{0, 0, 1})
	release <- struct{}{}
	e.WaitState(slow, "done")
	want("nothing left", "idle", counts{0, 0, 0})

	topics := topicsOf(e, "deck.attention_get")
	for _, topic := range []string{events.Asks, events.Feed, events.Processes, events.Health} {
		if !slices.Contains(topics, topic) {
			t.Fatalf("the read names the topics that change it: %v", topics)
		}
	}
}

// topicsOf are the topics a read names in its header Deck-Topics, those an open screen rereads it by.
func topicsOf(e *harness.Env, command string) []string {
	e.T.Helper()
	req, _ := http.NewRequest("POST", e.URL+"/api/commands/"+command, strings.NewReader("{}"))
	e.Sign(req)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.T.Fatal(err)
	}
	defer resp.Body.Close()
	var body json.RawMessage
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return strings.Split(resp.Header.Get("Deck-Topics"), ",")
}

// TestAReadFollowsTheReadsItsDataComesFrom: the state of a module in Settings comes from attention_get and the account
// of a model's spend from models_list, so each read names their topics and an open screen rereads. spec: MOD-010, MDL-028
func TestAReadFollowsTheReadsItsDataComesFrom(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	for command, want := range map[string][]string{
		"deck.projects_list":   {events.Processes, events.Asks, events.Feed, events.Health},
		"deck.spend_days_list": {events.Usage, events.Models, events.Assignments, events.Health},
	} {
		if got := topicsOf(e, command); slices.ContainsFunc(want, func(topic string) bool { return !slices.Contains(got, topic) }) {
			t.Fatalf("%s follows the topics of its data, %v: %v", command, want, got)
		}
	}
}

// TestStoppedRunsLeaveTheIsland: running agents, a queued one and a chat reply the owner stops leave no working line
// in the attention or the island, and the island rereads as a process ends.
func TestStoppedRunsLeaveTheIsland(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "Cut the clip.") || strings.Contains(c.Req.Prompt, "stall") {
			<-ctx.Done()
		}
		return provider.Result{Text: "done"}
	}))
	e.Project("clips", cutModule)
	e.Project("reels", cutModule)
	a := e.Start("clips", "cut", map[string]any{"clip": "a"})
	b := e.Start("reels", "cut", map[string]any{"clip": "b"})
	e.WaitState(a, "running")
	e.WaitState(b, "running")
	queued := e.Start("clips", "cut", map[string]any{"clip": "c"})
	topic := e.Say(0, "stall a while")
	var reply []struct{ ID int64 }
	e.Until("the reply runs", func() bool {
		reply = nil
		e.Must("deck.processes_list", map[string]any{"topic": topic}, &reply)
		return len(reply) == 1
	})
	type item struct {
		State string
		Open  struct {
			Screen string
			Params map[string]any
		}
	}
	type view struct {
		State         string
		Line          string
		Working, Chat int64
		Items         []item
	}
	var v view
	e.Until("three runs working and a reply", func() bool {
		v = view{}
		e.Must("deck.attention_get", nil, &v)
		return v.Working == 3 && v.Chat == 1
	})
	// A topic's address is the desktop with the chat open on it.
	if i := slices.IndexFunc(v.Items, func(it item) bool { return it.State == "chat" }); i < 0 || v.Items[i].Open.Screen != "apps" || v.Items[i].Open.Params["chat"] != float64(topic) {
		t.Fatalf("the reply opens its topic on the desktop: %+v", v.Items)
	}
	e.Must("deck.process_stop", map[string]any{"process": reply[0].ID}, nil)
	e.Must("deck.process_stop", map[string]any{"process": queued}, nil)
	e.WaitState(queued, "stopped")
	e.Must("deck.process_stop", map[string]any{"process": a}, nil)
	e.Must("deck.process_stop", map[string]any{"process": b}, nil)
	e.WaitState(a, "stopped")
	e.WaitState(b, "stopped")
	e.App.Runner.Wait()
	e.Until("the stopped runs leave the attention", func() bool {
		v = view{}
		e.Must("deck.attention_get", nil, &v)
		return v.State == "idle" && v.Working == 0 && v.Chat == 0 && v.Line == ""
	})
	var open []struct{ ID int64 }
	e.Must("deck.processes_list", map[string]any{"open": true}, &open)
	if len(open) != 0 {
		t.Fatalf("no run is open after the stops: %+v", open)
	}
	var island struct {
		Root  string
		Nodes map[string]struct{ Props struct{ Topics []string } }
		Data  map[string]struct {
			Value struct{ State, Line string }
		}
	}
	e.Must("deck.widget_get", map[string]any{"widget": "island"}, &island)
	if at := island.Data[island.Root].Value; at.State != "idle" || at.Line != "" {
		t.Fatalf("the island says nothing works: %+v", at)
	}
	if topics := island.Nodes[island.Root].Props.Topics; !slices.Contains(topics, events.Processes) {
		t.Fatalf("the island is read again as a process ends: %v", topics)
	}
}
