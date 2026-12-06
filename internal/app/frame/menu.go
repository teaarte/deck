package frame

import (
	"context"
	"encoding/json"
	"slices"

	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type menuEntry struct {
	Project string                `json:"project,omitempty"`
	Title   string                `json:"title"`
	Icon    string                `json:"icon,omitempty"`
	Screens []manifest.ScreenLink `json:"screens"`
	// Open is the one screen of a project that has one: its header opens it.
	Open *manifest.ScreenLink `json:"open,omitempty"`
	// Extra are the screens deck adds to every project, shown apart from the project's own.
	Extra []manifest.ScreenLink `json:"extra,omitempty"`
	// Running, Asks and Errors are the project's open processes, what waits for the owner and its failing checks
	// not read, counted as the cockpit counts them.
	Running int64 `json:"running,omitempty"`
	Asks    int64 `json:"asks,omitempty"`
	Errors  int64 `json:"errors,omitempty"`
	// Cover is where the client reads the light copy of the picture of the project's card in the theme in use, for
	// the light scheme and the dark, none without one; the colors are their main ones, shown while they load.
	Cover          string `json:"cover,omitempty"`
	CoverDark      string `json:"cover_dark,omitempty"`
	CoverColor     string `json:"cover_color,omitempty"`
	CoverDarkColor string `json:"cover_dark_color,omitempty"`
	// Widgets are the least sizes of the views of the card of the project, such as 2x1.
	Widgets []string `json:"widgets,omitempty"`
	// Doing is the title of the command the newest open process of the project runs; Next the next run of its
	// schedule.
	Doing string   `json:"doing,omitempty"`
	Next  *nextRun `json:"next,omitempty"`
	// Draw is the button that asks the master in the chat for a view of the card for a size, the size given in the
	// screen of the message.
	Draw *manifest.Press `json:"draw,omitempty"`
	// Draft says the project waits to be enabled: its card opens the card of what enabling it means.
	Draft bool `json:"draft,omitempty"`
	// Waits is the node, off now, that alone has what the module needs: its card is dimmed as waiting for it.
	Waits string `json:"waits,omitempty"`
}

// nextRun is the command a trigger of the schedule runs next, by its title, and when.
type nextRun struct {
	Title string `json:"title"`
	At    string `json:"at"`
}

// menuGroup is a group of links at the foot of the menu: work (deck's screens), master (the master's) and settings.
type menuGroup struct {
	Key   string     `json:"key"`
	Title string     `json:"title,omitempty"`
	Links []menuLink `json:"links"`
}

type menuLink struct {
	Project string `json:"project,omitempty"`
	manifest.ScreenLink
}

// menuOut is the navigation of the client: the pulse, deck's screens, the projects of the side list but those paused,
// the master, the foot and the language the workspace picked.
type menuOut struct {
	Pulse    pulse       `json:"pulse"`
	Language string      `json:"language"`
	Deck     menuEntry   `json:"deck"`
	Projects []menuEntry `json:"projects"`
	Master   *menuEntry  `json:"master,omitempty"`
	System   []menuGroup `json:"system"`
}

type menuGetIn struct {
	Lang string `opt:"" desc:"Language of the titles, such as ru; as written without one"`
}

func (s *Service) menu(ctx context.Context, act registry.Actor, in menuGetIn) (menuOut, error) {
	out := menuOut{Deck: menuEntry{Title: "deck"}, Projects: []menuEntry{}, System: []menuGroup{},
		Language: settings.Language(ctx, s.St.Q, act.Workspace)}
	deckWords := words.In(registry.Lang(ctx))
	for _, name := range s.Deck.Menu {
		sc := s.Deck.Screen(name)
		out.Deck.Screens = append(out.Deck.Screens, manifest.ScreenLink{Name: name, Title: manifest.Tr(deckWords, sc.Title), Icon: sc.Icon})
	}
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	att, err := s.attention(ctx, act)
	if err != nil {
		return out, err
	}
	out.Pulse = s.pulse(att, registry.Lang(ctx))
	asks, running, failing := att.of(stateAsk), att.running(), map[string]int64{}
	for _, f := range att.failing(true) {
		failing[f.Project]++
	}
	if out.Pulse.State == "calm" && !slices.ContainsFunc(ps, func(p db.Project) bool { return p.Builtin == 0 }) {
		out.Pulse.Line = manifest.Tr(deckWords, "Tell Deki what to do: say a task in the chat and Deki builds a module for it, or start with a module below.")
	}
	order := s.order(ctx, s.St.Q, act.Workspace)
	slices.SortStableFunc(ps, func(x, y db.Project) int { return rank(order, x.ID) - rank(order, y.ID) })
	ms, _ := docs.All(ctx, s.St.Q, ps)
	pics, _ := s.St.Q.ListWorkspacePictures(ctx, db.ListWorkspacePicturesParams{WorkspaceID: act.Workspace, Slot: files.CoverSlot})
	open, _ := s.St.Q.ListOpenProcesses(ctx, db.ListOpenProcessesParams{WorkspaceID: act.Workspace})
	triggers, _ := s.St.Q.ListWorkspaceTriggers(ctx, db.ListWorkspaceTriggersParams{WorkspaceID: act.Workspace})
	theme := s.Theme(ctx, act.Workspace)
	widget := s.widgetModels(ctx, act.Workspace)
	// draw are the params of the message that asks the master for a view of the card of a module.
	draw := func(project int64) map[string]any {
		out := map[string]any{"text": manifest.Tr(deckWords, "Make a view of the card of this module for its size on the tiles.")}
		if m := widget(project); m != "" {
			out["model"] = m
		}
		return out
	}
	for _, p := range ps {
		m := ms[p.ID]
		if m == nil {
			continue
		}
		ws := manifest.Words(words.In(registry.Lang(ctx)), m, registry.Lang(ctx))
		e := menuEntry{Project: p.Name, Running: running[p.Name], Asks: asks[p.Name], Errors: failing[p.Name], Draft: p.Status == "draft",
			Draw: &manifest.Press{Label: manifest.Tr(deckWords, "Deki prepares a view for this size"), Icon: "sparkles",
				Command: registry.Deck("chat_send"), Params: draw(p.ID), Chat: true}}
		if c := files.CoverOf(pics, p.ID, theme); c != nil {
			e.Cover, e.CoverColor, e.CoverDark, e.CoverDarkColor = c.Light, c.Color, c.Dark, c.DarkColor
		}
		e.Doing, e.Next = doing(p, m, ws, open, triggers)
		for _, w := range m.Widgets {
			e.Widgets = append(e.Widgets, w.Min)
		}
		e.Title, e.Icon, e.Screens = manifest.Nav(p.Name, m, ws)
		for _, sc := range s.Deck.Project {
			if sc.Record == "" && m.Screen(sc.Name) == nil {
				e.Extra = append(e.Extra, manifest.ScreenLink{Name: sc.Name, Title: manifest.Tr(ws, sc.Title), Icon: sc.Icon})
			}
		}
		if p.Builtin == 1 {
			out.Master = &e
			continue
		}
		if p.Paused != 0 {
			continue
		}
		// A module whose need no node has gets no card; Settings → Modules says what it lacks. spec: SCR-026, OPS-015
		missing, waits := s.Need(ctx, p, m)
		if len(missing) > 0 {
			continue
		}
		e.Waits = waits
		if len(e.Screens) == 1 {
			e.Open = &e.Screens[0]
		}
		out.Projects = append(out.Projects, e)
	}
	out.System = s.foot(out, registry.Lang(ctx))
	return out, nil
}

// doing is the title of the command the newest open process of a project runs, and the next run of its schedule.
func doing(p db.Project, m *manifest.Manifest, ws map[string]string, open []db.Process, triggers []db.Trigger) (string, *nextRun) {
	title := func(command string) string {
		if c := m.Command(command); c != nil && c.Title != "" {
			return manifest.Tr(ws, c.Title)
		}
		return command
	}
	var now string
	if i := slices.IndexFunc(open, func(x db.Process) bool { return x.ProjectID == p.ID && x.ParentID.Int64 == 0 }); i >= 0 {
		now = title(open[i].Command)
	}
	var next *nextRun
	for _, t := range triggers {
		if t.ProjectID == p.ID && t.Paused == 0 && t.NextRunAt.Valid && (next == nil || t.NextRunAt.String < next.At) {
			next = &nextRun{Title: title(t.Command), At: t.NextRunAt.String}
		}
	}
	return now, next
}

// rank is the place of a project in the order; one not in it goes after all that are.
func rank(order []int64, id int64) int {
	if i := slices.Index(order, id); i >= 0 {
		return i
	}
	return len(order)
}

// foot are the groups at the foot of the menu: deck's work, the master's screens but its documents, which are a
// folder of Files, and deck's look and settings; an empty group is left out.
func (s *Service) foot(m menuOut, lang string) []menuGroup {
	work := menuGroup{Key: "work", Title: manifest.Tr(words.In(lang), "Work")}
	settings := menuGroup{Key: "settings"}
	for _, link := range m.Deck.Screens {
		if link.Name == "settings" || link.Name == "look" {
			settings.Links = append(settings.Links, menuLink{ScreenLink: link})
		} else {
			work.Links = append(work.Links, menuLink{ScreenLink: link})
		}
	}
	groups := []menuGroup{work}
	if e := m.Master; e != nil {
		own := menuGroup{Key: "master", Title: e.Title}
		for _, link := range append(append([]manifest.ScreenLink{}, e.Screens...), e.Extra...) {
			if link.Name != "documents" {
				own.Links = append(own.Links, menuLink{Project: e.Project, ScreenLink: link})
			}
		}
		groups = append(groups, own)
	}
	out := []menuGroup{}
	for _, g := range append(groups, settings) {
		if len(g.Links) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func (s *Service) menuCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("menu_get", "Menu",
			"Lists the screens to navigate: deck's own, then each project's menu.",
			registry.OwnerSide, s.menu).On(events.Projects, events.Documents, events.Settings, events.Files, events.Triggers, events.Assignments,
			events.Folders, events.Models, events.Health).
			Follows(registry.Deck("asks_list"), registry.Deck("processes_list"), registry.Deck("health_list"), registry.Deck("feed_list")),
	}
}

// widgetRole is the role of the models that draw a view of the card of a module; the master's model without one.
const widgetRole = "widget"

// widgetModels give the model of the role widget for a module, else for the workspace; empty for the master's.
func (s *Service) widgetModels(ctx context.Context, workspace int64) func(project int64) string {
	as, _ := s.St.Q.ListAssignments(ctx, workspace)
	first := map[int64]string{}
	for _, a := range as {
		var models []string
		if a.Role == widgetRole && a.Command == "" && json.Unmarshal([]byte(a.Models), &models) == nil && len(models) > 0 {
			first[a.ProjectID.Int64] = models[0]
		}
	}
	return func(project int64) string {
		if m, ok := first[project]; ok {
			return m
		}
		return first[0]
	}
}
