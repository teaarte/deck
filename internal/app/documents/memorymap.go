package documents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/trigger"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

type memoryMapIn struct {
	Days int `opt:"" desc:"How many days back runs count; 30 without it"`
}

type memoryMap struct {
	Nodes []nodeRow `json:"nodes"`
	// Kinds are the kinds of memory deck keeps, each with its count and, for those for a while, the nearest end.
	Kinds    []nodeRow   `json:"kinds"`
	Projects []memoryRow `json:"projects"`
	Lessons  []lessonRow `json:"lessons"`
}

// nodeRow is one part of memory as its node shows it: what it holds, how it runs, when it last changed or ran, and
// the parts it writes into.
type nodeRow struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Text    string   `json:"text"`
	Meta    string   `json:"meta,omitempty"`
	Details string   `json:"details,omitempty"`
	Icon    string   `json:"icon"`
	Tone    string   `json:"tone,omitempty"`
	At      string   `json:"at,omitempty"`
	Feeds   []string `json:"feeds"`
	// Project and Command are the master and its command the node is; Cron its schedules; Index the document of the
	// owner's index of facts.
	Project string   `json:"project,omitempty"`
	Command string   `json:"command,omitempty"`
	Cron    []string `json:"cron,omitempty"`
	Index   int64    `json:"index,omitempty"`
	// Work is who does the command's work, with the models the owner may pick.
	provider.Work
}

// feeds are the parts of memory each part writes into, by the ids of the nodes; sleep and on_error are the master's.
var feeds = map[string][]string{"summaries": {"sleep"}, "sleep": {"owner", "projects", "skills"}, "on_error": {"projects"}}

// memoryRow is the memory of one project: facts of the owner's words, lessons and lines of its index.
type memoryRow struct {
	Project string `json:"project"`
	// Title and Icon are the module's own, as its menu shows them.
	Title        string `json:"title"`
	Icon         string `json:"icon"`
	Facts        int    `json:"facts"`
	Lessons      int    `json:"lessons"`
	Instructions int    `json:"instructions"`
	IndexLines   int    `json:"index_lines"`
	IndexLimit   int    `json:"index_limit"`
	Changed      string `json:"changed,omitempty"`
	// Index is the document of its index, 0 without one; Summary and Lines say the counts in the owner's words.
	Index   int64  `json:"index"`
	Summary string `json:"summary"`
	Lines   string `json:"lines"`
}

// lessonRow is a lesson of deck's agents, which the owner opens or deletes.
type lessonRow struct {
	Document    int64  `json:"document"`
	Project     string `json:"project"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Command     string `json:"command,omitempty"`
	Source      string `json:"source"`
	Changed     string `json:"changed"`
	// Confirmed is how many times its situation came, Reads how many times a turn or a search used it; Counts says both.
	Confirmed int    `json:"confirmed"`
	Reads     int64  `json:"reads"`
	Counts    string `json:"counts"`
}

func (s *Service) memoryMap(ctx context.Context, act registry.Actor, in memoryMapIn) (memoryMap, error) {
	ws := words.In(registry.Lang(ctx))
	say := func(format string, a ...any) string { return fmt.Sprintf(manifest.Tr(ws, format), a...) }
	out := memoryMap{Nodes: []nodeRow{}, Kinds: []nodeRow{}, Projects: []memoryRow{}, Lessons: []lessonRow{}}
	if in.Days <= 0 {
		in.Days = 30
	}
	since := store.Time(s.St.Now().Add(-time.Duration(in.Days) * 24 * time.Hour))
	mp, err := access.Master(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return out, err
	}
	ps, err := s.St.Q.ListWorkspaceProjects(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	var owner memoryRow
	var facts, lessons int
	for _, p := range ps {
		row, ls, err := s.projectMemory(ctx, p, ws)
		if err != nil {
			return out, err
		}
		out.Lessons = append(out.Lessons, ls...)
		if p.ID == mp.ID {
			owner = row
			continue
		}
		facts, lessons = facts+row.Facts, lessons+row.Lessons
		out.Projects = append(out.Projects, row)
	}
	ids := make([]int64, len(out.Lessons))
	for i, l := range out.Lessons {
		ids[i] = l.Document
	}
	reads, err := s.St.Q.ListMemoryReads(ctx, ids)
	if err != nil {
		return out, err
	}
	readsOf := map[int64]int64{}
	for _, r := range reads {
		readsOf[r.DocumentID] = r.Reads
	}
	for i, l := range out.Lessons {
		out.Lessons[i].Reads = readsOf[l.Document]
		out.Lessons[i].Counts = say("confirmed %d, read %d", l.Confirmed, out.Lessons[i].Reads)
	}
	out.Projects = append([]memoryRow{owner}, out.Projects...)
	for i, p := range out.Projects {
		out.Projects[i].Summary, out.Projects[i].Lines = say("%d facts, %d lessons", p.Facts, p.Lessons), say("%d of %d index lines", p.IndexLines, docs.IndexLimit)
	}
	sums, err := s.St.Q.TopicSummaries(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	skills, err := s.St.Q.SkillAuthors(ctx, act.Workspace)
	if err != nil {
		return out, err
	}
	edited := 0
	for _, sk := range skills {
		if sk.Owned == 1 {
			edited++
		}
	}
	out.Nodes = append(out.Nodes,
		nodeRow{ID: "owner", Title: manifest.Tr(ws, "The owner's memory"), Icon: "user-heart", At: owner.Changed, Project: mp.Name, Index: owner.Index,
			Text: say("%d facts, %d lessons", owner.Facts, owner.Lessons), Meta: say("%d of %d index lines", owner.IndexLines, docs.IndexLimit)},
		nodeRow{ID: "projects", Title: manifest.Tr(ws, "Memory of modules"), Icon: "apps",
			Text: say("%d facts, %d lessons", facts, lessons), Meta: say("%d modules", len(out.Projects)-1)},
		nodeRow{ID: "summaries", Title: manifest.Tr(ws, "Summaries of topics"), Icon: "messages", At: sums.Newest,
			Text: say("%d topics summed up", sums.N)},
		nodeRow{ID: "skills", Title: manifest.Tr(ws, "Skills"), Icon: "school",
			Text: say("%d skills, %d changed by you", len(skills), edited)},
	)
	m, err := docs.Manifest(ctx, s.St.Q, mp)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	work := func(projectID int64, command string) provider.Work { return provider.Work{} }
	if s.Works != nil {
		work = s.Works(ctx, act.Workspace, registry.Lang(ctx))
	}
	for _, t := range m.Triggers {
		if seen[t.Command] || m.Command(t.Command) == nil {
			continue
		}
		seen[t.Command] = true
		n, err := s.commandNode(ctx, mp, m, t.Command, since, say)
		if err != nil {
			return out, err
		}
		kind, _ := trigger.Identity(t)
		n.Icon = cmpOr(icons[kind], "bolt")
		n.Work = work(mp.ID, t.Command)
		if n.Label != "" {
			n.Text = n.Label
		}
		out.Nodes = append(out.Nodes, n)
	}
	memoryOff := s.MemoryOff()
	agents, off := slices.Sorted(maps.Keys(memoryOff)), []string{}
	for _, a := range agents {
		off = append(off, a+": "+strings.Join(memoryOff[a], ", "))
	}
	out.Nodes = append(out.Nodes,
		nodeRow{ID: "cli", Title: manifest.Tr(ws, "Own memory of the agents"), Icon: "brain", Tone: "muted",
			Text:    say("Off: %s keep no memory of their own; deck keeps the one", strings.Join(agents, ", ")),
			Details: strings.Join(off, "; ")},
	)
	if out.Kinds, err = s.kinds(ctx, act, ps, out.Projects, len(skills), sums.N, say); err != nil {
		return out, err
	}
	for i, n := range out.Nodes {
		out.Nodes[i].Feeds = slices.DeleteFunc(slices.Clone(feeds[n.ID]), func(id string) bool {
			return !slices.ContainsFunc(out.Nodes, func(o nodeRow) bool { return o.ID == id })
		})
	}
	return out, nil
}

// kinds are the kinds of memory deck keeps, working, episodic, semantic, procedural and for a while, as nodes of one
// scheme, each its count; for a while counts instructions and pauses in force with the nearest end. spec: MST-036
func (s *Service) kinds(ctx context.Context, act registry.Actor, ps []db.Project, rows []memoryRow, skills int, topics int64,
	say func(string, ...any) string) ([]nodeRow, error) {
	var facts, lessons, held int
	for _, r := range rows {
		facts, lessons, held = facts+r.Facts, lessons+r.Lessons, held+r.Instructions
	}
	zone := settings.Zone(ctx, s.St.Q, act.Workspace)
	now := s.St.Now()
	nearest, pauses := "", 0
	end := func(day string) {
		if day != "" && (nearest == "" || day < nearest) {
			nearest = day
		}
	}
	until := func(paused int64, at string) {
		if paused == 0 {
			return
		}
		pauses++
		if t, err := store.ParseTime(at); err == nil {
			end(t.In(zone).Format(time.DateOnly))
		}
	}
	for _, p := range ps {
		until(p.Paused, p.PausedUntil)
		hs, err := docs.InForce(ctx, s.St.Q, p.WorkspaceID, p.ID, now)
		if err != nil {
			return nil, err
		}
		for _, h := range hs {
			end(h.Fact.Expires)
		}
	}
	ts, err := s.St.Q.ListWorkspaceTriggers(ctx, db.ListWorkspaceTriggersParams{WorkspaceID: act.Workspace})
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		until(t.Paused, t.PausedUntil)
	}
	meta := ""
	if nearest != "" {
		meta = say("the nearest ends %s", nearest)
	}
	return []nodeRow{
		{ID: "working", Title: say("Working: the turn"), Icon: "cpu", Feeds: []string{},
			Text: say("up to %d KB of memory a turn", docs.MemoryBudget>>10), Meta: say("indexes, instructions in force, lessons of its command")},
		{ID: "episodic", Title: say("Episodic: what happened"), Icon: "history", Feeds: []string{"semantic", "procedural"},
			Text: say("%d topics summed up", topics), Meta: say("runs, messages, summaries")},
		{ID: "semantic", Title: say("Semantic: your facts"), Icon: "user-heart", Feeds: []string{"working"},
			Text: say("%d facts", facts)},
		{ID: "procedural", Title: say("Procedural: how to work"), Icon: "school", Feeds: []string{"working"},
			Text: say("%d skills, %d lessons", skills, lessons)},
		{ID: "for_a_while", Title: say("For a while"), Icon: "hourglass", Feeds: []string{"working"},
			Text: say("%d instructions, %d pauses", held, pauses), Meta: meta},
	}, nil
}

// onEvent is what a node says of a trigger on an event of deck.
var onEvent = map[string]string{manifest.OnMessage: "on a message", manifest.OnFailure: "on a failure",
	manifest.OnAsk: "on an ask", manifest.OnTheme: "on a new theme"}

// icons are the icons of a node of the master's command by the kind of its trigger.
var icons = map[string]string{trigger.KindCron: "clock", trigger.KindAfter: "arrow-right", manifest.OnMessage: "message",
	manifest.OnFailure: "bug", manifest.OnAsk: "help", manifest.OnTheme: "palette"}

// projectMemory counts the memory of a project and lists its lessons.
func (s *Service) projectMemory(ctx context.Context, p db.Project, ws map[string]string) (memoryRow, []lessonRow, error) {
	rows, err := s.St.Q.ListMemoryTexts(ctx, db.ListMemoryTextsParams{WorkspaceID: p.WorkspaceID, ProjectID: store.ID(p.ID)})
	if err != nil {
		return memoryRow{}, nil, err
	}
	row := memoryRow{Project: p.Name, Title: p.Name, Icon: "box", IndexLimit: docs.IndexLimit}
	if m, err := docs.Manifest(ctx, s.St.Q, p); err == nil {
		title, icon, _ := manifest.Nav(p.Name, m, manifest.Words(ws, m, registry.Lang(ctx)))
		row.Title, row.Icon = title, cmpOr(icon, row.Icon)
	}
	if p.Builtin == 1 {
		row.Title = settings.MascotName(ctx, s.St.Q, p.WorkspaceID, registry.Lang(ctx))
	}
	var ls []lessonRow
	for _, r := range rows {
		if row.Changed == "" {
			row.Changed = r.CreatedAt
		}
		if r.Name == docs.MemoryIndex {
			row.IndexLines, row.Index = docs.IndexLines(r.Text), r.ID
			continue
		}
		f, err := docs.ParseFact(r.Text)
		if err == nil && f.Type == docs.Instruction {
			row.Instructions++
			continue
		}
		if err != nil || f.Type != docs.Lesson {
			row.Facts++
			continue
		}
		row.Lessons++
		ls = append(ls, lessonRow{Document: r.ID, Project: p.Name, Name: f.Name, Description: untrusted.Line(f.Description, 200),
			Command: f.Command, Source: f.Source, Changed: r.CreatedAt, Confirmed: f.Times()})
	}
	return row, ls, nil
}

// commandNode is a command a trigger of the master starts: its models, its triggers and its last run.
func (s *Service) commandNode(ctx context.Context, mp db.Project, m *manifest.Manifest, name, since string,
	say func(string, ...any) string) (nodeRow, error) {
	n := nodeRow{ID: name, Title: name, Project: mp.Name, Command: name}
	cmd := m.Command(name)
	if cmd.Title != "" {
		n.Title = manifest.Tr(manifest.Words(words.In(registry.Lang(ctx)), m, registry.Lang(ctx)), cmd.Title)
	}
	ts, err := s.St.Q.ListProjectTriggers(ctx, mp.ID)
	if err != nil {
		return n, err
	}
	var meta []string
	for _, t := range m.Triggers {
		if t.Command != name {
			continue
		}
		kind, spec := trigger.Identity(t)
		row, _ := trigger.Find(ts, t)
		if kind == trigger.KindCron {
			n.Cron = append(n.Cron, spec)
		}
		switch {
		case kind == trigger.KindCron && (row.Paused == 1 || mp.Paused == 1):
			meta = append(meta, say("paused"))
		case kind == trigger.KindCron:
			// The client says the schedule in words from cron.
		case kind == trigger.KindAfter:
			meta = append(meta, say("after %s", spec))
		case onEvent[kind] != "":
			meta = append(meta, say(onEvent[kind]))
		default:
			meta = append(meta, say("on %s", kind))
		}
	}
	runs, err := s.St.Q.CountRunsSince(ctx, db.CountRunsSinceParams{ProjectID: mp.ID, Command: name, Since: since})
	if err != nil {
		return n, err
	}
	meta = append(meta, say("%d runs lately", runs))
	n.Meta = strings.Join(meta, " · ")
	last, err := s.St.Q.LastRunOf(ctx, db.LastRunOfParams{ProjectID: mp.ID, Command: name})
	if errors.Is(err, sql.ErrNoRows) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	n.At = cmpOr(last.FinishedAt, last.StartedAt)
	n.Details = untrusted.Line(cmpOr(last.Error, strings.Trim(last.Result, `"`)), 400)
	n.Tone = tone(last.State == "error", "error")
	return n, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func tone(on bool, t string) string {
	if on {
		return t
	}
	return ""
}

func (s *Service) mapCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("memory_map", "Memory map",
			"The parts of deck's memory: the memory of the owner and of each project (its title and icon, facts of the owner's words, lessons, lines of its index of 150, its last change) with its lessons, summaries of topics, skills, the commands the master's triggers start (their work and the models to pick, triggers, schedules, last run), and the agents' own memory (off) with the settings that turn it off; each part names the parts it feeds.",
			registry.OwnerSide, s.memoryMap).On(events.Documents, events.Processes, events.Projects, events.Triggers, events.Assignments, events.Models, events.Health, events.Settings),
	}
}
