package owner

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

type feedChange struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Author  string `json:"author"`
	Text    string `json:"text"`
	CanUndo bool   `json:"can_undo"`
}

// TestTheOwnersPressIsTheYesToTheCallItsButtonNames: Apply pressed makes the assignment its row shows at once, listed
// with its undo; the same apply by the schedule, a call the button did not name and a run of another caller still ask.
func TestTheOwnersPressIsTheYesToTheCallItsButtonNames(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	for _, m := range []string{"qwen", "gemma", "llama"} {
		e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": m, "kind": "text", "call_usd": 0.01}, nil)
	}
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.PickerManifest)
	e.SaveScript("picker", "scripts/apply.py", harness.ApplyScript)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)
	e.Must("deck.record_upsert", map[string]any{"project": "picker", "collection": "proposals",
		"records": harness.Jsonl(map[string]any{"name": "a", "project": "films", "models": "openrouter/qwen,openrouter/gemma"})}, nil)

	apply := e.RowAction("picker", "main", "picker.apply", nil)
	code, out := e.Press(apply)
	if code != 200 {
		t.Fatalf("the press starts apply: %d %s", code, out)
	}
	var run struct{ Process int64 }
	_ = json.Unmarshal(out, &run)
	if p := e.WaitState(run.Process, "done", "error"); p.State != "done" || strings.Contains(string(p.Result), "waiting") {
		t.Fatalf("the call the button names is made at once: %+v", p)
	}
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen", "openrouter/gemma"}) {
		t.Fatalf("the press applies the models its row shows: %v", got)
	}
	var asks []harness.Ask
	e.Must("deck.asks_list", nil, &asks)
	if len(asks) != 0 {
		t.Fatalf("nothing waits for a second yes: %+v", asks)
	}
	var feed []feedChange
	e.Must("deck.feed_list", map[string]any{"kind": "change"}, &feed)
	if len(feed) != 1 || !feed[0].CanUndo || !strings.Contains(feed[0].Text, "deck.assignment_set by your press: text of films: openrouter/gemma → openrouter/qwen, openrouter/gemma") {
		t.Fatalf("the change is listed with its undo: %+v", feed)
	}
	var ru []feedChange
	e.Must("deck.feed_list", map[string]any{"kind": "change", "lang": "ru"}, &ru)
	if len(ru) != 1 || !strings.Contains(ru[0].Text, "по вашему нажатию") {
		t.Fatalf("the change is told in the owner's words: %+v", ru)
	}
	e.Must("deck.feed_undo", map[string]any{"entry": feed[0].ID}, nil)
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/gemma"}) {
		t.Fatalf("the undo sets the models back: %v", got)
	}

	// The same apply by the schedule asks, as before.
	e.Clock.Add(time.Hour + time.Minute)
	e.Schedule()
	e.Until("the scheduled apply to ask", func() bool {
		var as []harness.Ask
		e.Must("deck.asks_list", nil, &as)
		return len(as) == 1
	})
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/gemma"}) {
		t.Fatalf("the schedule changes nothing without the owner: %v", got)
	}
	e.Must("deck.asks_list", nil, &asks)
	e.Answer(asks[0].ID, "deny")

	// A row whose run calls with other params than the button named still asks.
	e.Must("deck.record_upsert", map[string]any{"project": "picker", "collection": "proposals",
		"records": harness.Jsonl(map[string]any{"name": "a", "project": "films", "models": "openrouter/llama"})}, nil)
	other := e.RowAction("picker", "main", "picker.apply", nil)
	params := other["params"].(map[string]any)
	params["allows"] = apply["params"].(map[string]any)["allows"]
	_, out = e.Press(other)
	_ = json.Unmarshal(out, &run)
	if p := e.WaitState(run.Process, "done", "error"); !strings.Contains(string(p.Result), "waiting") {
		t.Fatalf("a call the press did not name waits for the owner: %+v", p)
	}
	e.Must("deck.asks_list", nil, &asks)
	e.Answer(asks[0].ID, "deny")

	// The yes is the owner's alone: a run that gives allows to a command it starts is refused.
	_, out = e.Call("picker.apply", map[string]any{"id": apply["params"].(map[string]any)["id"], "relay": other["params"].(map[string]any)["allows"]})
	_ = json.Unmarshal(out, &run)
	if relay := e.WaitState(run.Process, "done", "error"); !strings.Contains(string(relay.Result), "allows comes only with a press of the owner") {
		t.Fatalf("a run another caller started is no press of the owner: %+v", relay)
	}
	if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/gemma"}) {
		t.Fatalf("nothing but the press changed the models: %v", got)
	}
}

// TestAPressStandsForNoMoneyAndNoFrame: a button may not name a call that sets prices, a custom block's frame presses
// without the owner so its buttons name none, and allows comes from the property alone, not from a param.
func TestAPressStandsForNoMoneyAndNoFrame(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	form := `{"connection": "openrouter", "model": "llama", "kind": "text", "free": true}`
	params, _ := json.Marshal(map[string]string{"method": "deck.model_set", "form": form})
	e.Project("picker", harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Models", "blocks": [
    {"type": "actions", "title": "Model", "actions": [{"label": "Add", "command": "main", "params": `+string(params)+`,
      "allows": [{"command": "deck.model_set", "params": {"connection": "openrouter", "model": "llama", "kind": "text", "free": "true"}}]}]}]}], "menu": ["main"]`))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)
	add := e.RowAction("picker", "main", "picker.main", nil)
	if _, ok := add["params"].(map[string]any)["allows"]; !ok {
		t.Fatalf("the button names its call: %+v", add)
	}
	_, out := e.Press(add)
	var run struct{ Process int64 }
	_ = json.Unmarshal(out, &run)
	if p := e.WaitState(run.Process, "done", "error"); !strings.Contains(string(p.Result), "waiting") {
		t.Fatalf("a model with its price waits for the owner's own yes, press or not: %+v", p)
	}

	frame := harness.ManifestWith(harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Models", "blocks": [
    {"type": "custom", "document": "custom/x.html", "actions": [{"label": "Add", "command": "main", "params": {"method": "x"},
      "allows": [{"command": "deck.model_set", "params": {"model": "llama"}}]}]}]}]`), `"title": "Frame"`)
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "picker", "manifest": frame}); code < 400 || !strings.Contains(string(out), "custom block") {
		t.Fatalf("a custom block names no call its press allows: %d %s", code, out)
	}
	literal := harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Models", "blocks": [
    {"type": "actions", "title": "Model", "actions": [{"label": "Add", "command": "main", "params": {"allows": "[]"}}]}]}]`)
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "picker", "manifest": literal}); code < 400 || !strings.Contains(string(out), `"allows"`) {
		t.Fatalf("allows is no param a button sets itself: %d %s", code, out)
	}
}

// TestAllowsComeOnlyFromAButtonDeckDrew: the calls a press allows are deck's own signed field of the button it drew;
// one written by hand, one moved to another command and one a custom block would fill are refused.
func TestAllowsComeOnlyFromAButtonDeckDrew(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.PickerManifest)
	e.SaveScript("picker", "scripts/apply.py", harness.ApplyScript)
	e.Must("deck.record_upsert", map[string]any{"project": "picker", "collection": "proposals",
		"records": harness.Jsonl(map[string]any{"name": "a", "project": "films", "models": "openrouter/qwen"})}, nil)
	apply := e.RowAction("picker", "main", "picker.apply", nil)
	params := apply["params"].(map[string]any)
	signed, _ := params["allows"].(string)
	parts := strings.SplitN(signed, ".", 3)
	calls := parts[len(parts)-1]
	if len(parts) != 3 || !strings.HasPrefix(calls, "[") {
		t.Fatalf("the button carries its calls signed by deck: %q", signed)
	}

	// A forged signature differs from the signed one in its first two characters, whatever they were.
	forged := "00" + signed[2:]
	if strings.HasPrefix(signed, "00") {
		forged = "ff" + signed[2:]
	}
	for what, allows := range map[string]string{"bare": calls, "forged": forged, "of another": "ab." + parts[1] + "." + calls,
		"with another end": parts[0] + ".9999999999." + calls} {
		code, out := e.Call("picker.apply", map[string]any{"id": params["id"], "allows": allows})
		if code < 400 || !strings.Contains(string(out), "only with a button deck drew") {
			t.Fatalf("allows %s is refused: %d %s", what, code, out)
		}
	}
	code, out := e.Call("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}, "allows": signed})
	if code < 400 || !strings.Contains(string(out), "only with a button deck drew") {
		t.Fatalf("allows drawn for another command is refused: %d %s", code, out)
	}
	if got := e.Assigned("films", "text"); len(got) != 0 {
		t.Fatalf("nothing was assigned: %v", got)
	}

	frame := harness.ManifestWith(harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Frame", "blocks": [
    {"type": "custom", "document": "custom/x.html", "actions": [{"label": "Add", "command": "main", "from_block": ["method", "allows"]}]}]}]`), `"title": "Frame"`)
	if code, out := e.Call("deck.manifest_save", map[string]any{"project": "picker", "manifest": frame}); code < 400 || !strings.Contains(string(out), `"allows"`) {
		t.Fatalf("a custom block fills no allows: %d %s", code, out)
	}
}

// TestAButtonDrawnBeforeARestartStillAllowsItsCall: the calls a button allows are signed with a key deck keeps, so a
// press of a screen drawn before a restart is the yes it was.
func TestAButtonDrawnBeforeARestartStillAllowsItsCall(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	for _, m := range []string{"qwen", "gemma"} {
		e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": m, "kind": "text", "call_usd": 0.01}, nil)
	}
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.PickerManifest)
	e.SaveScript("picker", "scripts/apply.py", harness.ApplyScript)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)
	e.Must("deck.record_upsert", map[string]any{"project": "picker", "collection": "proposals",
		"records": harness.Jsonl(map[string]any{"name": "a", "project": "films", "models": "openrouter/qwen"})}, nil)
	apply := e.RowAction("picker", "main", "picker.apply", nil)
	stale := e.RowAction("picker", "main", "picker.apply", nil)

	e2 := e.Restart()
	code, out := e2.Press(apply)
	if code != 200 {
		t.Fatalf("a press of a button drawn before the restart starts its run: %d %s", code, out)
	}
	var run struct{ Process int64 }
	_ = json.Unmarshal(out, &run)
	if p := e2.WaitState(run.Process, "done", "error"); p.State != "done" || strings.Contains(string(p.Result), "waiting") {
		t.Fatalf("the call the button names is made at once: %+v", p)
	}
	if got := e2.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
		t.Fatalf("the press applies the models its row shows: %v", got)
	}
	// A button allows its calls a week: past that its press is refused.
	e2.Clock.Add(9 * 24 * time.Hour)
	if code, out := e2.Press(stale); code < 400 || !strings.Contains(string(out), "press it again") {
		t.Fatalf("a button drawn more than a week ago allows nothing: %d %s", code, out)
	}
	// The key is of this deck's folder: another deck does not take its buttons.
	if code, out := harness.New(t).Press(apply); code < 400 || !strings.Contains(string(out), "press it again") {
		t.Fatalf("another deck refuses a button this one drew: %d %s", code, out)
	}
}

// TestAPressSentAgainActsOnce: a press sent again with its key gives the answer of the first and acts once; a new press
// acts again, its key with another input is refused; a press that gave a token is not answered twice.
func TestAPressSentAgainActsOnce(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("plain", harness.PlainManifest)
	var first, again struct{ Process int64 }
	e.Pressing("p1").Must("plain.work", nil, &first)
	e.WaitState(first.Process, "done", "error")
	e.Pressing("p1").Must("plain.work", nil, &again)
	if again.Process != first.Process || e.CountOf("work") != 1 {
		t.Fatalf("the press sent again is the first one: %d of %d, %d runs", again.Process, first.Process, e.CountOf("work"))
	}
	e.Pressing("p2").Must("plain.work", nil, &again)
	if again.Process == first.Process {
		t.Fatalf("a new press acts again: %d", again.Process)
	}
	e.WaitState(again.Process, "done", "error")
	e.Pressing("c1").Must("deck.chat_send", map[string]any{"text": "a"}, nil)
	e.Pressing("c1").Refused("deck.chat_send", map[string]any{"text": "b"}, 422, "another call")
	token := map[string]any{"name": "shortcuts", "commands": []string{"deck.owner_notify"}}
	e.Pressing("t1").Must("deck.token_create", token, nil)
	e.Pressing("t1").Refused("deck.token_create", token, 403, "not given twice")
	var tokens []map[string]any
	e.Must("deck.tokens_list", nil, &tokens)
	if len(tokens) != 1 {
		t.Fatalf("the press sent again made no second token: %d", len(tokens))
	}
}

// buttonKeys are the keys under which deck's reads give a button or a list of buttons.
var buttonKeys = []string{"buttons", "open", "mark_read", "send", "archive", "delete", "choose", "transcribe", "save", "revert",
	"stop", "retry", "go", "action", "actions", "revoke", "stop_push", "use", "say", "draw", "allow", "deny"}

// presses decodes every button of a read as one manifest.Press, a key it does not know refused.
func presses(t *testing.T, raw json.RawMessage) []manifest.Press {
	t.Helper()
	var out []manifest.Press
	one := func(b json.RawMessage) {
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		var p manifest.Press
		if err := d.Decode(&p); err != nil {
			t.Fatalf("a button deck drew is no Press: %v: %s", err, b)
		}
		out = append(out, p)
	}
	var walk func(json.RawMessage)
	walk = func(v json.RawMessage) {
		var obj map[string]json.RawMessage
		var list []json.RawMessage
		switch {
		case json.Unmarshal(v, &obj) == nil:
			for k, x := range obj {
				if !slices.Contains(buttonKeys, k) {
					walk(x)
					continue
				}
				var each []json.RawMessage
				if json.Unmarshal(x, &each) == nil {
					for _, b := range each {
						one(b)
					}
				} else if bytes.HasPrefix(bytes.TrimSpace(x), []byte("{")) {
					one(x)
				}
			}
		case json.Unmarshal(v, &list) == nil:
			for _, x := range list {
				walk(x)
			}
		}
	}
	walk(raw)
	return out
}

// TestEveryButtonDeckDrawsIsOnePress: the buttons of a note, a chat's form, a document page, Today, the devices, the
// themes, a sign-in ask and a process chat are each one Press, with no key beside its fields.
func TestEveryButtonDeckDrawsIsOnePress(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if strings.Contains(c.Req.Prompt, "an offer") {
			if text, bad := c.Tool(ctx, "chat_block_show", map[string]any{"block": `{"type": "form", "title": "Offer", "submit": "Send",
				"input": {"type": "object", "properties": {"price": {"type": "integer", "title": "Price"}}}}`}); bad {
				return provider.Result{Text: "refused: " + text}
			}
			return provider.Result{Text: "Fill in the offer."}
		}
		if text, bad := c.Tool(ctx, "owner_notify", map[string]any{"text": "Done", "screen": "deck/schedule",
			"actions": `[{"label": "Again", "command": "work", "confirm": true, "icon": "refresh"}]`}); bad {
			return provider.Result{Text: "refused: " + text}
		}
		return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
	}))
	p := e.Project("plain", harness.PlainManifest)
	e.WaitState(e.Run(p, "work"), "done")
	var feed json.RawMessage
	e.Must("deck.feed_list", map[string]any{"kind": "note"}, &feed)
	got := presses(t, feed)
	if !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Command == "plain.work" && b.Label == "Again" && b.Confirm }) ||
		!slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "open" && b.Screen == "schedule" }) ||
		!slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "mark_read" && b.Command == "deck.feed_mark_read" }) {
		t.Fatalf("a note gives its button, its open and its mark read: %+v", got)
	}

	topic := e.Say(0, "make an offer")
	var chat map[string]json.RawMessage
	e.Until("the form the master showed", func() bool {
		e.ChatRead(map[string]any{"topic": strconv.FormatInt(topic, 10)}, &chat)
		return bytes.Contains(chat["messages"], []byte(`"Offer"`))
	})
	raw, _ := json.Marshal(chat)
	got = presses(t, raw)
	if !slices.ContainsFunc(got, func(b manifest.Press) bool {
		return b.Command == "deck.ask_answer" && b.Input == "answer" && b.Label == "Send"
	}) ||
		!slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "send" && b.Command == "deck.chat_send" }) ||
		!slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Command == "deck.recording_transcribe" && b.Input == "file" }) {
		t.Fatalf("a chat gives the send of its form, its own send and its voice: %+v", got)
	}

	e.Project("web", harness.DocsManifest)
	var d struct{ ID int64 }
	for _, text := range []string{"first", "second"} {
		e.Must("deck.document_save", map[string]any{"project": "web", "name": "notes/a.md", "kind": "doc", "text": text}, &d)
	}
	page, _ := json.Marshal(e.View("web", "document", map[string]any{"record": d.ID}).Data)
	got = presses(t, page)
	if !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "save" && b.Command == "deck.document_save" }) ||
		!slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "revert" && b.Params["revision"] == float64(1) }) {
		t.Fatalf("a document page gives its save and the revert of its older revision: %+v", got)
	}

	var today, devices, themes json.RawMessage
	e.Must("deck.today_get", nil, &today)
	if got = presses(t, today); !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "open" && b.Screen != "" }) {
		t.Fatalf("a line of Today opens its page: %+v", got)
	}
	e.Must("deck.devices_list", nil, &devices)
	if got = presses(t, devices); !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "revoke" && b.Command == "deck.device_revoke" }) {
		t.Fatalf("a device gives its revoke: %+v", got)
	}
	e.Must("deck.themes_list", nil, &themes)
	if got = presses(t, themes); !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "use" && b.Command == "deck.theme_use" }) {
		t.Fatalf("a theme gives its use: %+v", got)
	}

	ag := &harness.SeqAgent{}
	s := harness.New(t, harness.WithAgent(ag.Script))
	s.Project("web", harness.BrowserManifest(`{"read": ["mail.example"]}`))
	id := s.Start("web", "browse", harness.Steps(harness.Nav("https://mail.example/inbox"),
		harness.Step{Tool: "browser_login_request", Args: map[string]any{"url": "https://mail.example/login", "why": "a sign-in form"}}))
	s.WaitState(id, "waiting:answer")
	s.WaitAsk()
	var asks, said json.RawMessage
	s.Must("deck.asks_list", nil, &asks)
	if got = presses(t, asks); !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "sign_in" && b.Command == "deck.browser_login" }) ||
		!slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "signed_in" && b.Command == "deck.browser_login_finish" }) {
		t.Fatalf("a sign-in ask gives its sign in and its signed in: %+v", got)
	}
	s.Must("deck.process_chat_get", map[string]any{"process": id}, &said)
	if got = presses(t, said); !slices.ContainsFunc(got, func(b manifest.Press) bool { return b.Verb == "send" && b.Input == "text" }) {
		t.Fatalf("a running agent's chat gives its send: %+v", got)
	}
}
