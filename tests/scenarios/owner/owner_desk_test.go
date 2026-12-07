package owner

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheTilesStandWhereEachDevicePutThem: a device keeps its cards for its columns, derives a narrower grid from its
// wider one, starts from another's or the order alone; the menu follows the order, a paused module keeps its cell.
func TestTheTilesStandWhereEachDevicePutThem(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	if v := e.Desk("laptop", 4); len(v.Cards) != 0 || v.Own {
		t.Fatalf("a deck nobody placed gives no layout: %+v", v)
	}
	e.Place("laptop", 4, harness.DeskCard{ID: "today", X: 0, Y: 0, W: 2, H: 1}, harness.DeskCard{ID: "gamma", X: 2, Y: 0, W: 2, H: 2}, harness.DeskCard{ID: "alpha", X: 0, Y: 1, W: 1, H: 1},
		harness.DeskCard{ID: "beta", X: 3, Y: 3, W: 1, H: 1}, harness.DeskCard{ID: "nowhere", X: 0, Y: 3, W: 1, H: 1})
	own := e.Desk("laptop", 4)
	if !own.Own || own.Columns != 4 || len(own.Cards) != 4 || !slices.Contains(own.Cards, harness.DeskCard{ID: "gamma", X: 2, Y: 0, W: 2, H: 2}) {
		t.Fatalf("a device gets its own layout, a card of no module dropped: %+v", own)
	}
	if v := e.Desk("laptop", 3); !v.Own || v.Columns != 4 {
		t.Fatalf("a narrower grid derives from the device's wider layout: %+v", v)
	}
	if v := e.Desk("tablet", 4); v.Own || v.Columns != 4 || len(v.Cards) != 4 {
		t.Fatalf("another device starts from the newest layout of its columns: %+v", v)
	}
	phone := e.Desk("phone", 2)
	if phone.Own || phone.Columns != 0 || phone.Cards[0].ID != "today" || phone.Cards[1].ID != "gamma" {
		t.Fatalf("a device of other columns gets the order alone, in reading order: %+v", phone)
	}
	if names, _ := e.SideMenu(); !slices.Equal(names, []string{"gamma", "alpha", "beta"}) {
		t.Fatalf("the menu goes in the order of the newest layout: %v", names)
	}
	e.Device("laptop").Refused("deck.layout_set", map[string]any{"columns": 4, "cards": `[{"id": "gamma", "x": 3, "y": 0, "w": 2, "h": 1}]`}, 422, "does not fit")
	e.Device("laptop").Refused("deck.layout_set", map[string]any{"columns": 4, "cards": `[{"id": "today", "x": 0, "y": 0, "w": 1, "h": 1}]`}, 422, "two cells")
	e.Place("desk", 3, harness.DeskCard{ID: "today", X: 0, Y: 0, W: 2, H: 1}, harness.DeskCard{ID: "beta", X: 2, Y: 0, W: 1, H: 1})
	if v := e.Desk("desk", 5); !v.Own || v.Columns != 3 {
		t.Fatalf("a wider grid of a device takes its narrower layout as it is: %+v", v)
	}
	e.Place("pocket", 1, harness.DeskCard{ID: "today", X: 0, Y: 0, W: 1, H: 3}, harness.DeskCard{ID: "beta", X: 0, Y: 3, W: 1, H: 2})
	if v := e.Desk("pocket", 2); !v.Own || v.Columns != 2 || !slices.Equal(v.Cards, []harness.DeskCard{{ID: "today", X: 0, Y: 0, W: 2, H: 3}, {ID: "beta", X: 0, Y: 3, W: 2, H: 2}}) {
		t.Fatalf("the cards of a grid of one column go across a wider one, their heights kept: %+v", v)
	}
	e.Must("deck.project_pause", map[string]any{"project": "alpha", "paused": true}, nil)
	e.Place("laptop", 4, harness.DeskCard{ID: "today", X: 0, Y: 0, W: 2, H: 1}, harness.DeskCard{ID: "gamma", X: 2, Y: 0, W: 2, H: 2}, harness.DeskCard{ID: "beta", X: 3, Y: 3, W: 1, H: 1})
	e.Must("deck.project_pause", map[string]any{"project": "alpha", "paused": false}, nil)
	if v := e.Desk("laptop", 4); !slices.Contains(v.Cards, harness.DeskCard{ID: "alpha", X: 0, Y: 1, W: 1, H: 1}) {
		t.Fatalf("a paused module keeps its cell for its resume: %+v", v)
	}
}

// TestTodayInBriefSaysTheMostPressingFirst: the card of Today says what waits first, then what failed and runs, and
// on a calm day that all is well, with what the day cost and what runs next.
func TestTodayInBriefSaysTheMostPressingFirst(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))

	e.Project("digest", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	var lines []struct{ Kind, Title string }
	read := func() []string {
		lines = nil
		e.Must("deck.today_get", map[string]any{"lang": "ru"}, &lines)
		var kinds []string
		for _, l := range lines {
			kinds = append(kinds, l.Kind)
		}
		return kinds
	}
	if kinds := read(); !slices.Equal(kinds, []string{"calm", "day", "spent", "next"}) || lines[1].Title != "Сделано сегодня: 0" || !strings.HasPrefix(lines[3].Title, "Дальше: work") {
		t.Fatalf("a calm day says so, what it cost and what runs next: %+v", lines)
	}
	e.WaitState(e.Start("digest", "work", nil), "error")
	_, tok := e.Token("asker", "deck.model_set")
	if code, out := e.As(tok).Call("deck.model_set", map[string]any{"connection": "none", "model": "x"}); code != 200 || !strings.Contains(string(out), `"waiting"`) {
		t.Fatalf("a token's call waits for the owner: %d %s", code, out)
	}
	if kinds := read(); !slices.Equal(kinds[:2], []string{"asks", "failures"}) || lines[0].Title != "Ждёт одно решение" {
		t.Fatalf("what waits comes first, then what failed: %+v", lines)
	}
	if items := harness.BlockData[[]harness.ListItem](t, e.Screen("", "today", map[string]any{"widget": "2x1"})["b0"]["items"]); len(items) != 2 {
		t.Fatalf("the card of Today of two cells holds two lines: %+v", items)
	}
}

// TestDekiDrawsAViewForTheSizeOfACard: the button of a card with a widget asks the master for its look in a new topic of
// the chat, the size of the card in the screen of the message, on the model of the role widget once the owner picked one.
func TestDekiDrawsAViewForTheSizeOfACard(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("shelf", harness.WidgetsManifest)
	draw := func() map[string]any {
		var m struct {
			Projects []struct{ Draw map[string]any }
		}
		e.Must("deck.menu_get", nil, &m)
		if len(m.Projects) != 1 || m.Projects[0].Draw["command"] != "deck.chat_send" || m.Projects[0].Draw["chat"] != true {
			t.Fatalf("the card asks the master in the chat: %+v", m)
		}
		return m.Projects[0].Draw
	}
	press := func(a map[string]any) int64 {
		params := a["params"].(map[string]any)
		params["screen"] = map[string]any{"screen": "apps", "project": "shelf", "size": "4x2"}
		var sent struct{ Topic int64 }
		e.Must("deck.chat_send", params, &sent)
		return sent.Topic
	}
	a := draw()
	if _, ok := a["params"].(map[string]any)["model"]; ok {
		t.Fatalf("without the role widget the master's own model replies: %+v", a)
	}
	topic := press(a)
	msgs := e.ChatMessages(topic)
	if len(msgs) == 0 || !strings.Contains(msgs[0].Text, "look of the widget") || !strings.Contains(string(msgs[0].Screen), `"size":"4x2"`) ||
		!strings.Contains(string(msgs[0].Screen), `"project":"shelf"`) {
		t.Fatalf("the master is told the module and the size: %+v", msgs)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "widget", "models": []string{"quiet"}}, nil)
	topic = press(draw())
	var topics []struct {
		ID    int64
		Model string
	}
	e.ChatTopics(false, &topics)
	if i := slices.IndexFunc(topics, func(x struct {
		ID    int64
		Model string
	}) bool {
		return x.ID == topic
	}); i < 0 || topics[i].Model != "quiet" {
		t.Fatalf("the view is drawn on the model of the role widget: %+v", topics)
	}
}

// TestModulesStandInFoldersOnTheTiles: a folder is a card of its own with the modules in it, each of which leaves
// the grid; a folder with nothing in it goes, and a module cannot stand in a folder the cards do not have.
func TestModulesStandInFoldersOnTheTiles(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	e.Place("laptop", 4, harness.DeskCard{ID: "today", W: 2, H: 1}, harness.DeskCard{ID: "folder:Seldom", X: 2, W: 1, H: 2},
		harness.DeskCard{ID: "alpha", In: "Seldom"}, harness.DeskCard{ID: "beta", In: "Seldom"}, harness.DeskCard{ID: "gamma", X: 3, W: 1, H: 1},
		harness.DeskCard{ID: "folder:Empty", X: 0, Y: 1, W: 1, H: 1})
	v := e.Desk("laptop", 4)
	var folders, in []string
	for _, c := range v.Cards {
		if strings.HasPrefix(c.ID, "folder:") {
			folders = append(folders, c.ID)
		}
		if c.In != "" {
			in = append(in, c.ID+"@"+c.In)
		}
	}
	if !slices.Equal(folders, []string{"folder:Seldom"}) || !slices.Equal(in, []string{"alpha@Seldom", "beta@Seldom"}) {
		t.Fatalf("a folder keeps its modules and an empty one goes: %v %v", folders, in)
	}
	if code, out := e.Device("laptop").Call("deck.layout_set", map[string]any{"columns": 4, "cards": `[{"id": "alpha", "in": "Nowhere"}]`}); code != 422 || !strings.Contains(string(out), "Nowhere") {
		t.Fatalf("a module stands only in a folder the cards have: %d %s", code, out)
	}
	// A folder whose only module is paused holds on while the client, which does not show that module, saves.
	e.Place("laptop", 4, harness.DeskCard{ID: "today", W: 2, H: 1}, harness.DeskCard{ID: "folder:Quiet", X: 2, W: 1, H: 1},
		harness.DeskCard{ID: "gamma", In: "Quiet"}, harness.DeskCard{ID: "alpha", X: 3, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 0, Y: 1, W: 1, H: 1})
	e.Must("deck.project_pause", map[string]any{"project": "gamma", "paused": true}, nil)
	e.Place("laptop", 4, harness.DeskCard{ID: "today", W: 2, H: 1}, harness.DeskCard{ID: "folder:Quiet", X: 2, W: 1, H: 1},
		harness.DeskCard{ID: "alpha", X: 3, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 1, Y: 1, W: 1, H: 1})
	e.Must("deck.project_pause", map[string]any{"project": "gamma", "paused": false}, nil)
	if v := e.Desk("laptop", 4); !slices.ContainsFunc(v.Cards, func(c harness.DeskCard) bool { return c.ID == "gamma" && c.In == "Quiet" }) {
		t.Fatalf("a paused module comes back into its folder: %+v", v.Cards)
	}
	if code, _ := e.Device("laptop").Call("deck.layout_set", map[string]any{"columns": 4, "cards": `[{"id": "folder:   ", "x": 0, "y": 0, "w": 1, "h": 1}]`}); code != 422 {
		t.Fatalf("a folder of no words is refused: %d", code)
	}
}

// TestTheLinesOfTodayOpenTheirPages: each line of Today opens its own page.
func TestTheLinesOfTodayOpenTheirPages(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("lab", harness.WidgetsOfWork)
	lines := harness.BlockData[[]harness.ListItem](t, e.Screen("", "today", nil)["b0"]["items"])
	opens := map[string]string{}
	for _, l := range lines {
		for _, a := range l.Actions {
			opens[l.Title] = fmt.Sprint(a["screen"])
		}
	}
	if !slices.Contains(slices.Collect(maps.Values(opens)), "schedule") {
		t.Fatalf("a line of Today opens its page, the day the schedule: %v", opens)
	}
}
