package owner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/health"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/tests/harness"
)

// TestTheModulesOfSettingsAreCardsWithTheCoverOfTheTheme: a module in Settings and in Files shows the cover its card
// wears in the theme in use; its settings draw another and take it off.
func TestTheModulesOfSettingsAreCardsWithTheCoverOfTheTheme(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.FilesManifest())
	img := image.NewRGBA(image.Rect(0, 0, 800, 450))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{30, 120, 220, 255}}, image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	e.Must("deck.project_cover_set", map[string]any{"project": "notes", "file": fmt.Sprint(e.Upload("notes", "blue.png", "image/png", b.String()))}, nil)
	var m struct {
		Projects []struct{ Project, Cover string }
	}
	e.Must("deck.menu_get", nil, &m)
	type card struct {
		Title, Text, Meta string
		Cover             map[string]string
		Actions           []map[string]any
	}
	if b := e.Read("", "settings", map[string]any{"tab": "Modules"}).Block("Modules"); b.Fields["entity"] != true || b.Fields["cards"] != nil {
		t.Fatalf("the modules stand as entity cards, with no cards beside: %+v", b.Fields)
	}
	var cards []card
	_ = json.Unmarshal(e.SettingsBlock("Modules", nil)["items"], &cards)
	var said []struct{ Name, Description string }
	e.Must("deck.projects_list", nil, &said)
	described := map[string]string{}
	for _, p := range said {
		described[p.Name] = p.Description
	}
	i := slices.IndexFunc(cards, func(c card) bool { return c.Title == "notes" })
	if len(cards) != 1 || cards[i].Text != described["notes"] || cards[i].Meta != "works" {
		t.Fatalf("a card of a module says its description and state, and Deki has no card here: %+v", cards)
	}
	if i < 0 || len(m.Projects) != 1 || cards[i].Cover["light"] != m.Projects[0].Cover || !strings.HasPrefix(cards[i].Cover["color"], "#") {
		t.Fatalf("the card of the module wears the cover of its tile: %+v %+v", cards, m)
	}
	own := harness.FindItem(t, harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("notes", "settings", "Module", nil)["items"]), "notes")
	if !hasLabel(own.Actions, "Covers") || harness.Verb(t, own.Actions, "pause") == nil {
		t.Fatalf("the settings of a module pause it and open its covers: %+v", own.Actions)
	}
	var files []card
	_ = json.Unmarshal(e.ScreenBlock("", "files", "Modules", nil)["files"], &files)
	if j := slices.IndexFunc(files, func(c card) bool { return c.Title == "notes" }); j < 0 || files[j].Cover["light"] != m.Projects[0].Cover {
		t.Fatalf("the folder of the module wears its cover too: %+v", files)
	}
	foreign := strings.Replace(harness.FilesManifest(), `"commands": [`, `"screens": [{"name": "wall", "title": "Wall", "blocks": [{"type": "list", "source": {"collection": "items"},
    "item": {"title": "name", "cover": "{'light': 'https://example.com/x.png'}"}}]}], "commands": [`, 1)
	e.Project("wall", foreign)
	e.Must("deck.record_upsert", map[string]any{"project": "wall", "collection": "items", "records": harness.Jsonl(map[string]any{"name": "a"})}, nil)
	if wall := e.Screen("wall", "wall", nil)["b0"]; strings.Contains(string(wall["items"]), "example.com") {
		t.Fatalf("a screen of a module names no address of a cover: %s", wall["items"])
	}
	var ps []struct {
		Name  string
		Cover struct{ Theme string }
	}
	e.Must("deck.projects_list", map[string]any{"project": "notes"}, &ps)
	e.Must("deck.project_cover_set", map[string]any{"project": "notes", "theme": ps[0].Cover.Theme, "remove": true}, nil)
	cards = nil
	_ = json.Unmarshal(e.SettingsBlock("Modules", nil)["items"], &cards)
	if i := slices.IndexFunc(cards, func(c card) bool { return c.Title == "notes" }); cards[i].Cover != nil {
		t.Fatalf("a cover taken off is gone from the card: %+v", cards[i])
	}
}

// TestSettingsIsInTheMenuAndItsInterfaceTabIsTheLookOfTheDevice: Settings is in the menu, and its tab Look draws
// the look of the device from deck's read, no block of the client's own.
func TestSettingsIsInTheMenuAndItsInterfaceTabIsTheLookOfTheDevice(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var menu []struct {
		Project string
		Screens []struct{ Name, Title string }
	}
	e.MenuOf(&menu)
	var names []string
	for _, s := range menu[0].Screens {
		names = append(names, s.Name)
	}
	if !strings.Contains(strings.Join(names, " "), "schedule spend files settings") || slices.Contains(names, "look") {
		t.Fatalf("the deck menu is the schedule, spend, files and settings, the look a tab of settings; the cockpit is the link at its head: %v", names)
	}
	check := harness.NewCatalogCheck(t)
	settings := e.View("", "settings", nil)
	check.View(t, settings)
	var look *harness.Block
	for _, tab := range settings.Tabs() {
		for _, b := range tab.Blocks {
			if tab.Key == "Look" && b.Kind == "table" && b.Title == "Look" {
				look = b
			}
		}
	}
	if look == nil {
		t.Fatalf("the tab Look of settings reads the look of the device: %v", check.Comps)
	}
	if drawn := e.Read("", "settings", map[string]any{"tab": "Look", "topic": "settings"}); drawn.Data[look.ID] == nil {
		t.Fatalf("a change of the settings reads the look again: %v", drawn.Paths())
	}
}

// TestSettingsProjectsEnableADraftAtTheRevisionItShows: a draft shows the rights enabling grants; the enable
// button carries the revision the row shows, so a change after it is refused.
func TestSettingsProjectsEnableADraftAtTheRevisionItShows(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	_, tok := e.Token("terminal", "deck.*")
	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "notes", "manifest": harness.DraftManifest}); code != 200 {
		t.Fatalf("project_create: %d %s", code, out)
	}
	items := func() []harness.ListItem {
		return harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Modules", nil)["items"])
	}
	press := func(a map[string]any) { t.Helper(); e.Must(a["command"].(string), a["params"], nil) }
	notes := harness.FindItem(t, items(), "notes")
	own := harness.FindItem(t, harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("notes", "settings", "Module", nil)["items"]), "notes")
	if notes.Meta != "waits for you" || own.Meta != "Waiting for you" || strings.Contains(own.Text, "autonomy") ||
		!strings.Contains(own.Text, "enabling grants: "+strings.Join(e.ProjectRow("notes").Rights, "; ")) {
		t.Fatalf("a draft waits for the owner, its settings show the rights enabling grants: %+v %+v", notes, own)
	}
	enable := func(review map[string]any) map[string]any {
		t.Helper()
		p := review["params"].(map[string]any)
		params, _ := json.Marshal(map[string]string{"project": fmt.Sprint(p["project"]), "revision": fmt.Sprint(p["revision"])})
		return e.Button("", review["screen"].(string), map[string]any{"params": string(params)}, "deck.project_enable", nil)
	}
	stale := enable(harness.Verb(t, notes.Actions, "open"))
	if stale["params"].(map[string]any)["revision"] != float64(e.ManifestRevision("notes")) {
		t.Fatalf("enable on the page of what a draft may do carries the revision the row shows: %+v", stale)
	}

	e.Must("deck.manifest_save", map[string]any{"project": "notes", "old": []string{`"title": "Work"`}, "new": []string{`"title": "Work again"`}}, nil)
	notes = harness.FindItem(t, items(), "notes")
	e.Refused(stale["command"].(string), stale["params"], 409, "look at its rights again")
	press(enable(harness.Verb(t, notes.Actions, "open")))
	notes = harness.FindItem(t, items(), "notes")
	if notes.Meta != "works" || harness.Verb(t, notes.Actions, "open")["screen"] != "settings" {
		t.Fatalf("an enabled project works and opens its settings: %+v", notes)
	}
	e.Must("deck.project_pause", map[string]any{"project": "notes", "paused": true}, nil)
	own = harness.FindItem(t, harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("notes", "settings", "Module", nil)["items"]), "notes")
	if notes = harness.FindItem(t, items(), "notes"); notes.Meta != "paused" || own.Meta != "Paused" || !harness.HasVerb(own.Actions, "resume") {
		t.Fatalf("a paused project says so and its settings resume it: %+v %+v", notes, own)
	}
}

// TestSettingsSecretsAndTokensShowOnlyNames: a secret is set in the settings of its module, its value hidden and never
// shown; deck's settings list none. A new token is shown once, by its form, and the list has its name and commands.
func TestSettingsSecretsAndTokensShowOnlyNames(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	stream := e.Events(t.Context())
	e.Project("mail", harness.PostManifest("https://api.example", ""))
	form := harness.BlockData[harness.FormV](t, e.ScreenForm("mail", "settings", "deck.secret_set")["value"])
	if form.Commands[0].Input.Properties["value"]["writeOnly"] != true {
		t.Fatalf("the value of a secret is a field that hides what is typed: %+v", form.Commands[0].Input.Properties)
	}
	secrets := e.ScreenBlock("mail", "settings", "Secrets", nil)
	got := harness.BlockData[[]harness.ScreenRow](t, secrets["rows"])
	if len(got) != 1 || got[0].Cells[0] != "svc" || !harness.HasVerb(got[0].Actions, "set") {
		t.Fatalf("the settings of a module list the secrets it names, one to set: %s", secrets["rows"])
	}
	e.Secret("mail", "svc", "s3cret-value")
	harness.WaitEvent(t, stream, events.Event{Topic: "secrets"})
	got = harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("mail", "settings", "Secrets", map[string]any{"topic": "secrets"})["rows"])
	if len(got) != 1 || got[0].Cells[1] != "set" || !harness.HasVerb(got[0].Actions, "replace") {
		t.Fatalf("a secret set is replaced, and the table follows the secrets topic: %+v", got)
	}
	if id, _ := e.FindBlock("", "settings", "Secrets"); id != "" {
		t.Fatal("deck's settings list no secrets: each module's are in its own settings")
	}

	var made struct {
		Token      string
		ClaudeCode string `json:"claude_code"`
	}
	e.Must("deck.token_create", map[string]any{"name": "shortcuts", "commands": []string{"deck.owner_notify"}, "modules": []string{"web"}}, &made)
	harness.WaitEvent(t, stream, events.Event{Topic: "devices"})
	all, _ := json.Marshal([]any{e.Screen("", "settings", nil), e.Screen("mail", "settings", nil)})
	if strings.Contains(string(all), "s3cret-value") || strings.Contains(string(all), made.Token) || !strings.Contains(made.ClaudeCode, made.Token) {
		t.Fatalf("no secret value or token is on the screen after it was made: %s", all)
	}
	cards := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Automation tokens", map[string]any{"topic": "devices"})["items"])
	if len(cards) != 1 || cards[0].Title != "shortcuts" || cards[0].Meta != "What it writes is from outside" {
		t.Fatalf("a token shows its name and state: %+v", cards)
	}
	revoke := harness.Verb(t, cards[0].Actions, "revoke")
	if revoke["confirm"] != true {
		t.Fatalf("revoking asks the owner first: %+v", revoke)
	}
	e.Must(revoke["command"].(string), revoke["params"], nil)
	harness.WaitEvent(t, stream, events.Event{Topic: "devices"})
	cards = harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Automation tokens", nil)["items"])
	if cards[0].Meta != "Revoked" || harness.HasVerb(cards[0].Actions, "revoke") {
		t.Fatalf("a revoked token stays in the list without the button: %+v", cards)
	}
	if code, _ := e.As(made.Token).Call("deck.owner_notify", map[string]any{"text": "hi"}); code != 401 {
		t.Fatalf("the revoked token no longer calls: %d", code)
	}
	var journal []map[string]any
	e.Must("deck.calls_list", nil, &journal)
	if len(journal) != 1 || journal[0]["tool"] != "deck.token_revoke" || journal[0]["need"] != "" || journal[0]["actor"] != "owner" {
		t.Fatalf("revoking a token is a call of the owner in the journal, in deck: %+v", journal)
	}
	_, other := e.Token("terminal", "deck.*")
	if code, _ := e.As(other).Call("deck.calls_list", nil); code != 403 {
		t.Fatalf("only the owner reads the journal: %d", code)
	}
}

// TestAdvancedTabFitsTheScreen: on Advanced the version is a short tag with a failed look under its details, folded
// with the disk; on Tokens a token is created only from the head of its cards, with no table of commands or modules.
func TestAdvancedTabFitsTheScreen(t *testing.T) {
	t.Parallel()
	// spec: SCR-031
	e := harness.New(t)
	failure := "deck could not look for an update: dial tcp: lookup releases.example: no such host"
	if err := health.Write(t.Context(), e.App.Store, health.Of{}, health.Update, health.Warning, failure); err != nil {
		t.Fatal(err)
	}
	tab, tokens := map[string]any{"tab": "Advanced"}, map[string]any{"tab": "Tokens"}
	for _, folded := range []string{"deck", "Space on the disk"} {
		if b := e.Read("", "settings", tab).Block(folded); b.Fields["collapsed"] != true {
			t.Fatalf("Advanced is a form of settings, its table %q folded: %+v", folded, b.Fields)
		}
	}
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("", "settings", "deck", tab)["rows"])
	if len(rows) != 1 || rows[0].Cells[1] != "needs a look" || rows[0].Details[1] != failure {
		t.Fatalf("the version's state is a short tag, the failure under its details: %+v", rows)
	}
	if strings.Contains(fmt.Sprint(rows[0].Cells), "could not look") {
		t.Fatalf("no cell of the version binds the error text: %+v", rows[0].Cells)
	}
	d, _ := blockWith(e, "Automation tokens", tokens)
	var head []map[string]any
	_ = json.Unmarshal(d["head"], &head)
	if len(head) != 1 || head[0]["label"] != "Create a token" || fmt.Sprint(head[0]["params"]) != "map[create:token dialog:token tab:Tokens]" {
		t.Fatalf("the head of the block of tokens holds the button that creates one: %s", d["head"])
	}
	// The head of a block is the one button of the dialog of a token, which draws none of its own.
	for _, b := range e.Read("", "settings", tokens).Dialogs() {
		if b.Fields["name"] == "token" && b.Fields["button"] != false {
			t.Fatalf("the dialog of a token puts no second button beside the tab's title: %+v", b.Fields)
		}
	}
	// spec: SCR-031, OPS-018
	e.Tick()
	var parts []struct {
		Part, Title string
		Size        int64
	}
	e.Must("deck.disk_list", nil, &parts)
	var takes int64
	var want []string
	for _, p := range parts {
		if p.Part != "module" {
			want = append(want, p.Title)
		}
		if p.Part != "module" && p.Part != "free" {
			takes += p.Size
		}
	}
	v := e.Read("", "settings", tab)
	var got []string
	for _, r := range harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("", "settings", "Space on the disk", tab)["rows"]) {
		got = append(got, fmt.Sprint(r.Cells[0]))
	}
	if len(want) < 4 || fmt.Sprint(got) != fmt.Sprint(want) || got[len(got)-1] != "Free" {
		t.Fatalf("Advanced shows the space deck takes by part, the room left last: %v, want %v", got, want)
	}
	var total float64
	if err := json.Unmarshal(v.Block("deck takes").Data["value"], &total); err != nil || int64(total) != takes || takes == 0 {
		t.Fatalf("the stat is all deck takes but the room left: %s, want %d", v.Block("deck takes").Data["value"], takes)
	}
	if b := e.Read("", "settings", tokens).Block("Automation tokens"); b.Fields["entity"] != true || b.Fields["columns"] != nil {
		t.Fatalf("the tokens are entity cards, with no table of commands, modules or data: %+v", b.Fields)
	}
}

// TestSettingsModelsAddAndRemoveOnTheScreen: the models tab adds a model with a form and removes an added one after
// the owner says yes; built-in providers have no remove.
func TestSettingsModelsAddAndRemoveOnTheScreen(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		c.ACPBinaries = map[string]string{"goose": filepath.Join(f.Dir, "goose")}
		c.Sandbox.Also.Write = append(c.Sandbox.Also.Write, f.Dir)
	}))

	stream := e.Events(t.Context())
	e.Must("deck.connection_set", map[string]any{"name": "ollama", "api": "openai", "url": "http://127.0.0.1:1/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "ollama", "model": "small", "name": "ollama-small", "agent": "goose"}, nil)
	harness.WaitEvent(t, stream, events.Event{Topic: "health"})
	var added harness.ListItem
	for _, r := range e.AllModels(map[string]any{"topic": "health"}) {
		if r.Title == "ollama-small" {
			added = r
		} else if r.Text == "subscription" && harness.HasVerb(r.Actions, "remove") {
			t.Fatalf("a built-in provider cannot be removed: %+v", r)
		}
	}
	if !harness.HasVerb(added.Actions, "check") || added.Group != "ollama" {
		t.Fatalf("a model in an ACP agent has a self-check and its button, under its connection: %+v", added)
	}
	remove := harness.Verb(t, added.Actions, "remove")
	if remove["confirm"] != true || added.Meta != "agent, with tools" {
		t.Fatalf("an added model in an agent says so and is removed after a yes: %+v", added)
	}
	edit := harness.Verb(t, added.Actions, "edit")["params"].(map[string]any)
	if edit["dialog"] != "model" || edit["model"] != "small" || edit["connection"] != "ollama" || edit["agent"] != "goose" {
		t.Fatalf("edit opens the dialog of the model filled with its values: %+v", edit)
	}
	var fv harness.FormV
	for _, d := range e.Screen("", "settings", map[string]any{"params": `{"connection": "ollama", "model": "small", "kind": "text"}`, "dialog": "model"}) {
		if strings.Contains(string(d["value"]), `"name":"deck.model_set"`) {
			_ = json.Unmarshal(d["value"], &fv)
		}
	}
	if fv.Values["model"] != "small" {
		t.Fatalf("the form of a model takes its values from the address: %+v", fv.Values)
	}
	e.Until("the self-check", func() bool {
		h, err := health.Get(t.Context(), e.App.Store.Q, health.Of{}, "provider:ollama-small")
		return err == nil && h.Status != "checking"
	})
	e.Must(remove["command"].(string), remove["params"], nil)
	harness.WaitEvent(t, stream, events.Event{Topic: "models"})
	for _, r := range e.AllModels(nil) {
		if r.Title == "ollama-small" {
			t.Fatalf("the removed model is gone: %+v", r)
		}
	}
	if _, err := health.Get(t.Context(), e.App.Store.Q, health.Of{}, "provider:ollama-small"); err == nil {
		t.Fatal("the health of a removed model goes with it")
	}
}

// TestSettingsHealthShowsWhatIsRedFirstWithWhy: health lists what is broken now with why, and every check in a table
// of subjects with their state and error, the worst first, narrowed by state.
func TestSettingsHealthShowsWhatIsRedFirstWithWhy(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("web", harness.WebNotes)
	ctx := t.Context()
	for _, h := range [][3]string{{"mcp:web.search", "ok", ""}, {"tool:web.fetch", "error", "the server exited: 1"},
		{"provider:elsewhere", "error", "a provider of another workspace"}} {
		if err := health.Write(ctx, e.App.Store, health.Of{}, h[0], h[1], h[2]); err != nil {
			t.Fatal(err)
		}
	}
	block := e.SettingsBlock("Everything deck checks", nil)
	rows := harness.BlockData[[]harness.ScreenRow](t, block["rows"])
	if len(rows) < 2 || rows[0].Cells[1] != "the server exited: 1" {
		t.Fatalf("what is red comes first with why: %+v", rows)
	}
	for _, r := range rows {
		if r.Cells[0] == "provider:elsewhere" {
			t.Fatalf("health shows only the providers of the workspace: %+v", r)
		}
	}
	if !strings.Contains(string(block["filters"]), `"error"`) {
		t.Fatalf("health narrows by state: %s", block["filters"])
	}
	web := health.Of{Workspace: 1, Project: e.ProjectID("web")}
	if err := health.Write(ctx, e.App.Store, web, "command:web.digest", "error", "no python3"); err != nil {
		t.Fatal(err)
	}
	failing := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Broken now", nil)["items"])
	var why []string
	for _, it := range failing {
		why = append(why, it.Details)
	}
	if len(failing) != 2 || !slices.Contains(why, "the server exited: 1") || !slices.Contains(why, "no python3") {
		t.Fatalf("what is broken now comes apart with why, each once, the rest not: %+v", failing)
	}
	webErrors := func() int64 {
		var menu []struct {
			Project string
			Errors  int64
		}
		e.MenuOf(&menu)
		for _, m := range menu {
			if m.Project == "web" {
				return m.Errors
			}
		}
		return -1
	}
	unread := func() (n int) {
		var rows []struct {
			Subject, Status string
			Seen            bool
		}
		e.Must("deck.health_list", map[string]any{}, &rows)
		for _, r := range rows {
			// The module failing by its checks is no row of its own to read.
			if r.Status == "error" && !r.Seen && !strings.HasPrefix(r.Subject, "checks:") {
				n++
			}
		}
		return n
	}
	if webErrors() != 1 || unread() != 2 {
		t.Fatalf("a failing check counts until it is read: menu %d, unread %d", webErrors(), unread())
	}
	e.Must("deck.health_mark_seen", map[string]any{"subject": "command:web.digest", "project": "web"}, nil)
	if webErrors() != 1 || unread() != 1 {
		t.Fatalf("a read check is read, yet its module's card counts it while it fails: menu %d, unread %d", webErrors(), unread())
	}
	if code, _ := e.Call("deck.health_mark_seen", map[string]any{"subject": "mcp:web.search", "project": "web"}); code == 200 {
		t.Fatal("only a failing check is marked read")
	}
	if err := health.Write(ctx, e.App.Store, web, "command:web.digest", "error", "no python3.12"); err != nil {
		t.Fatal(err)
	}
	if webErrors() != 1 || unread() != 2 {
		t.Fatalf("a read check counts again once its error changes: menu %d, unread %d", webErrors(), unread())
	}
	id, shown := e.FindBlock("", "settings", "Everything deck checks")
	picked := e.Screen("", "settings", harness.Merge(shown, map[string]any{"filter": `{"` + id + `": {"status": "ok"}}`}))[id]
	okRows := harness.BlockData[[]harness.ScreenRow](t, picked["rows"])
	for _, r := range okRows {
		if r.Cells[1] != "ok" {
			t.Fatalf("the filter keeps one state: %+v", r)
		}
	}
	if len(okRows) == 0 {
		t.Fatal("the filter keeps the checks of that state")
	}
	// spec: SCR-029
	if err := health.Write(ctx, e.App.Store, health.Of{}, "screen-shot-computer", "error", health.WithDetails("the browser exited", "line 1 of its log\nline 2 of its log")); err != nil {
		t.Fatal(err)
	}
	shotRows := harness.BlockData[[]harness.ScreenRow](t, e.SettingsBlock("Everything deck checks", nil)["rows"])
	shot := slices.IndexFunc(shotRows, func(r harness.ScreenRow) bool { return r.Cells[0] == "screen-shot-computer" })
	if shot < 0 ||
		shotRows[shot].Cells[1] != "the browser exited" || shotRows[shot].Details[1] != "line 1 of its log\nline 2 of its log" {
		t.Fatalf("a failing check shows its one line, and its log on a press: %+v", shotRows)
	}
}

// TestTheDiskHealthReachesTheOpenScreens: a new disk reading tells the clients, so the Health tab is current.
func TestTheDiskHealthReachesTheOpenScreens(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	stream := e.Events(t.Context())
	e.App.Tick(context.Background(), time.Now().Add(time.Hour))
	harness.WaitEvent(t, stream, events.Event{Topic: "health"})
}

// TestAProjectHasItsOwnSettings: deck adds a settings screen to every project: the project with its buttons, its
// tools, the secrets they use, the tokens that reach it and its health.
func TestAProjectHasItsOwnSettings(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", strings.Replace(harness.NotesManifest, `"url": "https://example.invalid/post",`, `"url": "https://example.invalid/post", "headers": {"Authorization": "Bearer $secret.notes_key"},`, 1))
	e.Project("other", harness.PlainManifest)
	_, _ = e.Token("mine", "notes.collect")
	_, _ = e.Token("theirs", "other.work")
	cells := func(title string) [][]any {
		var out [][]any
		for _, r := range harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("notes", "settings", title, nil)["rows"]) {
			out = append(out, r.Cells)
		}
		return out
	}
	project := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("notes", "settings", "Module", nil)["items"])
	if len(project) != 1 || project[0].Title != "notes" || project[0].Meta == "" || project[0].Meta != strings.ToUpper(project[0].Meta[:1])+project[0].Meta[1:] || !harness.HasVerb(project[0].Actions, "pause") || !harness.HasVerb(project[0].Actions, "delete") {
		t.Fatalf("the settings show the project with its buttons: %+v", project)
	}
	if c := cells("Tools"); len(c) != 1 || c[0][0] != "notes.post" || c[0][1] != "http" {
		t.Fatalf("the tools of the project: %v", c)
	}
	if c := cells("Secrets"); len(c) != 1 || c[0][0] != "notes_key" || c[0][1] != "not set" {
		t.Fatalf("the secrets its tools use, and whether they are set: %v", c)
	}
	if c := cells("Tokens with access"); len(c) != 1 || c[0][0] != "mine" {
		t.Fatalf("only the tokens that reach the project: %v", c)
	}
}

// TestModelCallsSayWhatWasDone: the Model calls table of a module's settings names the work by its command's title;
// the command's name is only under its details.
func TestModelCallsSayWhatWasDone(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		cost := 0.25
		c.Req.OnUsage(provider.Usage{RequestModel: "big", Model: "big", Input: 100, Output: 20, CostUSD: &cost})
		return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
	}))
	cmd := strings.Replace(harness.AgentCommand("check", ""), `"title": "check"`, `"title": "Check the notes"`, 1)
	p := e.Project("quiet", harness.TestManifest([]string{cmd}, nil))
	if got := e.WaitState(e.Run(p, "check"), "done", "error"); got.State != "done" {
		t.Fatalf("the work runs: %+v", got)
	}
	var spend []struct{ Command, Title string }
	e.Must("deck.spend_list", map[string]any{"project": "quiet"}, &spend)
	if len(spend) != 1 || spend[0].Command != "check" || spend[0].Title != "Check the notes" {
		t.Fatalf("spend_list gives the title of a command beside its name: %+v", spend)
	}
	rows := harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("quiet", "settings", "Model calls", nil)["rows"])
	if len(rows) != 1 || rows[0].Cells[0] != "Check the notes" || len(rows[0].Details) == 0 || rows[0].Details[0] != "check" {
		t.Fatalf("a row names what was done, the command under details: %+v", rows)
	}
	for _, c := range rows[0].Cells {
		if c == "check" || c == "quiet.check" {
			t.Fatalf("no column holds a command name: %+v", rows[0].Cells)
		}
	}
}

// TestTheMasterSeesTheNamesOfSecrets: the master lists the names of the secrets of a module, never their values.
func TestTheMasterSeesTheNamesOfSecrets(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("mail", harness.PostManifest("https://api.example", ""))
	e.Secret("mail", "svc", "s3cret-value")
	out, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: registry.Actor{Kind: registry.Master, Workspace: 1}, Command: "deck.secrets_list", Input: []byte(`{"project": "mail"}`)})
	raw, _ := json.Marshal(out)
	if err != nil || !strings.HasPrefix(string(raw), `[{"project":"mail","name":"svc","set":true,"named":true,"changed_at":"`) || strings.Contains(string(raw), "s3cret") {
		t.Fatalf("the master gets the names of the secrets and no value: %s %v", raw, err)
	}
}

// TestTheMasterReadsTheSettingsAndTheNamesOfTokens: the master reads the settings and the tokens by name and
// commands, so the settings screen it opens has no error in them; a token itself never shows.
func TestTheMasterReadsTheSettingsAndTheNamesOfTokens(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var made struct{ Token string }
	e.Must("deck.token_create", map[string]any{"name": "shortcuts", "commands": []string{"deck.owner_notify"}}, &made)
	master := registry.Actor{Kind: registry.Master, Workspace: 1}
	for _, name := range []string{"deck.settings_list", "deck.tokens_list"} {
		out, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: master, Command: name, Input: []byte(`{}`)})
		raw, _ := json.Marshal(out)
		if err != nil || strings.Contains(string(raw), made.Token) {
			t.Fatalf("the master reads %s without a token in it: %s %v", name, raw, err)
		}
	}
	out, err := e.App.Gateway.Call(context.Background(), gateway.Call{Who: master, Command: "deck.screen_get", Input: []byte(`{"screen": "settings"}`)})
	if drawn := fmt.Sprint(out); err != nil || strings.Contains(drawn, "settings_list cannot be called") || strings.Contains(drawn, "tokens_list cannot be called") {
		t.Fatalf("the settings screen of the master reads the settings and the tokens: %v %v", err, drawn)
	}
}

// TestEverySettingIsEditedFromItsOneDefinition: setting_set names each setting of the list, and each has the one
// edit button of the General tab, which sets it by its name.
func TestEverySettingIsEditedFromItsOneDefinition(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var list []struct {
		Name    string
		Options []string
	}
	e.Must("deck.settings_list", nil, &list)
	var set struct {
		Input struct {
			Properties struct{ Name struct{ Enum []string } }
		}
	}
	e.Must("deck.command_describe", map[string]any{"command": "deck.setting_set"}, &set)
	var rows []struct {
		ID      string
		Actions []struct {
			Verb, Command, Input string
			Params               map[string]any
		}
	}
	_ = json.Unmarshal(e.SettingsBlock("Limits", nil)["rows"], &rows)
	limits := len(rows)
	keeping := rows[:0:0]
	_ = json.Unmarshal(e.SettingsBlock("Keeping", nil)["rows"], &keeping)
	if rows = append(rows, keeping...); len(rows) != len(list)-2 || len(keeping) == 0 || limits == 0 {
		t.Fatalf("Limits and Keeping list every setting but the language and the text of pushes: %+v", rows)
	}
	var push []struct {
		ID      string
		Cells   []any
		Actions []struct {
			Verb, Command, Input string
			Params               map[string]any
		}
	}
	_ = json.Unmarshal(e.SettingsBlock("Text of pushes", nil)["rows"], &push)
	if len(push) != 1 || push[0].ID != "push_text" || len(push[0].Actions) != 1 || push[0].Actions[0].Params["value"] != "hidden" {
		t.Fatalf("the text of pushes has its own table with the button that hides it: %+v", push)
	}
	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	chosen := map[string]string{}
	for _, s := range list {
		if !slices.Contains(set.Input.Properties.Name.Enum, s.Name) {
			t.Fatalf("setting_set names %s: %+v", s.Name, set)
		}
		if s.Name == "language" {
			continue
		}
		if s.Name == "push_text" {
			if !slices.Contains(s.Options, "hidden") {
				t.Fatalf("push_text offers its values to pick: %+v", s.Options)
			}
			e.Must(push[0].Actions[0].Command, push[0].Actions[0].Params, nil)
			continue
		}
		r := rows[slices.IndexFunc(rows, func(r struct {
			ID      string
			Actions []struct {
				Verb, Command, Input string
				Params               map[string]any
			}
		}) bool {
			return r.ID == s.Name
		})]
		if len(r.Actions) != 1 || r.Actions[0].Verb != "edit" {
			t.Fatalf("%s has the edit button: %+v", s.Name, r)
		}
		value := "2"
		switch s.Name {
		case "time_zone":
			value = "UTC"
		case "module_library":
			value = "https://library.example/index.json"
		}
		if strings.HasPrefix(s.Name, "keep_") {
			value = s.Options[0]
			chosen[s.Name] = value
		}
		if s.Name != "module_library" && !slices.Contains(s.Options, value) {
			t.Fatalf("%s offers its values to pick: %+v", s.Name, s.Options)
		}
		in := map[string]any{r.Actions[0].Input: value}
		for k, v := range r.Actions[0].Params {
			in[k] = v
		}
		e.Must(r.Actions[0].Command, in, nil)
	}
	var after []struct {
		Name  string
		Value any
	}
	e.Must("deck.settings_list", nil, &after)
	for _, s := range after {
		if v, ok := chosen[s.Name]; ok && fmt.Sprint(s.Value) == v {
			continue
		}
		if fmt.Sprint(s.Value) != "2" && fmt.Sprint(s.Value) != "open" && fmt.Sprint(s.Value) != "ru" && fmt.Sprint(s.Value) != "hidden" && fmt.Sprint(s.Value) != "UTC" && fmt.Sprint(s.Value) != "https://library.example/index.json" {
			t.Fatalf("the button set %s: %+v", s.Name, after)
		}
	}
	e.Refused("deck.setting_set", map[string]any{"name": "agent_limit", "value": "50"}, 422, "1 to 20")
	e.Refused("deck.setting_set", map[string]any{"name": "nothing", "value": "1"}, 422, "")
}

// TestTheNamesOfSettingsFollowTheLanguageOfTheScreen: the names of settings come in the language the screen asks for,
// the device's own under auto, whatever the language setting says.
func TestTheNamesOfSettingsFollowTheLanguageOfTheScreen(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	title := func(in map[string]any) string {
		var rows []struct{ Name, Title string }
		e.Must("deck.settings_list", in, &rows)
		for _, r := range rows {
			if r.Name == "agent_limit" {
				return r.Title
			}
		}
		return ""
	}
	if got := title(nil); !strings.HasPrefix(got, "Agent processes") {
		t.Fatalf("without a language the names are in English: %q", got)
	}
	if got := title(map[string]any{"lang": "ru"}); !strings.HasPrefix(got, "Сколько агентских процессов") {
		t.Fatalf("the names follow the language asked for: %q", got)
	}
	if drawn := e.Read("", "settings", map[string]any{"lang": "ru", "tab": "Advanced"}); !drawn.Shows("Сколько агентских процессов") {
		t.Fatalf("the settings screen in Russian shows the names in Russian: %+v", drawn.Data)
	}
}

// TestASecretDeleteStaysInTheFolderOfSecrets: a name that would leave the folder of the secrets of the module is
// refused, and the files there and above stay.
func TestASecretDeleteStaysInTheFolderOfSecrets(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("mail", harness.PostManifest("https://api.example", ""))
	e.Secret("mail", "svc", "k")
	dir := filepath.Join(deckhome.Layout(e.App.Cfg.Home).Secrets(1), "mail")
	above := filepath.Join(filepath.Dir(dir), "x")
	if err := os.WriteFile(above, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"..", "...", "../x", "../mail/svc", "a/b", ""} {
		e.Refused("deck.secret_delete", map[string]any{"project": "mail", "name": name}, 422, "")
	}
	for _, f := range []string{above, filepath.Join(dir, "svc")} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("the file stays: %v", err)
		}
	}
}

// TestHealthShowsTheModelOfAFailingScheduleAndTheWorkOfAModel: a failing check of a schedule shows the model its
// command runs on with the models it could, and the button that runs it now; a model says the work it does or backs.
func TestHealthShowsTheModelOfAFailingScheduleAndTheWorkOfAModel(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("daily", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	if err := health.Write(t.Context(), e.App.Store, health.Of{Workspace: 1, Project: e.ProjectID("daily")}, "trigger:daily.work", "error", "did not start"); err != nil {
		t.Fatal(err)
	}
	var feed []struct{ Check, Model string }
	e.Must("deck.feed_list", map[string]any{"kind": "failure"}, &feed)
	if !slices.Contains(feed, struct{ Check, Model string }{"trigger:daily.work", "fake"}) {
		t.Fatalf("a failing schedule says the model it runs on: %+v", feed)
	}
	items := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Broken now", nil)["items"])
	i := slices.IndexFunc(items, func(it harness.ListItem) bool { return it.Title == "The schedule of work did not start" })
	button := func(command string) map[string]any {
		if i >= 0 {
			for _, a := range items[i].Actions {
				if a["command"] == command {
					return a
				}
			}
		}
		t.Fatalf("a failing schedule has a button of %s: %+v", command, items)
		return nil
	}
	button("deck.trigger_run")
	pick := button("deck.assignment_set")
	if pick["input"] != "model" || !strings.Contains(fmt.Sprint(pick["options"]), "quiet") {
		t.Fatalf("a failing schedule changes its model among those it could run on: %+v", pick)
	}
	params := pick["params"].(map[string]any)
	params["model"] = "quiet"
	e.Must("deck.assignment_set", params, nil)
	for _, name := range []string{"quiet", "fake"} {
		if err := health.Write(t.Context(), e.App.Store, health.Of{Workspace: 1}, health.Provider(name), "ok", ""); err != nil {
			t.Fatal(err)
		}
	}
	type row struct {
		Subject, Model    string
		Places, Fallbacks []string
		Kind              string
	}
	var hs []row
	e.Must("deck.health_list", nil, &hs)
	fallback := false
	for _, h := range hs {
		if h.Subject == "provider:fake" {
			fallback = slices.Contains(h.Fallbacks, "daily.work") && !slices.Contains(h.Places, "daily.work")
		}
		if h.Subject == "trigger:daily.work" && (h.Model != "quiet" || h.Kind != "trigger") {
			t.Fatalf("the picked model is the one the schedule runs on next: %+v", h)
		}
		if h.Subject == "provider:quiet" && !slices.Contains(h.Places, "daily.work") {
			t.Fatalf("a model says the work it does: %+v", h)
		}
	}
	if !slices.ContainsFunc(hs, func(h row) bool {
		return h.Subject == "provider:quiet" && slices.Contains(h.Places, "daily.work")
	}) || !fallback {
		t.Fatalf("the model the pick moved after it says the work it stands in as a fallback: %+v", hs)
	}
}

// TestLookIsATabOfSettings: Look is the tab of Settings that holds the look, the themes and their buttons, before
// Advanced; no screen look is left, and the menu names none.
func TestLookIsATabOfSettings(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	settings := e.Read("", "settings", map[string]any{"tab": "Look"})
	var keys []string
	var look *harness.Tab
	for _, tab := range settings.Tabs() {
		keys = append(keys, tab.Key)
		if tab.Key == "Look" {
			look = tab
		}
	}
	if look == nil {
		t.Fatalf("Settings has the tab Look: %v", keys)
	}
	var kinds []string
	for _, b := range look.Blocks {
		kinds = append(kinds, b.Kind)
	}
	if slices.Index(keys, "Look")+1 != slices.Index(keys, "Advanced") || strings.Join(kinds, " ") != "table form actions actions dialog" {
		t.Fatalf("Settings has the tab Look before Advanced, of the look, its corners, its pictures and the themes: %v %v", keys, kinds)
	}
	e.Button("", "settings", map[string]any{"tab": "Look"}, "deck.setting_set", map[string]any{"name": "language"})
	e.Refused("deck.screen_get", map[string]any{"screen": "look"}, 404, `no screen "look"`)
	var m struct {
		System []struct {
			Key   string
			Links []struct{ Name string }
		}
	}
	e.Must("deck.menu_get", nil, &m)
	var names []string
	for _, g := range m.System {
		for _, l := range g.Links {
			names = append(names, l.Name)
		}
	}
	if slices.Contains(names, "look") || !slices.Contains(names, "settings") {
		t.Fatalf("the menu names Settings and no Look: %v", names)
	}
}

// TestTheSettingsOfAModuleAreCardsThatChangeItsModelFoldersAndOpenItsFiles: a card for each work with its model, a
// folder changed in place, a script command names its file; an empty block below another stays out of sight.
func TestTheSettingsOfAModuleAreCardsThatChangeItsModelFoldersAndOpenItsFiles(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("tools", harness.ScriptManifest("collect", "", ""))
	e.SaveScript("tools", "scripts/main.py", "print('{}')\n")
	var cmds []struct {
		Name     string
		Document int64
	}
	e.Must("deck.commands_list", map[string]any{"project": "tools", "fields": []string{"name", "document"}}, &cmds)
	docs := map[string]int64{}
	for _, c := range cmds {
		docs[c.Name] = c.Document
	}
	if docs["tools.collect"] == 0 || docs["tools.publish"] != 0 {
		t.Fatalf("a script command names the file of its script, an agent with its prompt inline none: %v", docs)
	}
	work := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("tools", "settings", "Models", nil)["items"])
	publish := harness.FindItem(t, work, "Publish")
	if !harness.HasVerb(publish.Actions, "model") || publish.Logo == "" {
		t.Fatalf("the work of a module is a card with its model's mark and the model to change: %+v", publish)
	}

	e.Must("deck.folder_add", map[string]any{"project": "tools", "path": harness.RepoFolder(t), "name": "repo"}, nil)
	moved := t.TempDir()
	e.Must("deck.folder_add", map[string]any{"project": "tools", "path": moved, "name": "repo", "replace": true}, nil)
	var folders []struct{ Name, Path string }
	e.Must("deck.folders_list", map[string]any{"project": "tools"}, &folders)
	if real, _ := filepath.EvalSymlinks(moved); len(folders) != 1 || folders[0].Path != real {
		t.Fatalf("a folder changes its path in place: %+v", folders)
	}
	e.Refused("deck.folder_add", map[string]any{"project": "tools", "path": moved, "name": "nope", "replace": true}, 404, "no folder nope")
	edit := e.Button("tools", "settings", map[string]any{"tab": "Access"}, "", map[string]any{"dialog": "edit-folder"})
	params, _ := json.Marshal(edit["params"])
	form := ""
	for _, d := range e.Screen("tools", "settings", map[string]any{"tab": "Access", "dialog": "edit-folder", "params": string(params)}) {
		if strings.Contains(string(d["value"]), `"name":"deck.folder_add"`) && strings.Contains(string(d["value"]), `"replace"`) {
			form = string(d["value"])
		}
	}
	if !strings.Contains(form, `"name":"repo"`) || !strings.Contains(form, `"path":"`+filepath.ToSlash(folders[0].Path)+`"`) || !strings.Contains(form, `"replace":true`) {
		t.Fatalf("the edit of a folder opens its form on its name and path, to change it in place: %s %s", params, form)
	}
	items := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("tools", "settings", "Folders", nil)["items"])
	if len(items) != 1 || !harness.HasVerb(items[0].Actions, "edit") {
		t.Fatalf("a folder is a card with its edit: %+v", items)
	}

	if quiet := string(e.ScreenBlock("", "spend", "By module", nil)["quiet"]); quiet != "true" {
		t.Fatalf("an empty block below another stays out of sight: %s", quiet)
	}
	if quiet := string(e.SettingsBlock("Waiting for you", nil)["quiet"]); quiet == "true" {
		t.Fatalf("the first block of a tab says why it is empty: %s", quiet)
	}
}

// TestRightsTabIsCardsByCategory: a card a right with its count opens the rights by module, a module's trust and the
// master's rights with no revoke; one press revokes those unused 14 days. spec: GATE-019, DGATE-012, SCR-034
func TestRightsTabIsCardsByCategory(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`))
	e.Clock.Add(15 * 24 * time.Hour)
	fresh := e.Project("fresh", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["c.example"], "why": "reads the weather"}`))
	// The mark a run that wrote a page into the module's data leaves; the runs tests make it by a real run.
	if err := e.App.Store.Tx(t.Context(), func(ctx context.Context, q *db.Queries) error {
		return q.MarkProjectUntrusted(ctx, db.MarkProjectUntrustedParams{Untrusted: "a page it read", ID: fresh})
	}); err != nil {
		t.Fatal(err)
	}
	answer := func(project string) string {
		var rows []struct{ Right, Answer string }
		e.Must("deck.rights_list", map[string]any{"project": project}, &rows)
		for _, r := range rows {
			if r.Right == "network" {
				return r.Answer
			}
		}
		return "none"
	}
	if answer("reach") != "always" || answer("fresh") != "always" {
		t.Fatalf("both modules start with their network given: %s, %s", answer("reach"), answer("fresh"))
	}
	block := func(title string, extra map[string]any) (map[string]json.RawMessage, string) {
		t.Helper()
		return blockWith(e, title, extra)
	}
	numbered := regexp.MustCompile(`#\d`)
	tab := map[string]any{"tab": "Rights"}
	d, raw := block("Rights by group", tab)
	var titles []string
	for _, it := range harness.BlockData[[]harness.ListItem](t, d["items"]) {
		titles = append(titles, it.Title)
		if it.Title == "Network" && it.Text != "given: 3 · unused 14 days or more: 2" {
			t.Fatalf("the network card counts the hosts given to both modules and those unused: %+v", it)
		}
	}
	if !slices.Equal(titles, []string{"Network", "Subscription login", "Your data", "Files and folders", "Money", "Sending in your name", "Other modules"}) {
		t.Fatalf("a card a right of the catalog: %v", titles)
	}
	if numbered.MatchString(raw) {
		t.Fatalf("the Rights tab shows no process number: %s", raw)
	}

	network := map[string]any{"tab": "Rights", "dialog": "right", "params": `{"right": "network"}`}
	d, raw = block("By module", network)
	items := harness.BlockData[[]harness.ListItem](t, d["items"])
	revokes := map[string]bool{}
	for _, it := range items {
		for _, a := range it.Actions {
			params, _ := a["params"].(map[string]any)
			if a["command"] == "deck.right_set" && params["answer"] == "revoke" {
				revokes[it.Group] = true
			}
		}
	}
	if len(items) != 2 || !revokes["reach"] || !revokes["fresh"] || items[0].Group == items[1].Group {
		t.Fatalf("the network card's dialog holds the rights grouped by module, each with its revoke: %+v", items)
	}
	if numbered.MatchString(raw) {
		t.Fatalf("the dialog of a card shows no process number: %s", raw)
	}
	d, _ = block("deck's own", network)
	master := harness.BlockData[[]harness.ListItem](t, d["items"])
	if len(master) == 0 {
		t.Fatalf("the master's rights stand in the network card: %+v", master)
	}
	pages := 0
	for _, it := range master {
		for _, a := range it.Actions {
			params, _ := a["params"].(map[string]any)
			if a["command"] != "deck.right_set" || params["marked"] != "yes" || params["answer"] != "always" {
				t.Fatalf("deck gives the master its rights, so they have no revoke: %+v", it)
			}
			pages++
		}
	}
	if pages != 1 {
		t.Fatalf("the master's network row lets it read pages after text from outside by its right: %+v", master)
	}
	d, _ = block("By module", map[string]any{"tab": "Rights", "dialog": "right", "params": `{"right": "data"}`})
	var trust []harness.ListItem
	for _, it := range harness.BlockData[[]harness.ListItem](t, d["items"]) {
		if slices.ContainsFunc(it.Actions, func(a map[string]any) bool { return a["command"] == "deck.project_trust" }) {
			trust = append(trust, it)
		}
	}
	if len(trust) != 1 {
		t.Fatalf("trusting a module's data is its act on its data row in the data card: %+v", trust)
	}

	d, _ = block("Revoke?", tab)
	var opens []map[string]any
	_ = json.Unmarshal(d["actions"], &opens)
	if string(d["value"]) != "1" || len(opens) != 1 || opens[0]["params"].(map[string]any)["dialog"] != "unused" {
		t.Fatalf("one card Revoke? counts the right unused for 15 days and opens them: %s %s", d["value"], d["actions"])
	}
	d, _ = block("Unused rights", map[string]any{"tab": "Rights", "dialog": "unused"})
	stale := harness.BlockData[[]harness.ListItem](t, d["items"])
	if len(stale) != 1 || stale[0].Group != "reach" {
		t.Fatalf("the card Revoke? gathers the right unused for 15 days, not the fresh one: %+v", stale)
	}
	var head []map[string]any
	_ = json.Unmarshal(d["head"], &head)
	if len(head) != 1 || head[0]["command"] != "deck.right_revoke" || head[0]["confirm"] != true || head[0]["parts"] != "deck.right_unused_list" {
		t.Fatalf("the dialog Revoke? has one button revoking them all, which lists what it takes before the yes: %s", d["head"])
	}
	// spec: GATE-019. The tab itself revokes them all by one press and the yes, with no dialog opened.
	d, _ = block("Rights by group", tab)
	head = nil
	_ = json.Unmarshal(d["head"], &head)
	if len(head) != 1 || head[0]["command"] != "deck.right_revoke" || head[0]["confirm"] != true || head[0]["parts"] != "deck.right_unused_list" {
		t.Fatalf("the tab Rights has one button revoking the unused, which lists what it takes before the yes: %s", d["head"])
	}
	if code, out := e.Press(head[0]); code != 200 || !strings.Contains(string(out), "Rights revoked: 2") {
		t.Fatalf("one press revokes and says what it did: %d %s", code, out)
	}
	if answer("reach") != "" || answer("fresh") != "always" {
		t.Fatalf("one press revoked the unused right and kept the fresh one: %s, %s", answer("reach"), answer("fresh"))
	}
	if d, _ = block("Rights by group", tab); string(d["head"]) != "" && string(d["head"]) != "null" && string(d["head"]) != "[]" {
		t.Fatalf("with no unused right the tab offers no revoke: %s", d["head"])
	}
	if d, _ = block("Revoke?", tab); string(d["value"]) != "" && string(d["value"]) != "null" {
		t.Fatalf("with no unused right the card Revoke? counts none: %s", d["value"])
	}
}

// blockWith is the data of the block of deck's settings titled so, read with extra as the client opens it, and the
// whole read; a block that shows by a param of the screen is found only so.
func blockWith(e *harness.Env, title string, extra map[string]any) (map[string]json.RawMessage, string) {
	e.T.Helper()
	v := e.Read("", "settings", extra)
	if b := v.Find(title); b != nil {
		raw, _ := json.Marshal(v)
		return b.Data, string(raw)
	}
	e.T.Fatalf("settings %v has no block %q", extra, title)
	return nil, ""
}

// TestRightsByModuleOpenTheWindowOfAModule: beside the groups a card a module counts its rights; a press opens the
// window of that module's rights, each opening its Details. spec: GATE-019, DGATE-012, GATE-042
func TestRightsByModuleOpenTheWindowOfAModule(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	e.Project("reach", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["a.example", "b.example"], "why": "reads the news"}`))
	e.Clock.Add(15 * 24 * time.Hour)
	e.Project("fresh", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["c.example"], "why": "reads the weather"}`))

	cards := e.Read("", "settings", map[string]any{"tab": "Rights"}).Block("Rights by module")
	if cards.Fields["cards"] != true {
		t.Fatalf("the modules stand as cards beside the groups: %+v", cards.Fields)
	}
	opens, texts := map[string]map[string]any{}, map[string]string{}
	for _, it := range cards.Items() {
		params, _ := harness.Verb(t, it.Actions, "open")["params"].(map[string]any)
		module := fmt.Sprint(params["module"])
		opens[module], texts[module] = params, it.Text
	}
	if len(opens) != 2 || opens["reach"]["dialog"] != "module-rights" || texts["reach"] != "given: 2 · unused 14 days or more: 2" ||
		texts["fresh"] != "given: 1" {
		t.Fatalf("a card a module counts what it holds and opens its window: %+v %+v", opens, texts)
	}

	raw, _ := json.Marshal(map[string]any{"module": "reach"})
	w := e.Read("", "settings", map[string]any{"tab": "Rights", "dialog": "module-rights", "params": string(raw)})
	for _, d := range w.Dialogs() {
		if name := d.Fields["name"]; (name == "right" || name == "module-rights") && d.Fields["button"] != false {
			t.Fatalf("a window of rights opens by its card, with no button of its own: %+v", d.Fields)
		}
	}
	rights := w.Block("Rights")
	items := rights.Items()
	if len(items) == 0 {
		t.Fatalf("the window lists the module's rights: %+v", rights.Data)
	}
	var details map[string]any
	for _, it := range items {
		if it.Group != "Network" {
			t.Fatalf("the window groups the module's rights by right: %+v", it)
		}
		for _, a := range it.Actions {
			if a["label"] == "Details" {
				if a["screen"] != "settings" || a["project"] != "reach" {
					t.Fatalf("Details open the module's own dialog: %+v", a)
				}
				details, _ = a["params"].(map[string]any)
			}
		}
	}
	if details["dialog"] != "right_details" || details["right"] != "network" || details["subject"] == nil {
		t.Fatalf("each right of the window opens its Details by right and subject: %+v", details)
	}
	raw, _ = json.Marshal(details)
	said, _ := json.Marshal(e.View("reach", "settings", map[string]any{"tab": "Rights", "dialog": "right_details", "params": string(raw)}).Block("Details of a right").Items())
	if !strings.Contains(string(said), "a.example") || strings.Contains(string(said), "c.example") {
		t.Fatalf("the Details are those of the module's right: %s", said)
	}

	var head []map[string]any
	_ = json.Unmarshal(rights.Data["head"], &head)
	var revoke map[string]any
	for _, a := range head {
		if a["label"] == "Revoke the unused" {
			revoke = a
		}
	}
	params, _ := revoke["params"].(map[string]any)
	if revoke["confirm"] != true || revoke["parts"] != "deck.right_unused_list" || params["project"] != "reach" {
		t.Fatalf("the window revokes what the module left unused after a yes that lists it: %+v", head)
	}
	var parts []map[string]any
	e.Must("deck.right_unused_list", params, &parts)
	if len(parts) == 0 {
		t.Fatalf("the yes lists what the revoke takes: %+v", parts)
	}
	if code, out := e.Press(revoke); code != 200 || !strings.Contains(string(out), "Rights revoked: 2, of modules: 1") {
		t.Fatalf("the revoke says what it did: %d %s", code, out)
	}
}

// TestTheMemoryOfModulesPicksAModuleAndAFailingWorkOpensItsFailures: the node of the modules' memory opens a pick of a
// module that leads to its memory, and a failing work's node opens its failed runs. spec: MST-022, DMST-019
func TestTheMemoryOfModulesPicksAModuleAndAFailingWorkOpensItsFailures(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(context.Context, *harness.Call) provider.Result {
		return provider.Fail(fault.TaskFailed, "the model is down")
	}))
	e.Project("shop", harness.FilesManifest())
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/site-slow.md", "kind": "memory",
		"text": harness.Fact("site-slow", "project", "The site answers slowly")}, nil)
	var r struct{ Process int64 }
	e.Must("master.sleep", map[string]any{}, &r)
	e.WaitState(r.Process, "error")

	tab := map[string]any{"tab": "Memory"}
	var nodes []diagramNode
	if err := json.Unmarshal(e.SettingsBlock("What feeds what", tab)["items"], &nodes); err != nil {
		t.Fatal(err)
	}
	opens := map[string]map[string]any{}
	for _, n := range nodes {
		for _, a := range n.Actions {
			if a["role"] == "opens" {
				opens[fmt.Sprint(n.ID)] = a
			}
		}
	}
	if p, _ := opens["projects"]["params"].(map[string]any); opens["projects"]["screen"] != "settings" || p["dialog"] != "modules-memory" {
		t.Fatalf("the memory of modules opens a pick of a module, not a folder: %+v", opens["projects"])
	}
	if p, _ := opens["sleep"]["params"].(map[string]any); opens["sleep"]["screen"] != "schedule" || p["tab"] != "Runs" || p["command"] != "sleep" || p["state"] != "error" {
		t.Fatalf("a failing work opens its failed runs: %+v", opens["sleep"])
	}

	v := e.Read("", "settings", map[string]any{"tab": "Memory", "dialog": "modules-memory"})
	for _, d := range v.Dialogs() {
		if d.Fields["name"] == "modules-memory" && d.Fields["button"] != false {
			t.Fatalf("the pick of a module opens by its node, with no button of its own: %+v", d.Fields)
		}
	}
	pick := v.Block("Pick a module")
	items := pick.Items()
	if pick.Fields["cards"] != true || len(items) != 1 || items[0].Text != "1 facts, 0 lessons" {
		t.Fatalf("the pick is a card a module with what it remembers, the owner's memory apart: %+v", items)
	}
	open := harness.Verb(t, items[0].Actions, "open")
	if p, _ := open["params"].(map[string]any); open["screen"] != "settings" || open["project"] != "shop" || p["tab"] != "Memory" {
		t.Fatalf("a module's card opens its memory: %+v", open)
	}
	facts, _ := json.Marshal(e.Read("shop", "settings", map[string]any{"tab": "Memory"}).Block("Memory").Items())
	if !strings.Contains(string(facts), "site-slow") {
		t.Fatalf("the module's memory lists its fact: %s", facts)
	}
}
