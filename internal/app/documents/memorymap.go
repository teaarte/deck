package documents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/provider/acp"
	"deck2/internal/provider/claudecode"
	"deck2/internal/provider/codex"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/trigger"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

type memoryMapIn struct {
	Days int `opt:"" desc:"How many days back repeated failures and runs count; 30 without it"`
}

type memoryMap struct {
	Nodes    []nodeRow   `json:"nodes"`
	Projects []memoryRow `json:"projects"`
	Lessons  []lessonRow `json:"lessons"`
	Repeats  []repeatRow `json:"repeats"`
}

// nodeRow is one part of memory as its card shows it: what it holds, how it runs, when it last changed or ran.
type nodeRow struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	Meta    string `json:"meta,omitempty"`
	Details string `json:"details,omitempty"`
	Icon    string `json:"icon"`
	Tone    string `json:"tone,omitempty"`
	At      string `json:"at,omitempty"`
	// Command is the command of the master the node is; Trigger its schedule, which the owner runs now.
	Command string `json:"command,omitempty"`
	Trigger int64  `json:"trigger,omitempty"`
	Paused  bool   `json:"paused,omitempty"`
	// Open is the address of the screen of deck that shows its facts.
	Open string `json:"open"`
}

// memoryRow is the memory of one project: facts of the owner's words, lessons and lines of its index.
type memoryRow struct {
	Project    string `json:"project"`
	Facts      int    `json:"facts"`
	Lessons    int    `json:"lessons"`
	IndexLines int    `json:"index_lines"`
	IndexLimit int    `json:"index_limit"`
	Changed    string `json:"changed,omitempty"`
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

// repeatRow is a command of a project that failed the same way more than once, trials and work handed on aside.
type repeatRow struct {
	Project   string `json:"project"`
	Command   string `json:"command"`
	ErrorType string `json:"error_type"`
	Failures  int64  `json:"failures"`
	Repeats   int64  `json:"repeats"`
	Last      string `json:"last"`
}

func (s *Service) memoryMap(ctx context.Context, act registry.Actor, in memoryMapIn) (memoryMap, error) {
	ws := words.In(registry.Lang(ctx))
	say := func(format string, a ...any) string { return fmt.Sprintf(manifest.Tr(ws, format), a...) }
	out := memoryMap{Nodes: []nodeRow{}, Projects: []memoryRow{}, Lessons: []lessonRow{}, Repeats: []repeatRow{}}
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
		row, ls, err := s.projectMemory(ctx, p)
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
	rs, err := s.St.Q.RepeatFailures(ctx, db.RepeatFailuresParams{WorkspaceID: act.Workspace, Since: since})
	if err != nil {
		return out, err
	}
	var repeats int64
	for _, r := range rs {
		out.Repeats = append(out.Repeats, repeatRow{Project: r.Project, Command: r.Command, ErrorType: r.ErrorType,
			Failures: r.Failures, Repeats: r.Failures - 1, Last: r.LastAt})
		repeats += r.Failures - 1
	}
	files := "#/deck/files?path=" + url.QueryEscape(mp.Name+"/documents")
	index := files
	if owner.Index != 0 {
		index = fmt.Sprintf("#/p/%s/document/%d", url.PathEscape(mp.Name), owner.Index)
	}
	out.Nodes = append(out.Nodes,
		nodeRow{ID: "owner", Title: manifest.Tr(ws, "The owner's memory"), Icon: "user-heart", At: owner.Changed, Open: index,
			Text: say("%d facts, %d lessons", owner.Facts, owner.Lessons), Meta: say("%d of %d index lines", owner.IndexLines, docs.IndexLimit)},
		nodeRow{ID: "projects", Title: manifest.Tr(ws, "Memory of modules"), Icon: "apps", Open: "#/deck/files",
			Text: say("%d facts, %d lessons", facts, lessons), Meta: say("%d modules", len(out.Projects)-1)},
		nodeRow{ID: "summaries", Title: manifest.Tr(ws, "Summaries of topics"), Icon: "messages", At: sums.Newest, Open: "#/deck/chat",
			Text: say("%d topics summed up", sums.N)},
		nodeRow{ID: "skills", Title: manifest.Tr(ws, "Skills"), Icon: "school", Open: files,
			Text: say("%d skills, %d changed by you", len(skills), edited)},
	)
	m, err := docs.Manifest(ctx, s.St.Q, mp)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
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
		n.Open = "#/deck/schedule?" + url.Values{"tab": {"Runs"}, "project": {mp.Name}, "command": {t.Command}}.Encode()
		out.Nodes = append(out.Nodes, n)
	}
	off := []string{}
	for _, p := range memoryOff {
		off = append(off, p.title+": "+strings.Join(p.off, ", "))
	}
	out.Nodes = append(out.Nodes,
		nodeRow{ID: "cli", Title: manifest.Tr(ws, "Own memory of the agents"), Icon: "brain", Tone: "muted", Open: "#/deck/settings?tab=Models",
			Text:    manifest.Tr(ws, "Off: Claude Code, Codex and Goose keep no memory of their own; deck keeps the one"),
			Details: strings.Join(off, "; ")},
		nodeRow{ID: "repeats", Title: manifest.Tr(ws, "Repeated failures"), Icon: "repeat", Open: "#/deck/schedule?tab=Runs&state=error",
			Text: say("%d repeats in %d commands", repeats, len(rs)), Meta: say("last %d days", in.Days), Tone: tone(repeats > 0, "warn")},
	)
	return out, nil
}

// memoryOff are the settings each provider turns its own memory off with, as it gives them.
var memoryOff = []struct {
	title string
	off   []string
}{{"Claude Code", claudecode.MemoryOff}, {"Codex", codex.MemoryOff}, {"Goose", acp.MemoryOff}}

// onEvent is what a node says of a trigger on an event of deck.
var onEvent = map[string]string{manifest.OnMessage: "on a message", manifest.OnFailure: "on a failure",
	manifest.OnIncident: "on an incident", manifest.OnAsk: "on an ask"}

// icons are the icons of a node of the master's command by the kind of its trigger.
var icons = map[string]string{trigger.KindCron: "clock", trigger.KindAfter: "arrow-right", manifest.OnMessage: "message",
	manifest.OnFailure: "bug", manifest.OnIncident: "first-aid-kit", manifest.OnAsk: "help"}

// projectMemory counts the memory of a project and lists its lessons.
func (s *Service) projectMemory(ctx context.Context, p db.Project) (memoryRow, []lessonRow, error) {
	rows, err := s.St.Q.ListMemoryTexts(ctx, db.ListMemoryTextsParams{WorkspaceID: p.WorkspaceID, ProjectID: store.ID(p.ID)})
	if err != nil {
		return memoryRow{}, nil, err
	}
	row := memoryRow{Project: p.Name, IndexLimit: docs.IndexLimit}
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
	n := nodeRow{ID: name, Title: name, Command: mp.Name + "." + name}
	cmd := m.Command(name)
	if cmd.Title != "" {
		n.Title = manifest.Tr(manifest.Words(words.In(registry.Lang(ctx)), m, registry.Lang(ctx)), cmd.Title)
	}
	if s.Fits != nil {
		if models := s.Fits(ctx, mp.ID, cmd); len(models) > 0 {
			n.Text = strings.Join(models, " → ")
		}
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
		row, stored := trigger.Find(ts, t)
		if kind == trigger.KindCron && stored {
			n.Trigger, n.Paused = row.ID, row.Paused == 1
		}
		switch {
		case kind == trigger.KindCron && (row.Paused == 1 || mp.Paused == 1):
			meta = append(meta, say("at %s, paused", spec))
		case kind == trigger.KindCron:
			meta = append(meta, say("at %s", spec))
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
			"The parts of deck's memory: the memory of the owner and of each project (facts of the owner's words, lessons, lines of its index of 150, its last change) with its lessons, summaries of topics, skills, the commands the master's triggers start (models, triggers, last run), the agents' own memory (off) with the settings that turn it off, the commands that failed the same way more than once lately; each part says the address of the screen of deck that shows its facts.",
			registry.OwnerSide, s.memoryMap).On(events.Documents, events.Processes, events.Projects, events.Triggers, events.Assignments, events.Models),
	}
}
