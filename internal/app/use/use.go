// Package use counts how the owner uses each module: the screens and tabs the owner's devices read and the commands
// the owner called, a count a day, so the master sees what goes unused. spec: MST-034
package use

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Weeks is how long deck keeps the counts.
const Weeks = 13

// The kinds of a use.
const (
	Screen  = "screen"
	Tab     = "tab"
	Command = "command"
)

// Service counts uses in memory and writes them at the tick.
type Service struct {
	St *store.Store

	mu     sync.Mutex
	counts map[key]int64
}

// key is a use; at is its quarter of an hour, which the write turns into a day of the workspace's time zone.
type key struct {
	project            int64
	kind, screen, name string
	at                 time.Time
}

const dayLayout = time.DateOnly

func dayOf(t time.Time, loc *time.Location) string { return t.In(loc).Format(dayLayout) }

// owner says a call is the owner's own, from a device, not deck's browser looking for the master.
func owner(act registry.Actor) bool { return act.Kind == registry.Owner && !act.Looks }

func (s *Service) add(k key) {
	k.at = s.St.Now().UTC().Truncate(15 * time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counts == nil {
		s.counts = map[key]int64{}
	}
	s.counts[k]++
}

// Called counts a call of a module's command that the owner made.
func (s *Service) Called(act registry.Actor, c *registry.Command) {
	if !owner(act) || c.ProjectID == 0 {
		return
	}
	_, name, _ := strings.Cut(c.Name, ".")
	s.add(key{project: c.ProjectID, kind: Command, name: name})
}

// Read counts a read of a module's screen by the owner, whole or not, and of the tabs it showed.
func (s *Service) Read(act registry.Actor, project int64, screen string, whole bool, tabs []string) {
	if !owner(act) {
		return
	}
	if whole {
		s.add(key{project: project, kind: Screen, screen: screen})
	}
	for _, t := range tabs {
		s.add(key{project: project, kind: Tab, screen: screen, name: t})
	}
}

// Write keeps the counts of memory in the base in one transaction, then removes the days older than Weeks; counts a
// failed write took stay for the next.
func (s *Service) Write(ctx context.Context, now time.Time) {
	s.mu.Lock()
	counts := s.counts
	s.counts = nil
	s.mu.Unlock()
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		zones := map[int64]*time.Location{}
		for k, n := range counts {
			if zones[k.project] == nil {
				zones[k.project] = time.UTC
				if p, err := q.GetProject(ctx, k.project); err == nil {
					zones[k.project] = settings.Zone(ctx, q, p.WorkspaceID)
				}
			}
			day := dayOf(k.at, zones[k.project])
			if err := q.AddUse(ctx, db.AddUseParams{ProjectID: k.project, Kind: k.kind, Screen: k.screen, Name: k.name, Day: day, Count: n}); err != nil {
				return err
			}
		}
		// A zone behind UTC keeps its oldest day a day longer.
		return q.DropUseBefore(ctx, since(now.AddDate(0, 0, -1), time.UTC))
	})
	if err == nil {
		return
	}
	slog.Error("write the use of modules", "err", err)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counts == nil {
		s.counts = map[key]int64{}
	}
	for k, n := range counts {
		s.counts[k] += n
	}
}

// since is the first day deck keeps at now in a time zone.
func since(now time.Time, loc *time.Location) string { return dayOf(now.AddDate(0, 0, 1-7*Weeks), loc) }

type useIn struct {
	Project string `type:"project" desc:"Project name"`
}

// Used is a screen, a tab of a screen or a command of the current manifest with its use.
type Used struct {
	// Screen is the screen of a tab.
	Screen string `json:"screen,omitempty"`
	Name   string `json:"name"`
	// Last is the last day it was used, empty when not in the weeks kept.
	Last string `json:"last_used,omitempty"`
	// Weeks are the uses by week of seven days, this one first.
	Weeks []int64 `json:"weeks"`
}

type useView struct {
	Project string `json:"project"`
	// Since is the first day of the oldest week.
	Since    string `json:"since"`
	Screens  []Used `json:"screens"`
	Tabs     []Used `json:"tabs"`
	Commands []Used `json:"commands"`
}

func (s *Service) list(ctx context.Context, act registry.Actor, in useIn) (useView, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return useView{}, err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return useView{}, err
	}
	now, loc := s.St.Now(), settings.Zone(ctx, s.St.Q, act.Workspace)
	v := useView{Project: p.Name, Since: since(now, loc), Screens: []Used{}, Tabs: []Used{}, Commands: []Used{}}
	rows, err := s.St.Q.ListUse(ctx, db.ListUseParams{ProjectID: p.ID, Since: v.Since})
	if err != nil {
		return useView{}, err
	}
	for _, sc := range m.Screens {
		v.Screens = append(v.Screens, Used{Name: sc.Name})
		for _, t := range tabsOf(sc.All()) {
			if !slices.ContainsFunc(v.Tabs, func(u Used) bool { return u.Screen == sc.Name && u.Name == t }) {
				v.Tabs = append(v.Tabs, Used{Screen: sc.Name, Name: t})
			}
		}
	}
	for _, c := range m.Commands {
		v.Commands = append(v.Commands, Used{Name: c.Name})
	}
	seen := map[key]*Used{}
	for kind, us := range map[string][]Used{Screen: v.Screens, Tab: v.Tabs, Command: v.Commands} {
		for i := range us {
			us[i].Weeks = make([]int64, Weeks)
			seen[key{kind: kind, screen: cmp.Or(us[i].Screen, kindScreen(kind, us[i].Name)), name: nameOf(kind, us[i].Name)}] = &us[i]
		}
	}
	today, _ := time.Parse(dayLayout, dayOf(now, loc))
	for _, r := range rows {
		u := seen[key{kind: r.Kind, screen: r.Screen, name: r.Name}]
		day, err := time.Parse(dayLayout, r.Day)
		if u == nil || err != nil {
			continue
		}
		if w := int(today.Sub(day).Hours()/24) / 7; w >= 0 && w < Weeks {
			u.Weeks[w] += r.Count
		}
		u.Last = max(u.Last, r.Day)
	}
	return v, nil
}

// kindScreen and nameOf are the screen and name a use of kind keeps for name: a screen keeps only its screen.
func kindScreen(kind, name string) string {
	if kind == Screen {
		return name
	}
	return ""
}

func nameOf(kind, name string) string {
	if kind == Screen {
		return ""
	}
	return name
}

// tabsOf are the titles of the tabs of blocks and of the blocks inside them.
func tabsOf(bs []manifest.Block) []string {
	var out []string
	for _, b := range bs {
		out = append(out, tabsOf(b.Blocks)...)
		for _, t := range b.Tabs {
			out = append(append(out, t.Title), tabsOf(t.Blocks)...)
		}
	}
	return out
}

// Commands are the read of the use of a module.
func (s *Service) Commands() []*registry.Command {
	return []*registry.Command{registry.Read("module_use_list", "Module use",
		"How the owner used a module in 13 weeks: each screen, tab and command of its manifest with the last day used and uses by week, this week first; calls of scripts and agents count nothing.",
		registry.Everyone, s.list).Brief("screens.name", "screens.last_used", "tabs.screen", "tabs.name", "tabs.last_used",
		"commands.name", "commands.last_used").Brings(registry.FromDeck).On(registry.Static)}
}
