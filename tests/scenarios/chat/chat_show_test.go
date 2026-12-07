package chat

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// The owner asks on one device to be shown a tab of a module: the master's turn opens it there and on no other
// device, a screen the module lacks and a module's script are refused, and the show writes no row (MST-035).
func TestTheMasterShowsAScreenOnTheDeviceSpokenOn(t *testing.T) {
	t.Parallel()
	type turn struct {
		shown, absent string
		absentBad     bool
		before, after string
	}
	got := make(chan turn, 1)
	var e *harness.Env
	e = harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if !strings.Contains(c.Req.Prompt, "show me") {
			return provider.Result{Text: "ok"}
		}
		var tn turn
		tn.before = dataRows(e)
		tn.shown, _ = c.Tool(ctx, "screen_show", map[string]any{"project": "notes", "screen": "main", "tab": "Top"})
		tn.after = dataRows(e)
		tn.absent, tn.absentBad = c.Tool(ctx, "screen_show", map[string]any{"project": "notes", "screen": "gone"})
		got <- tn
		return provider.Result{Text: "Opened."}
	}))
	e.Project("notes", harness.WebManifest("http://notes.example"))
	a, b := e.Device("A"), e.Device("B")
	var sent struct{ Topic int64 }
	a.Must("deck.chat_send", map[string]any{"text": "hello"}, &sent)
	b.Must("deck.chat_send", map[string]any{"text": "show me the best notes", "topic": sent.Topic}, nil)
	tn := <-got
	if !strings.Contains(tn.shown, `#/p/notes/main?tab=Top`) {
		t.Fatalf("the master shows the tab: %s", tn.shown)
	}
	if tn.before != tn.after {
		t.Fatalf("a show writes no row:\n%s\n%s", tn.before, tn.after)
	}
	if !tn.absentBad || !strings.Contains(tn.absent, `no screen "gone"`) {
		t.Fatalf("a screen the module lacks is refused: %v %s", tn.absentBad, tn.absent)
	}
	var on, off struct {
		ID      int64
		Address string
	}
	b.Must("deck.shown_get", map[string]any{}, &on)
	a.Must("deck.shown_get", map[string]any{}, &off)
	if on.ID == 0 || on.Address != "#/p/notes/main?tab=Top" {
		t.Fatalf("the device spoken on reads the show: %+v", on)
	}
	if off != (struct {
		ID      int64
		Address string
	}{}) {
		t.Fatalf("another device reads none: %+v", off)
	}
	var device, mine int64
	// The device of a message is deck's own: no read shows it.
	e.SQLRow(`SELECT device FROM chat_message WHERE topic_id = ? AND role = 'owner' ORDER BY id DESC LIMIT 1`, sent.Topic).Scan(&device)
	// The id of a device no read gives.
	e.SQLRow(`SELECT id FROM device WHERE name = 'B'`).Scan(&mine)
	if device == 0 || device != mine {
		t.Fatalf("the message keeps the device it was sent from: %d, B is %d", device, mine)
	}

	e.Project("tool", harness.ScriptManifest("main", "", ""))
	e.SaveScript("tool", "scripts/main.py", harness.DeckCallScript)
	if c := e.ScriptCall("tool", "deck.screen_show", map[string]any{"project": "notes", "screen": "main"}); c.Status < 400 {
		t.Fatalf("a module's script shows no screen: %+v", c)
	}
	e.Refused("deck.screen_show", map[string]any{"project": "notes", "screen": "main"}, 403, "only master may call it")
}

// dataRows says how many rows the tables of the owner's data hold and their newest, to see a call wrote none.
func dataRows(e *harness.Env) string {
	var out []string
	for _, table := range []string{"project", "record", "document", "document_revision", "setting", "layout", "right_grant",
		"assignment", "trigger", "file", "ask", "feed", "chat_topic", "chat_message", "device"} {
		var n, last int64
		// The counts of rows of every table, which no read gives.
		e.SQLRow(fmt.Sprintf(`SELECT count(*), coalesce(max(rowid), 0) FROM %s`, table)).Scan(&n, &last)
		out = append(out, fmt.Sprintf("%s %d/%d", table, n, last))
	}
	return strings.Join(out, ", ")
}
