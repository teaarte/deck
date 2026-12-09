package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/tests/harness"
)

// screenAs is the view of a screen read through deck.screen_get by act.
func screenAs(e *harness.Env, act registry.Actor, in map[string]any) *harness.View {
	e.T.Helper()
	raw, _ := json.Marshal(in)
	out, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: act, Command: "deck.screen_get", Input: raw})
	if err != nil {
		e.T.Fatal(err)
	}
	b, _ := json.Marshal(out)
	return e.ViewOf(b)
}

// TestTheMasterReadsAScreenWithoutTheBodiesOfDocuments: a screen read by anyone but the owner gives the HTML of a
// custom block and the text of a document by name and size, not whole; the owner reads them whole.
func TestTheMasterReadsAScreenWithoutTheBodiesOfDocuments(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.DocsManifest)
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "custom/chart.html", "kind": "custom", "text": "<p>chart</p>"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "notes/criteria.md", "kind": "doc", "text": "be short"}, nil)
	type body struct {
		HTML, Text *string
		Name       string
		Size       int
		Whole      map[string]string
	}
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	brief := screenAs(e, master, map[string]any{"project": "web", "screen": "main"})
	if d := harness.BlockData[body](t, brief.Data["b1"]["value"]); d.Text != nil || d.Size != len("be short") || d.Name != "notes/criteria.md" ||
		d.Whole["command"] != "deck.screen_get" || d.Whole["block"] != "b1" {
		t.Fatalf("the master reads a document by its name and size, and the block that gives it whole: %+v", d)
	}
	if c := harness.BlockData[body](t, brief.Data["b4"]["value"]); c.HTML != nil || c.Size != len("<p>chart</p>") || c.Name != "custom/chart.html" || c.Whole["block"] != "b4" {
		t.Fatalf("the master reads a custom block by the name and size of its HTML: %+v", c)
	}
	for id, want := range map[string]string{"b1": "be short", "b4": "<p>chart</p>"} {
		whole := harness.BlockData[body](t, screenAs(e, master, map[string]any{"project": "web", "screen": "main", "block": id}).Data[id]["value"])
		if got := cmp.Or(whole.Text, whole.HTML); got == nil || *got != want || whole.Whole != nil {
			t.Fatalf("a read of the block alone gives %s whole: %+v", id, whole)
		}
	}
	owner := e.Screen("web", "main", nil)
	if d, c := harness.BlockData[body](t, owner["b1"]["value"]), harness.BlockData[body](t, owner["b4"]["value"]); d.Text == nil || *d.Text != "be short" || c.HTML == nil || *c.HTML != "<p>chart</p>" {
		t.Fatalf("the owner reads them whole: %+v %+v", d, c)
	}
}

// TestTheMasterReadsTheCockpit: every read of the cockpit and of the island is the master's as the owner's.
func TestTheMasterReadsTheCockpit(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	out, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: master, Command: "deck.widget_get", Input: json.RawMessage(`{"widget":"island"}`)})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	b, _ := json.Marshal(out.Data)
	var start []struct{ Kind, Title string }
	if json.Unmarshal(b, &m) != nil || json.Unmarshal(harness.ChatParts(t, m)["today"], &start) != nil || len(start) != 1 || start[0].Title == "" {
		t.Fatalf("the master reads the island's start line: %s", b)
	}
	e.Project("notes", harness.DocsManifest)
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true}, nil)
	v := screenAs(e, master, map[string]any{"screen": "cockpit"})
	if v.Shows("cannot be called") || v.Shows("only the owner sees this") {
		t.Fatalf("the master reads the cockpit: %v", v.Data)
	}
	if b, _ := json.Marshal(v.Block("Paused modules").Data); !strings.Contains(string(b), `"notes"`) {
		t.Fatalf("the master reads the paused modules: %s", b)
	}
}

// The master takes a shot of a screen: deck draws it in its own browser and keeps the picture as a file of the
// master's process, with how long it took to draw; the owner without a process gets the time alone.
func TestTheMasterTakesAShotOfAScreen(t *testing.T) {
	t.Parallel()
	got := make(chan string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		out, bad := c.Tool(ctx, "screen_capture", map[string]any{"address": "#/deck/look", "scheme": "dark", "device": "phone"})
		if bad {
			got <- "refused: " + out
		} else {
			got <- out
		}
		return provider.Result{Text: "Looked."}
	}))

	e.Say(0, "how does the settings screen look?")
	var shot struct {
		File, Path string
		MS         int64
	}
	if err := json.Unmarshal([]byte(<-got), &shot); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(shot.File, "results/screen-") || shot.MS != 12 {
		t.Fatalf("the shot is a file of the process with its time: %+v", shot)
	}
	if b, err := os.ReadFile(shot.Path); err != nil || string(b) != "PNG" {
		t.Fatalf("the picture is where the answer says: %q %v", b, err)
	}
	var owner struct {
		Kept *bool
		MS   int64
	}
	e.Must("deck.screen_capture", map[string]any{"address": "#/"}, &owner)
	if owner.Kept == nil || *owner.Kept || owner.MS != 12 {
		t.Fatalf("the owner without a process gets the time alone: %+v", owner)
	}
	e.Refused("deck.screen_capture", map[string]any{"address": "https://example.com"}, 422, "begins with #/")
	e.Refused("deck.screen_capture", map[string]any{"address": "#/", "theme": "nope"}, 404, `no theme "nope"`)
}

// shotRow is the health row of the browser of the shots on a computer, nil before it has one.
func shotRow(e *harness.Env) *struct{ Status, Error, Text string } {
	e.T.Helper()
	var rows []struct{ Subject, Status, Error, Text string }
	e.Must("deck.health_list", map[string]any{}, &rows)
	for _, r := range rows {
		if r.Subject == "screen-shot-computer" {
			return &struct{ Status, Error, Text string }{r.Status, r.Error, r.Text}
		}
	}
	return nil
}

// The health of the shots is a drawn page (SCR-029): a browser that exits with a long log makes the row of its device
// an error of one line with its cause, the log under its details, and the shot answers that line.
func TestABrowserThatDoesNotDrawFailsTheHealthOfShotsInOneLine(t *testing.T) {
	t.Parallel()
	log := strings.Repeat("chromium: warming up the profile of the browser\n", 40) + "chromium: no display to draw on"
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.Browser = []string{"sh", "-c", `printf '%s\n' "$0" >&2; exit 1`, log}
	}))
	code, out := e.Call("deck.screen_capture", map[string]any{"address": "#/"})
	if answer := strings.TrimSpace(string(out)); code == 200 || strings.Contains(answer, "\n") ||
		!strings.Contains(answer, "no display to draw on") || strings.Contains(answer, "warming up") {
		t.Fatalf("the shot answers the one line of the cause: %d %s", code, out)
	}
	row := shotRow(e)
	if row == nil || row.Status != "error" || strings.Contains(row.Error, "\n") || !strings.Contains(row.Error, "no display to draw on") ||
		strings.Count(row.Text, "warming up") < 10 {
		t.Fatalf("the row is an error of one line with the browser's log under it: %+v", row)
	}
}

// The row of the shots is ok only once the browser wrote the picture of a page (SCR-029): started and drawing
// nothing it is an error, drawing it is ok, and a page of deck that fails after the blank one drew is an error again.
func TestTheHealthOfShotsIsOkOnlyAfterAPicture(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	if row := shotRow(e); row != nil {
		t.Fatalf("no shot, no row: %+v", row)
	}
	if err := os.WriteFile(e.Browser+"/nopicture", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.Refused("deck.screen_capture", map[string]any{"address": "#/"}, 500, "gave no picture")
	if row := shotRow(e); row == nil || row.Status != "error" || !strings.Contains(row.Error, "gave no picture") {
		t.Fatalf("a browser that started and drew nothing is no ok: %+v", row)
	}
	if err := os.Remove(e.Browser + "/nopicture"); err != nil {
		t.Fatal(err)
	}
	e.Must("deck.screen_capture", map[string]any{"address": "#/"}, nil)
	if row := shotRow(e); row == nil || row.Status != "ok" {
		t.Fatalf("a browser that draws makes the row ok: %+v", row)
	}
	if err := os.WriteFile(e.Browser+"/nodraw", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.Refused("deck.screen_capture", map[string]any{"address": "#/"}, 500, "ERR_CONNECTION_REFUSED")
	if row := shotRow(e); row == nil || row.Status != "error" || !strings.Contains(row.Error, "ERR_CONNECTION_REFUSED") {
		t.Fatalf("a page of deck that fails turns the row to an error: %+v", row)
	}
}

// A token deck lends its own browser acts as its caller for a while and only reads: a page opens, nothing changes,
// and once returned it opens nothing.
func TestALentTokenOnlyReadsWhileItLasts(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	tok := e.App.Owners.Lend(registry.Actor{Kind: registry.Master, Workspace: 1}, time.Minute)
	if code, out := e.As(tok).Call("deck.screen_get", map[string]any{"screen": "settings"}); code != 200 {
		t.Fatalf("a lent token reads a screen: %d %s", code, out)
	}
	if code, out := e.As(tok).Call("deck.menu_get", map[string]any{}); code != 200 {
		t.Fatalf("a lent token reads the menu: %d %s", code, out)
	}
	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "x", "manifest": harness.PlainManifest}); code != 403 || !strings.Contains(string(out), "only reads") {
		t.Fatalf("a lent token changes nothing: %d %s", code, out)
	}
	e.App.Owners.Return(tok)
	if code, _ := e.As(tok).Call("deck.menu_get", map[string]any{}); code != 401 {
		t.Fatalf("a returned token opens nothing: %d", code)
	}
}

// A reply of the master reads the topic it answers as the owner sees it, by the chat's read and by its screen: its
// messages and the work over them; another topic is refused, and the list of topics stays the owner's.
func TestTheMasterSeesTheTopicItAnswers(t *testing.T) {
	t.Parallel()
	var other atomic.Int64
	seen := make(chan map[string]string, 1)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		var in struct{ Topic int64 }
		if m := harness.InputOf.FindStringSubmatch(c.Req.Prompt); m != nil {
			_ = json.Unmarshal([]byte(m[1]), &in)
		}
		if other.Load() == 0 {
			other.Store(in.Topic)
			return provider.Result{Text: "Noted the plan."}
		}
		got := map[string]string{}
		read := func(key, tool string, args map[string]any) {
			out, bad := c.Tool(ctx, tool, args)
			if bad {
				out = "refused: " + out
			}
			got[key] = out
		}
		own, foreign := fmt.Sprint(in.Topic), fmt.Sprint(other.Load())
		read("own", "chat_get", map[string]any{"topic": own})
		read("foreign", "chat_get", map[string]any{"topic": foreign})
		read("all", "chat_get", map[string]any{})
		read("screen", "widget_get", map[string]any{"widget": "chat", "in": fmt.Sprintf(`{"topic": %s}`, own)})
		read("foreign screen", "widget_get", map[string]any{"widget": "chat", "in": fmt.Sprintf(`{"topic": %s}`, foreign)})
		seen <- got
		return provider.Result{Text: "I see it."}
	}))

	first := e.Say(0, "the secret plan")
	e.MasterSaid(first, 1)
	e.Say(0, "look at the strip over the work")
	got := <-seen
	for _, k := range []string{"own", "all"} {
		if !strings.Contains(got[k], "look at the strip over the work") || strings.Contains(got[k], "the secret plan") {
			t.Fatalf("the master reads the messages of the topic it answers, also when it names none (%s): %s", k, got[k])
		}
	}
	if !strings.HasPrefix(got["foreign"], "refused: ") || !strings.Contains(got["foreign"], "reads only the topic") {
		t.Fatalf("the master reads no other topic: %s", got["foreign"])
	}
	var own map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got["screen"]), &own); err != nil {
		t.Fatalf("the chat widget as the master reads it: %v %s", err, got["screen"])
	}
	if parts := harness.ChatParts(t, own); !strings.Contains(string(parts["chat"]), "look at the strip over the work") || parts["topics"] != nil {
		t.Fatalf("the chat widget shows the master its topic, not the list of topics: %s", got["screen"])
	}
	if !strings.Contains(got["foreign screen"], `"state":"error"`) || strings.Contains(got["foreign screen"], "the secret plan") {
		t.Fatalf("the chat widget of another topic shows the master nothing of it: %s", got["foreign screen"])
	}
}
