package frame

import (
	"cmp"
	"context"
	"slices"

	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/health"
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
	// Running, Asks and Errors are the project's open processes, what waits for the owner and its checks that fail
	// now, read or not.
	Running int64 `json:"running,omitempty"`
	Asks    int64 `json:"asks,omitempty"`
	Errors  int64 `json:"errors,omitempty"`
	// Cover is where the client reads the light copy of the picture of the project's card in the theme in use, for
	// the light scheme and the dark, none without one; the colors are their main ones, shown while they load.
	Cover          string `json:"cover,omitempty"`
	CoverDark      string `json:"cover_dark,omitempty"`
	CoverColor     string `json:"cover_color,omitempty"`
	CoverDarkColor string `json:"cover_dark_color,omitempty"`
	// Widgets are the sizes a card of the project draws its widget at, such as 2x1; none draws its cover.
	Widgets []string `json:"widgets,omitempty"`
	// Doing is the title of the command the newest open process of the project runs; Next the next run of its
	// schedule.
	Doing string   `json:"doing,omitempty"`
	Next  *nextRun `json:"next,omitempty"`
	// Fails is the work of the project whose runs fail most, by its title, and how many open failures it has. spec: SCR-025
	Fails *failingRun `json:"fails,omitempty"`
	// Draw is the button that asks the master in the chat for the look of the widget of the card, a skin.
	Draw *manifest.Press `json:"draw,omitempty"`
	// Draft says the project waits to be enabled: its card opens the card of what enabling it means.
	Draft bool `json:"draft,omitempty"`
	// Waits is the node, off now, that alone has what the module needs: its card is dimmed as waiting for it.
	Waits string `json:"waits,omitempty"`
	// Pin is the press of the card's menu that pins the module to the dock or unpins it.
	Pin *manifest.Press `json:"pin,omitempty"`
}

// nextRun is the command a trigger of the schedule runs next, by its title, and when.
type nextRun struct {
	Title string `json:"title"`
	At    string `json:"at"`
}

// failingRun is a work whose runs fail, by its title, and how many times.
type failingRun struct {
	Title string `json:"title"`
	Times int64  `json:"times"`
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
	// Dock are the modules pinned to the dock in the order pinned, but those the desktop does not show: removed, paused.
	Dock []string `json:"dock"`
}

type menuGetIn struct {
	Lang string `opt:"" desc:"Language of the titles, such as ru; as written without one"`
}

func (s *Service) menu(ctx context.Context, act registry.Actor, in menuGetIn) (menuOut, error) {
	out := menuOut{Deck: menuEntry{Title: "deck"}, Projects: []menuEntry{}, System: []menuGroup{}, Dock: []string{},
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
	out.Pulse = s.pulse(att)
	asks, running, unread := att.of(stateAsk), att.running(), map[string]int64{}
	for _, f := range att.failing(true) {
		unread[f.Project]++
	}
	// A card counts the checks that fail now, read or not. spec: SCR-023
	failing, err := health.Failing(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return out, err
	}
	fails := map[string]*failingRun{}
	for _, f := range att.failing(false) {
		if n := max(1, f.Repeats); fails[f.Project] == nil || n > fails[f.Project].Times {
			fails[f.Project] = &failingRun{Title: f.Text, Times: n}
		}
	}
	// A module whose last run failed keeps its line once read all closed its failures. spec: SCR-023, SCR-025
	lastFailed := map[int64]db.ListLastRunsFailedRow{}
	if runs, err := s.St.Q.ListLastRunsFailed(ctx, act.Workspace); err == nil {
		for _, r := range runs {
			if lastFailed[r.ProjectID] = r; fails[r.Project] == nil {
				out.Pulse.Failed++
			}
		}
	}
	// A module failing now only by checks the owner read is one of Health's modules failing now.
	for _, p := range ps {
		if failing[p.Name] > 0 && unread[p.Name] == 0 && lastFailed[p.ID].Project == "" {
			out.Pulse.Failed++
		}
	}
	order := s.order(ctx, s.St.Q, act.Workspace)
	slices.SortStableFunc(ps, func(x, y db.Project) int { return rank(order, x.ID) - rank(order, y.ID) })
	ms, _ := docs.All(ctx, s.St.Q, ps)
	pics, _ := s.St.Q.ListWorkspacePictures(ctx, db.ListWorkspacePicturesParams{WorkspaceID: act.Workspace, Slot: files.CoverSlot})
	open, _ := s.St.Q.ListOpenProcesses(ctx, db.ListOpenProcessesParams{WorkspaceID: act.Workspace})
	triggers, _ := s.St.Q.ListWorkspaceTriggers(ctx, db.ListWorkspaceTriggersParams{WorkspaceID: act.Workspace})
	theme := s.Theme(ctx, act.Workspace)
	named := settings.Named(ctx, s.St.Q, act.Workspace)
	look := s.lookOf(ctx, act.Workspace, deckWords, named)
	pinned, shown := settings.Dock(ctx, s.St.Q, act.Workspace), map[int64]string{}
	for _, p := range ps {
		m := ms[p.ID]
		if m == nil {
			continue
		}
		ws := manifest.Words(words.In(registry.Lang(ctx)), m, registry.Lang(ctx))
		e := menuEntry{Project: p.Name, Running: running[p.Name], Asks: asks[p.Name], Errors: failing[p.Name], Fails: fails[p.Name],
			Draft: p.Status == "draft"}
		// spec: SCR-026
		if m.Widget != nil && len(m.Widget.Blocks) > 0 {
			e.Widgets, e.Draw = m.Widget.Sizes, look(p.ID)
		}
		if c := files.CoverOf(pics, p.ID, theme); c != nil {
			e.Cover, e.CoverColor, e.CoverDark, e.CoverDarkColor = c.Light, c.Color, c.Dark, c.DarkColor
		}
		if r, ok := lastFailed[p.ID]; ok {
			// The runs that failed in a row are counted from the runs, closed or not.
			if c := m.Command(r.Command); c != nil {
				switch title := manifest.Tr(ws, c.Title); {
				case e.Fails == nil:
					e.Fails = &failingRun{Title: title, Times: max(1, r.Times)}
				case e.Fails.Title == title:
					e.Fails.Times = max(e.Fails.Times, r.Times)
				}
			}
		}
		e.Doing, e.Next = doing(p, m, ws, open, triggers)
		e.Title, e.Icon, e.Screens = manifest.Nav(p.Name, m, ws)
		for _, sc := range s.Deck.Project {
			if sc.Record == "" && m.Screen(sc.Name) == nil {
				e.Extra = append(e.Extra, manifest.ScreenLink{Name: sc.Name, Title: manifest.Tr(ws, sc.Title), Icon: sc.Icon})
			}
		}
		if p.Builtin == 1 {
			e.Title = named(deckWords, manifest.Tr(deckWords, "Deki"))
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
		e.Pin, shown[p.ID] = pinPress(deckWords, p.Name, slices.Contains(pinned, p.ID)), p.Name
		out.Projects = append(out.Projects, e)
	}
	for _, id := range pinned {
		if name, ok := shown[id]; ok {
			out.Dock = append(out.Dock, name)
		}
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

// foot are the groups at the foot of the menu: deck's work, the master's screens and deck's settings; an empty group
// is left out.
func (s *Service) foot(m menuOut, lang string) []menuGroup {
	work := menuGroup{Key: "work", Title: manifest.Tr(words.In(lang), "Work")}
	settings := menuGroup{Key: "settings"}
	for _, link := range m.Deck.Screens {
		if link.Name == "settings" {
			settings.Links = append(settings.Links, menuLink{ScreenLink: link})
		} else {
			work.Links = append(work.Links, menuLink{ScreenLink: link})
		}
	}
	groups := []menuGroup{work}
	if e := m.Master; e != nil {
		own := menuGroup{Key: "master", Title: e.Title}
		for _, link := range append(append([]manifest.ScreenLink{}, e.Screens...), e.Extra...) {
			own.Links = append(own.Links, menuLink{Project: e.Project, ScreenLink: link})
		}
		// One screen of the master is named as the master, with no heading above it. spec: SCR-040
		if len(own.Links) == 1 {
			own.Title, own.Links[0].Title = "", e.Title
			own.Links[0].Icon = cmp.Or(e.Icon, own.Links[0].Icon)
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
