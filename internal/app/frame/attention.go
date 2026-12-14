package frame

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
	"deck2/master"
)

// The states of attention, in the order one is chosen: what waits for the owner, a failure not read, a turn of the
// master's chat, a work ended and not read, a work that runs, nothing; paused modules only list. spec: SCR-036, SCR-037
const (
	stateAsk     = "ask"
	stateError   = "error"
	stateChat    = "chat"
	stateDone    = "done"
	stateWorking = "working"
	stateIdle    = "idle"
	statePaused  = "paused"
)

// states are the states of attention but idle, in the order one is chosen.
var states = []string{stateAsk, stateError, stateChat, stateDone, stateWorking}

// attentionItem is what one project has of one state: how many, the first one's line and the press that opens it;
// OnIt, how many of its failures a run of the master that has not ended took.
type attentionItem struct {
	Project string          `json:"project"`
	State   string          `json:"state" enum:"ask|error|chat|done|working|paused"`
	Line    string          `json:"line"`
	Count   int64           `json:"count"`
	OnIt    int64           `json:"on_it,omitempty"`
	Open    *manifest.Press `json:"open,omitempty"`
	// pause is the key of a paused module's pause, which changes when its pause does.
	pause string
}

// attentionView is the one attention of deck: its state, the line and count of that state, the count of each state
// and its items by project, in the order of the states.
type attentionView struct {
	State   string          `json:"state" enum:"ask|error|chat|done|working|idle"`
	Line    string          `json:"line,omitempty"`
	Count   int64           `json:"count"`
	Asks    int64           `json:"asks"`
	Errors  int64           `json:"errors"`
	Chat    int64           `json:"chat"`
	Done    int64           `json:"done"`
	Working int64           `json:"working"`
	Items   []attentionItem `json:"items"`
}

// attention is the view with the rows it was built from, which the pulse and Today read.
type attention struct {
	view  attentionView
	asks  []waitingAsk
	fails []failure
	runs  []openRun
	notes []unreadNote
}

// waitingAsk is an ask as asks_list gives it.
type waitingAsk struct {
	ID                   int64
	Project, What, Allow string
}

// failure is a failed command or a failing check as the feed lists the open failures; Repeats is how many failures
// of the command it stands for.
type failure struct {
	Project, Text, Check string
	Process, Repeats     int64
	CreatedAt            string `json:"created_at"`
	OnIt                 bool   `json:"on_it"`
	Open                 *manifest.Press
}

// unreadNote is a note of the feed the owner has not read.
type unreadNote struct {
	Project, Text string
	Open          *manifest.Press
}

// attention reads what waits, fails, ends and runs through deck's reads as the caller, and orders it; a read the
// caller is refused, as a token that lists only the menu, counts as none.
func (s *Service) attention(ctx context.Context, act registry.Actor) (*attention, error) {
	a := &attention{}
	read := func(name string, in map[string]any, out any) error {
		if err := s.read(ctx, act, name, in, out); fault.Refusal(err) == nil {
			return err
		}
		return nil
	}
	if err := read("asks_list", map[string]any{}, &a.asks); err != nil {
		return nil, err
	}
	if err := read("feed_list", map[string]any{"kind": "failure"}, &a.fails); err != nil {
		return nil, err
	}
	if err := read("feed_list", map[string]any{"kind": "note", "unread": true, "limit": 500}, &a.notes); err != nil {
		return nil, err
	}
	if err := read("processes_list", map[string]any{"open": true, "limit": 500}, &a.runs); err != nil {
		return nil, err
	}
	by := map[string]map[string]*attentionItem{}
	var order []*attentionItem
	add := func(state, project, line string, open *manifest.Press) *attentionItem {
		if by[state] == nil {
			by[state] = map[string]*attentionItem{}
		}
		it := by[state][project]
		if it == nil {
			it = &attentionItem{Project: project, State: state, Line: line, Open: open}
			by[state][project] = it
			order = append(order, it)
		}
		it.Count++
		return it
	}
	for _, q := range a.asks {
		add(stateAsk, q.Project, cmp.Or(q.Allow, q.What), manifest.Open("cockpit", 0).With(map[string]any{"focus": q.ID}))
	}
	for _, f := range a.fails {
		if it := add(stateError, f.Project, f.Text, f.Open); f.OnIt {
			it.OnIt++
		}
	}
	for _, n := range a.notes {
		add(stateDone, n.Project, n.Text, cmp.Or(n.Open, manifest.Open("cockpit", 0)))
	}
	for _, r := range a.runs {
		line := cmp.Or(r.Topic, r.Title, r.Command)
		if r.chat() {
			add(stateChat, r.Project, line, manifest.Open("apps", 0).With(map[string]any{"chat": r.TopicID}))
			continue
		}
		add(stateWorking, r.Project, line, manifest.Open("process", r.ID))
	}
	v := &a.view
	v.Items = []attentionItem{}
	for _, st := range states {
		for _, it := range order {
			if it.State == st {
				v.Items = append(v.Items, *it)
			}
		}
	}
	v.Asks, v.Errors, v.Chat, v.Done, v.Working = a.count(stateAsk), a.count(stateError), a.count(stateChat), a.count(stateDone),
		a.count(stateWorking)
	said := s.said(ctx, act)
	for i := range v.Items {
		v.Items[i].Line = cmp.Or(said(v.Items[i]), v.Items[i].Line)
	}
	v.State = stateIdle
	if len(v.Items) > 0 {
		v.State, v.Line = v.Items[0].State, v.Items[0].Line
		v.Count = a.count(v.State)
	}
	paused, err := s.paused(ctx, act)
	if err != nil {
		return nil, err
	}
	v.Items = append(v.Items, paused...)
	return a, nil
}

// saying are the lines of the states that name a module and its state, the island's calm line. spec: SCR-036
var saying = map[string]string{stateError: "%s failed", stateChat: "%s is replying", stateDone: "%s is done", stateWorking: "%s is working"}

// said gives an item's line of its module's title and its state, Deki for the master's; none for the other states.
func (s *Service) said(ctx context.Context, act registry.Actor) func(attentionItem) string {
	ws, titled := words.In(registry.Lang(ctx)), s.titles(ctx, act)
	var ids map[string]int64
	return func(it attentionItem) string {
		form, ok := saying[it.State]
		if !ok {
			return ""
		}
		if ids == nil {
			ids = map[string]int64{}
			ps, _ := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
			for _, p := range ps {
				ids[p.Name] = p.ID
			}
		}
		t := cmp.Or(it.Project, "deck")
		if id, ok := ids[it.Project]; ok {
			t = titled(id, it.Project)
		}
		return fmt.Sprintf(manifest.TrText(ws, form), t)
	}
}

// paused are the modules the owner paused, each "<its title> paused until <time>" with Resume, and those that spent
// their daily budget, with Add for today; a deck with no budget reads none. spec: CMD-021, MDL-051
func (s *Service) paused(ctx context.Context, act registry.Actor) ([]attentionItem, error) {
	ps, err := s.St.Q.ListProjectHolds(ctx, db.ListProjectHoldsParams{WorkspaceID: act.Workspace,
		TokensKey: settings.ModulePrefix("budget_tokens"), UsdKey: settings.ModulePrefix("budget_usd")})
	if err != nil {
		return nil, err
	}
	ws, title := words.In(registry.Lang(ctx)), s.titles(ctx, act)
	// The zone is read only for a pause with a term.
	zone := sync.OnceValue(func() *time.Location { return settings.Zone(ctx, s.St.Q, act.Workspace) })
	out := []attentionItem{}
	for _, p := range ps {
		if p.Budgeted != 0 {
			if day, err := process.Budgeted(ctx, s.St.Q, act.Workspace, p.ID, s.St.Now()); err == nil && day.Over {
				until := day.Until.In(zone()).Format("2006-01-02 15:04")
				out = append(out, attentionItem{Project: p.Name, State: statePaused, Count: 1, pause: settings.PauseSeen(p.Name, "budget-"+store.Time(day.Until)),
					Line: fmt.Sprintf(manifest.TrText(ws, "%s spent its daily budget; its model calls wait until %s"), title(p.ID, p.Name), until),
					Open: manifest.Call("add_today", registry.Deck("budget_add"), map[string]any{"project": p.Name})})
			}
		}
		if p.Paused == 0 {
			continue
		}
		line := fmt.Sprintf(manifest.TrText(ws, "%s paused until you resume it"), title(p.ID, p.Name))
		if t, err := store.ParseTime(p.PausedUntil); err == nil {
			line = fmt.Sprintf(manifest.TrText(ws, "%s paused until %s"), title(p.ID, p.Name), t.In(zone()).Format("2006-01-02 15:04"))
		}
		out = append(out, attentionItem{Project: p.Name, State: statePaused, Line: line, Count: 1, pause: settings.PauseSeen(p.Name, p.PausedUntil),
			Open: manifest.Call("resume", registry.Deck("project_pause"), map[string]any{"project": p.Name, "paused": false})})
	}
	return out, nil
}

// count is how many of a state there are, in every project.
func (a *attention) count(state string) int64 {
	var n int64
	for _, it := range a.view.Items {
		if it.State == state {
			n += it.Count
		}
	}
	return n
}

// of counts a state by project.
func (a *attention) of(state string) map[string]int64 {
	out := map[string]int64{}
	for _, it := range a.view.Items {
		if it.State == state {
			out[it.Project] += it.Count
		}
	}
	return out
}

// chat says an open run is a reply of the master in a chat topic.
func (r openRun) chat() bool { return r.Project == master.Name && r.Topic != "" }

type attentionGetIn struct {
	Lang string `opt:"" desc:"Language of the lines, such as ru; English without one"`
}

func (s *Service) attentionGet(ctx context.Context, act registry.Actor, _ attentionGetIn) (attentionView, error) {
	a, err := s.attention(ctx, act)
	if err != nil {
		return attentionView{}, err
	}
	return a.view, nil
}

// pauseRow is a paused module on Today; Seen is the mark that hides it with those the owner already said Got it to.
type pauseRow struct {
	attentionItem
	Seen string `json:"seen"`
}

// pausesList are the paused modules Today shows: one the owner said Got it to stays hidden until its pause changes.
// spec: SCR-023
func (s *Service) pausesList(ctx context.Context, act registry.Actor, _ attentionGetIn) ([]pauseRow, error) {
	items, err := s.paused(ctx, act)
	if err != nil {
		return nil, err
	}
	seen := settings.Seen(ctx, s.St.Q, act.Workspace, settings.SeenPauses)
	var hidden []string
	out := []pauseRow{}
	for _, it := range items {
		if seen[it.pause] {
			hidden = append(hidden, it.pause)
		} else {
			out = append(out, pauseRow{attentionItem: it})
		}
	}
	for i := range out {
		out[i].Seen = strings.Join(append(slices.Clone(hidden), out[i].pause), " ")
	}
	return out, nil
}

func (s *Service) attentionCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("attention_get", "What needs the owner",
			"Gives what waits for the owner, fails, ends and runs, by project, with the one state they make (ask, error, chat, done, working or idle) and what opens each; a paused module is an item of state paused.",
			registry.OwnerSide, s.attentionGet).On(events.Asks, events.Feed, events.Processes, events.Health, events.Projects).
			Follows(registry.Deck("asks_list"), registry.Deck("feed_list"), registry.Deck("processes_list")),
		registry.Read("project_pauses_list", "Paused modules",
			"Lists the modules the owner paused or that spent their daily budget, each with its line of when the pause ends and its button, as attention_get gives them, but those the owner said Got it to, until their pause changes; seen is the mark setting_set keeps once the owner says Got it to the row.",
			registry.OwnerSide, s.pausesList).Brief("project", "state", "line").Untooled().On(events.Projects, events.Settings),
	}
}

// running is every run that is open, the master's replies too, by project.
func (a *attention) running() map[string]int64 {
	out := a.of(stateWorking)
	for p, n := range a.of(stateChat) {
		out[p] += n
	}
	return out
}

// failing are the failures of one kind: failing checks or failed runs.
func (a *attention) failing(checks bool) []failure {
	return slices.DeleteFunc(slices.Clone(a.fails), func(f failure) bool { return (f.Check != "") != checks })
}
