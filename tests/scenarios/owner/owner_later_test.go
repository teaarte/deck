package owner

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/events"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// laterRow is an ask as asks_list gives it, with its mark of Later.
type laterRow struct {
	ID         int64  `json:"id"`
	Expired    bool   `json:"expired"`
	Later      bool   `json:"later"`
	LaterUntil string `json:"later_until"`
}

// laterAsk starts a run of the picker that waits for the owner on one call and gives that ask.
func laterAsk(e *harness.Env, model string) int64 {
	e.T.Helper()
	asks := pressAsks(e, pressRun(e, "picker", "deck.model_set", map[string]any{"connection": "openrouter", "model": model, "kind": "text"}))
	if len(asks) != 1 {
		e.T.Fatalf("the run waits for the owner on one call: %+v", asks)
	}
	return asks[0].ID
}

// laterSetup is a deck with a connection and the picker module, whose runs ask the owner about a call.
func laterSetup(e *harness.Env) {
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)
}

// asksCounted is how many asks the attention counts as a client reads it.
func asksCounted(c harness.Client) int64 {
	var a struct{ Asks int64 }
	c.Must("deck.attention_get", nil, &a)
	return a.Asks
}

// TestLaterSetsAnAskAsideEverywhereUntilItsTime: an ask set aside leaves what waits and the count on every device;
// at its time it comes back once, with no push; one whose term comes first expires.
func TestLaterSetsAnAskAsideEverywhereUntilItsTime(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	laterSetup(e)
	d, srv := newPushDevice(t)
	d.subscribe(e, srv, "iPhone")
	e.Tick()
	pushes := func() int {
		e.Tick()
		d.mu.Lock()
		defer d.mu.Unlock()
		return len(d.got)
	}

	e.Must("deck.setting_set", map[string]any{"name": "confirm_hours", "value": "48"}, nil)
	kept := laterAsk(e, "qwen")
	e.Until("the ask pushed", func() bool { return pushes() == 1 })
	e.Must("deck.setting_set", map[string]any{"name": "confirm_hours", "value": "2"}, nil)
	short := laterAsk(e, "gemma")
	e.Until("the second ask pushed", func() bool { return pushes() == 2 })
	if n := asksCounted(e.Device("phone")); n != 2 {
		t.Fatalf("both asks count before Later: %d", n)
	}

	var set struct {
		LaterUntil string `json:"later_until"`
	}
	e.Must("deck.ask_later", map[string]any{"ask": kept}, &set)
	e.Must("deck.ask_later", map[string]any{"ask": short, "until": "evening"}, nil)
	morning := time.Date(harness.T0.Year(), harness.T0.Month(), harness.T0.Day(), 9, 0, 0, 0, time.Local)
	if at, err := time.Parse(time.RFC3339Nano, set.LaterUntil); err != nil || !at.Equal(morning) {
		t.Fatalf("Later without a time is tomorrow morning, 9:00 of the owner's clock: %q %v", set.LaterUntil, err)
	}

	phone := e.Device("phone")
	read := func(in map[string]any) []laterRow {
		var rows []laterRow
		phone.Must("deck.asks_list", in, &rows)
		return rows
	}
	rows := read(nil)
	if len(rows) != 0 || asksCounted(phone) != 0 {
		t.Fatalf("asks set aside leave what waits and the count on another device: %+v", rows)
	}
	rows = read(map[string]any{"later": true})
	if len(rows) != 2 || !rows[0].Later || rows[0].ID != kept || rows[0].LaterUntil != set.LaterUntil || !rows[1].Later {
		t.Fatalf("a read of those set aside marks each later: %+v", rows)
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	seen := e.Events(ctx)
	e.Clock.Add(time.Hour + time.Minute)
	e.Tick()
	told := false
	for !told {
		select {
		case ev := <-seen:
			told = ev.Topic == events.Asks
		case <-time.After(5 * time.Second):
			t.Fatal("an ask that comes back tells the clients that read what waits")
		}
	}
	rows = read(nil)
	if len(rows) != 1 || rows[0].ID != kept || rows[0].Later || asksCounted(phone) != 1 {
		t.Fatalf("at its time the ask comes back; the one set aside till the evening stays away: %+v", rows)
	}
	if n := pushes(); n != 2 {
		t.Fatalf("an ask that comes back pushes nothing: %d pushes", n)
	}
	e.Clock.Add(10 * time.Hour)
	e.Tick()
	rows = read(map[string]any{"later": true})
	if len(rows) != 2 || rows[1].ID != short || !rows[1].Expired || rows[1].Later {
		t.Fatalf("an ask whose term came while it was set aside has expired: %+v", rows)
	}
	e.Refused("deck.ask_later", map[string]any{"ask": 99999}, 404, "no ask")
}

// TestAnAgentCannotSetAnAskAside: only the owner sets an ask aside; an agent's tool and an automation token are
// refused, and the ask still counts.
func TestAnAgentCannotSetAnAskAside(t *testing.T) {
	t.Parallel()
	var target atomic.Int64
	said := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, bad := c.Tool(ctx, "ask_later", map[string]any{"ask": target.Load(), "until": "hour"})
		if !bad {
			out = "allowed: " + out
		}
		said <- out
		return provider.Result{Text: "done"}
	}))
	laterSetup(e)
	target.Store(laterAsk(e, "qwen"))

	e.Run(e.Project("work", harness.PlainManifest), "work")
	if out := <-said; strings.HasPrefix(out, "allowed: ") {
		t.Fatalf("an agent's tool cannot set an ask aside: %s", out)
	}
	_, tok := e.Token("cli", "*")
	if code, out := e.As(tok).Call("deck.ask_later", map[string]any{"ask": target.Load()}); code == 200 {
		t.Fatalf("an automation token cannot set an ask aside: %s", out)
	}
	if n := asksCounted(e.Device("phone")); n != 1 {
		t.Fatalf("the ask still counts: %d", n)
	}
}

// TestLaterIsTheServersButtonOfItsTimes: an ask's Later comes from the server with its command, the times it offers
// and their words, the last the one it takes by default; the client's press of a time sets the ask aside. spec: SCR-036, SCR-041
func TestLaterIsTheServersButtonOfItsTimes(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	laterSetup(e)
	id := laterAsk(e, "qwen")
	type press struct {
		Verb, Label, Role, Command, Input string
		Hold                              bool
		Params                            map[string]any
		Options, Labels                   []string
	}
	button := func(must func(string, any, any)) (press, map[string]any) {
		var rows []struct{ Actions []map[string]any }
		must("deck.asks_list", nil, &rows)
		if len(rows) != 1 || len(rows[0].Actions) == 0 {
			t.Fatalf("one ask with its buttons: %+v", rows)
		}
		raw := rows[0].Actions[len(rows[0].Actions)-1]
		var p press
		b, _ := json.Marshal(raw)
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		return p, raw
	}
	p, raw := button(e.Must)
	want := press{Verb: "later", Label: "Later", Role: "aside", Command: "deck.ask_later", Input: "until", Hold: true,
		Params: map[string]any{"ask": float64(id)}, Options: []string{"hour", "evening", "morning"},
		Labels: []string{"In an hour", "This evening", "Tomorrow morning"}}
	if fmt.Sprint(p) != fmt.Sprint(want) {
		t.Fatalf("Later is the server's button of deck.ask_later with its times and words:\n got %+v\nwant %+v", p, want)
	}
	if ru, _ := button(e.In("ru").Must); ru.Labels[0] == "In an hour" || ru.Label == "Later" {
		t.Fatalf("the times speak the owner's language: %+v", ru)
	}
	params := maps.Clone(raw["params"].(map[string]any))
	params[p.Input] = p.Options[1]
	if code, out := e.Press(map[string]any{"command": p.Command, "params": params}); code != 200 || !strings.Contains(string(out), "later_until") {
		t.Fatalf("a press of this evening sets the ask aside: %d %s", code, out)
	}
	var rows []laterRow
	e.Must("deck.asks_list", map[string]any{"later": true}, &rows)
	evening := time.Date(harness.T0.Year(), harness.T0.Month(), harness.T0.Day(), 19, 0, 0, 0, time.Local)
	if len(rows) != 1 || !rows[0].Later {
		t.Fatalf("the ask is set aside: %+v", rows)
	}
	if at, err := time.Parse(time.RFC3339Nano, rows[0].LaterUntil); err != nil || !at.Equal(evening) {
		t.Fatalf("until this evening, 19:00 of the owner's clock: %q %v", rows[0].LaterUntil, err)
	}
}
