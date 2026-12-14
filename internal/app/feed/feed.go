// Package feed reaches the owner: the feed, notes and pushes.
package feed

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"slices"
	"strings"
	"sync"

	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/provider"

	"deck2/internal/access"
	"deck2/internal/auth"
	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// Service reaches the owner. The secrets it keeps are the key of pushes and the one of speech to text; Files are
// where recordings come in.
type Service struct {
	St   *store.Store
	Home home.Layout
	// Deck holds the screens of deck a note may open.
	Deck *manifest.Deck
	// Call makes a call through the gateway: the undo of a change, a button of a note as the caller that wrote it.
	Call func(ctx context.Context, call gateway.Call) (registry.Result, error)
	// FailedRuns are the open failed runs of a project, of every one for ""; FailingChecks its failing checks of
	// health the owner has not read.
	FailedRuns    func(ctx context.Context, act registry.Actor, project string) ([]process.FailedRun, error)
	FailingChecks func(ctx context.Context, act registry.Actor, project string) ([]health.FailingCheck, error)
	// Waiting are how many things wait for the owner, by project, as the menu counts them.
	Waiting func(ctx context.Context, act registry.Actor) (map[string]int64, error)
	// Langs are the languages a push of a process speaks and a reader reads it in.
	Langs Langs
	// Origins are the addresses deck signs the owner in at, those of -public first.
	Origins func() []auth.Origin

	pushMu, keyMu sync.Mutex
}

// Commands are the commands of the feed, notes, pushes and speech to text.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.feedCommands(), s.notifyCommands(), s.pushCommands(), s.voiceCommands())
}

// Told writes deck's note in the feed of the master of a workspace, in the caller's transaction.
func (s *Service) Told(ctx context.Context, q *db.Queries, workspace int64, text string) error {
	m, err := access.Master(ctx, q, workspace)
	if err != nil {
		return err
	}
	return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: m.ID, Text: text})
}

// Noted lists a change of a document by someone other than the owner in an enabled project, with its undo; a manifest's
// change goes back alone, later ones kept. what is the text without who made it, as a line of a run counts it.
func (s *Service) Noted(ctx context.Context, q *db.Queries, act registry.Actor, projectID int64, prev db.Document, n int64, text, what, reason string) error {
	if act.Kind == registry.Owner {
		return nil
	}
	p, err := q.GetProject(ctx, projectID)
	if err != nil || p.Status != store.ProjectEnabled {
		return err
	}
	if reason != "" {
		text += ": " + reason
	}
	row := db.AddFeedParams{CreatedAt: store.Time(s.St.Now()), WorkspaceID: p.WorkspaceID, ProjectID: p.ID, Author: act.Author(), Text: text, Actions: "[]",
		Params: "{}", DocumentID: store.ID(prev.ID), Revision: n, ProcessID: store.ID(act.ProcessID), What: what}
	switch {
	case prev.Current != 0 && prev.Kind == docs.KindManifest:
		// spec: GATE-008
		params, _ := json.Marshal(map[string]any{"project": p.Name, "undo": n, "reason": "undo a change made without the owner"})
		row.DocumentID, row.Command, row.Params = sql.NullInt64{}, registry.Deck("manifest_save"), string(params)
	case prev.Current != 0:
		params, _ := json.Marshal(map[string]any{"document": prev.ID, "revision": prev.Current, "if_revision": n,
			"reason": "undo a change made without the owner"})
		row.Command, row.Params = registry.Deck("document_revert"), string(params)
	}
	return store.AddChange(ctx, q, row)
}

type feedListIn struct {
	Project string `type:"project" opt:"" desc:"Project name; every project without one"`
	Kind    string `opt:"" enum:"note|change|failure" desc:"Only notes written with owner_notify, only changes made without the owner, or only the open failures"`
	Limit   int64  `opt:"" desc:"At most this many, newest first"`
	Unread  bool   `opt:"" desc:"Only the notes and changes not marked read"`
	Lang    string `opt:"" desc:"Language of the sentences of deck, such as ru; English without one"`
	// Failures puts the open failures among the lines.
	Failures bool `opt:"" desc:"With the open failures among the lines by their time: failed runs not closed and failing checks not read"`
}

// feedRow is a line of the owner's feed: a note with the screen it opens and its buttons, whose commands carry
// the name of the project, or a change made without the owner, which can be undone once when it has an undo.
type feedView struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Project string `json:"project"`
	// Module is the title of the project's module in the owner's language.
	Module string `json:"module,omitempty"`
	Author string `json:"author"`
	Text   string `json:"text"`
	Screen string `json:"screen"`
	Record int64  `json:"record"`
	// DeckScreen is a Screen of deck rather than of the project.
	DeckScreen bool             `json:"deck_screen"`
	Buttons    []manifest.Press `json:"buttons"`
	CanUndo    bool             `json:"can_undo"`
	Undone     bool             `json:"undone"`
	// Read is a note or change the owner marked read; CanRead one they still may.
	Read      bool   `json:"read"`
	CanRead   bool   `json:"can_read"`
	CreatedAt string `json:"created_at"`
	// Repeats is how many times deck told the same unread note, or how many open failures of its command a failure is.
	Repeats int64 `json:"repeats"`
	// Cause is what the note is about; Parts are the notes of that cause of the day, its own first, and Projects
	// the projects they came from, each once, Modules their titles.
	Cause    string     `json:"cause,omitempty"`
	Parts    []notePart `json:"parts,omitempty"`
	Projects []string   `json:"projects,omitempty"`
	Modules  []string   `json:"modules,omitempty"`
	// Open is the button that opens the screen of a note, MarkRead the one that marks it read.
	Open     *manifest.Press `json:"open,omitempty"`
	MarkRead *manifest.Press `json:"mark_read,omitempty"`
	// A failure is no entry of the feed, its id below zero: a failed run with its Process, Error and whether the
	// owner may Retry it, or a failing Check, its id by its project and subject.
	Process   int64  `json:"process,omitempty"`
	Error     string `json:"error,omitempty"`
	ErrorType string `json:"error_type,omitempty"`
	Retry     bool   `json:"retry,omitempty"`
	Check     string `json:"check,omitempty"`
	// A failing check gives what its buttons need: whether it checks itself again, the model of its work with the
	// models that could do it, and the trigger of its command.
	SelfCheck bool     `json:"self_check,omitempty"`
	Role      string   `json:"role,omitempty"`
	Command   string   `json:"command,omitempty"`
	Model     string   `json:"model,omitempty"`
	Choices   []string `json:"choices,omitempty"`
	// ChoiceGroups are the group of each choice, in its order; ChoiceOptions the choices by the names the owner reads.
	ChoiceGroups  []string          `json:"choice_groups,omitempty"`
	ChoiceOptions []provider.Option `json:"choice_options,omitempty"`
	Trigger       int64             `json:"trigger,omitempty"`
	// Hint is one line of what broke and what to do, or that the master is on it; Running, that the run it would start
	// again runs.
	Hint    string `json:"hint,omitempty"`
	Running bool   `json:"running,omitempty"`
	// OnIt says a run of the master that took the failure works on it; SignIn that it waits for a sign-in instead.
	OnIt   bool `json:"on_it,omitempty"`
	SignIn bool `json:"sign_in,omitempty"`
}

// FeedFailure is the kind of a failure among the lines of the feed.
const FeedFailure = "failure"

// deckText is the text of a line of the feed in the owner's words, Deki by its name, when deck wrote it: a change
// made without the owner or a note of deck; a note of a module or the master is theirs as they wrote it.
func deckText(named func(map[string]string, string) string, ws map[string]string, kind, author, text string) string {
	if kind == store.FeedChange || author == "deck" {
		return named(ws, manifest.TrText(ws, text))
	}
	return text
}

// notePart is a note of a cause another one of the day took in: its project with its module's title, who wrote it and what.
type notePart struct {
	Project string `json:"project"`
	Module  string `json:"module"`
	Author  string `json:"author"`
	Text    string `json:"text"`
}

// parts fills in the notes of the cause of f, its own first, and their projects with their titles.
func (r *feedView) parts(f db.Feed, names map[int64]string, ws map[string]string, named func(map[string]string, string) string, titled func(string) string) {
	var more []struct {
		ProjectID int64  `json:"project_id"`
		Author    string `json:"author"`
		Text      string `json:"text"`
	}
	_ = json.Unmarshal([]byte(f.Parts), &more)
	r.Parts = []notePart{{Project: r.Project, Module: r.Module, Author: r.Author, Text: r.Text}}
	for _, m := range more {
		r.Parts = append(r.Parts, notePart{Project: names[m.ProjectID], Module: titled(names[m.ProjectID]), Author: m.Author,
			Text: deckText(named, ws, store.FeedNote, m.Author, m.Text)})
	}
	for _, p := range r.Parts {
		if !slices.Contains(r.Projects, p.Project) {
			r.Projects, r.Modules = append(r.Projects, p.Project), append(r.Modules, p.Module)
		}
	}
}

func (s *Service) feedList(ctx context.Context, act registry.Actor, in feedListIn) ([]feedView, error) {
	pid, err := access.Filter(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	titled, named := s.titles(act.Workspace), settings.Named(ctx, s.St.Q, act.Workspace)
	if in.Kind == FeedFailure {
		fails, err := s.failures(ctx, act, in)
		slices.SortStableFunc(fails, func(a, b feedView) int { return strings.Compare(b.CreatedAt, a.CreatedAt) })
		for i := range fails {
			fails[i].Module = titled(ctx, fails[i].Project)
		}
		return append([]feedView{}, fails...), err
	}
	unread := int64(0)
	if in.Unread {
		unread = 1
	}
	rows, err := s.St.Q.ListFeed(ctx, db.ListFeedParams{WorkspaceID: act.Workspace, ProjectID: pid, Kind: in.Kind,
		Unread: unread, Lim: registry.Limit(in.Limit, 50, 500)})
	if err != nil {
		return nil, err
	}
	names, err := access.Names(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	langs := map[int64]map[string]string{}
	mans := map[int64]*manifest.Manifest{}
	out := make([]feedView, 0, len(rows))
	for _, f := range rows {
		ws, ok := langs[f.ProcessID.Int64]
		if !ok {
			ws = words.In(s.Langs.LangOf(ctx, act.Workspace, f.ProcessID.Int64))
			langs[f.ProcessID.Int64] = ws
		}
		r := feedView{ID: f.ID, Kind: f.Kind, Project: names[f.ProjectID], Author: f.Author, Text: deckText(named, ws, f.Kind, f.Author, f.Text), Screen: f.Screen,
			Record: f.RecordID.Int64, Buttons: []manifest.Press{}, CanUndo: f.Command != "" && !f.UndoneAt.Valid, Undone: f.UndoneAt.Valid,
			Read: f.ReadAt.Valid, CanRead: f.Kind != FeedFailure && !f.ReadAt.Valid, CreatedAt: f.CreatedAt, Repeats: f.Repeats}
		r.Module = titled(ctx, r.Project)
		if f.Cause != "" {
			r.Cause = f.Cause
			r.parts(f, names, ws, named, func(p string) string { return titled(ctx, p) })
		}
		if f.Kind == store.FeedChange && f.Repeats > 1 {
			parts, undo, err := process.ChangeLine(ctx, s.St.Q, f)
			if err != nil {
				return nil, err
			}
			for i, p := range parts {
				parts[i] = named(ws, manifest.TrText(ws, p))
			}
			r.Text, r.CanUndo = strings.Join(parts, "; "), undo && !f.UndoneAt.Valid
		}
		r.Screen, r.DeckScreen = strings.CutPrefix(r.Screen, DeckPrefix)
		if r.Screen != "" {
			r.Open = manifest.Open(r.Screen, r.Record)
			if !r.DeckScreen {
				r.Open.Project = r.Project
			}
		}
		if r.CanRead {
			r.MarkRead = manifest.Call("mark_read", registry.Deck("feed_mark_read"), map[string]any{"entry": r.ID})
		}
		_ = json.Unmarshal([]byte(f.Actions), &r.Buttons)
		for i, b := range r.Buttons {
			// A note of deck carries deck's own commands and words; a module's, the commands of its project.
			if f.Author == "deck" && registry.IsBuiltin(b.Command) {
				r.Buttons[i].Label = manifest.TrText(ws, b.Label)
				continue
			}
			if f.Author != registry.Owner {
				m, ok := mans[f.ProjectID]
				if !ok {
					if p, err := s.St.Q.GetProject(ctx, f.ProjectID); err == nil {
						m, _ = docs.Manifest(ctx, s.St.Q, p)
					}
					mans[f.ProjectID] = m
				}
				if r.Buttons[i] = outward(r.Buttons[i], m, s.Langs.LangOf(ctx, act.Workspace, f.ProcessID.Int64), f.ID, i); registry.IsBuiltin(r.Buttons[i].Command) {
					continue
				}
			}
			r.Buttons[i].Command = r.Project + "." + b.Command
		}
		out = append(out, r)
	}
	if in.Failures {
		fails, err := s.failures(ctx, act, in)
		if err != nil {
			return nil, err
		}
		for i := range fails {
			fails[i].Module = titled(ctx, fails[i].Project)
		}
		out = append(out, fails...)
		slices.SortStableFunc(out, func(a, b feedView) int { return strings.Compare(b.CreatedAt, a.CreatedAt) })
		if lim := int(registry.Limit(in.Limit, 50, 500)); len(out) > lim {
			out = out[:lim]
		}
	}
	return out, nil
}

// titles gives the title of a project's module in the language of the read, its name when it has none, Deki by its
// name for deck's own, each read once.
func (s *Service) titles(workspace int64) func(ctx context.Context, project string) string {
	seen := map[string]string{}
	return func(ctx context.Context, project string) string {
		if t, ok := seen[project]; ok || project == "" {
			return t
		}
		t, lang := project, registry.Lang(ctx)
		if p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: project}); err == nil && p.Builtin == 1 {
			ws := words.In(lang)
			t = settings.Named(ctx, s.St.Q, workspace)(ws, manifest.Tr(ws, "Deki"))
		} else if err == nil {
			if m, _ := docs.Manifest(ctx, s.St.Q, p); m != nil {
				t, _, _ = manifest.Nav(project, m, manifest.Words(words.In(lang), m, lang))
			}
		}
		seen[project] = t
		return t
	}
}

// failures are the open failures as lines of the feed: the failed runs by command, as the one read gives them, and
// the failing checks of health not read.
func (s *Service) failures(ctx context.Context, act registry.Actor, in feedListIn) ([]feedView, error) {
	runs, err := s.FailedRuns(ctx, act, in.Project)
	if err != nil {
		return nil, err
	}
	checks, err := s.FailingChecks(ctx, act, in.Project)
	if err != nil {
		return nil, err
	}
	var open []db.Process
	if len(runs)+len(checks) > 0 {
		if open, err = s.St.Q.ListOpenProcesses(ctx, db.ListOpenProcessesParams{WorkspaceID: act.Workspace}); err != nil {
			return nil, err
		}
	}
	ws, named := words.In(registry.Lang(ctx)), settings.Named(ctx, s.St.Q, act.Workspace)
	var out []feedView
	for _, p := range runs {
		text := cmp.Or(p.Title, p.Command)
		if p.RecordTitle != "" {
			text += " · " + p.RecordTitle
		}
		v := feedView{ID: -p.ID, Kind: FeedFailure, Project: p.Project, Author: "deck", Text: text, Buttons: []manifest.Press{},
			CreatedAt: p.FinishedAt, Process: p.ID, Error: p.Error, ErrorType: p.ErrorType, Retry: p.Retry, Repeats: p.Repeats,
			Open: manifest.Open("process", p.ID), Hint: failedRunHint(p.ErrorType), OnIt: p.OnIt, SignIn: p.SignIn}
		switch {
		case p.OnIt:
			v.Hint = "Deki is on it"
		case p.SignIn:
			v.Hint = "Deki would look at it, but waits for a sign-in"
		}
		if row, err := s.St.Q.GetProcess(ctx, p.ID); err == nil {
			v.Running = slices.ContainsFunc(open, func(o db.Process) bool {
				return o.ProjectID == row.ProjectID && o.Command == row.Command && sameWork(o.Input, row.Input)
			})
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		v.Hint = named(ws, manifest.TrText(ws, v.Hint))
		out = append(out, v)
	}
	for _, c := range checks {
		h := fnv.New32a()
		h.Write([]byte(c.Project + "\x00" + c.Subject))
		out = append(out, feedView{ID: -(int64(1)<<40 + int64(h.Sum32())), Kind: FeedFailure, Project: c.Project, Author: "deck",
			Text: named(ws, manifest.TrText(ws, failingCheck(c.Kind, c.Subject, c.Title))), Buttons: []manifest.Press{}, CreatedAt: c.UpdatedAt,
			Error: c.Error, Check: c.Subject, DeckScreen: true, SelfCheck: c.SelfCheck, Role: c.Role, Command: c.Command,
			Model: c.Model, Choices: c.Choices, ChoiceGroups: c.ChoiceGroups, ChoiceOptions: options(c.Choices, c.ChoiceLabels), Trigger: c.Trigger,
			Open:    manifest.Open("settings", 0).With(map[string]any{"tab": "Health"}),
			Hint:    named(ws, manifest.TrText(ws, checkHint(c.Kind))),
			Running: c.Trigger != 0 && slices.ContainsFunc(open, func(o db.Process) bool { return o.TriggerID.Int64 == c.Trigger })})
	}
	return out, nil
}

// sameWork says whether two inputs start the same work: the same record when the first names one, else the same input.
func sameWork(a, b string) bool {
	var ra, rb struct{ Record json.RawMessage }
	if json.Unmarshal([]byte(b), &rb) == nil && len(rb.Record) > 0 && string(rb.Record) != "null" {
		return json.Unmarshal([]byte(a), &ra) == nil && string(ra.Record) == string(rb.Record)
	}
	return a == b
}

// runHints say what broke and what to do by the type of a failure.
var runHints = map[string]string{
	fault.ModelLimit:       "The model hit its limit: wait until it resets, or change the model",
	fault.ModelUnavailable: "The model did not answer: check it again, or change the model",
	fault.ModelLogin:       "The sign-in of the model ended: sign in again in Models",
	fault.AgentLoop:        "The agent went round in circles: run it again, or change the model",
	fault.AgentLeft:        "The agent stopped before its result: run it again",
	fault.DeckRestart:      "deck restarted during the run: run it again",
	fault.DeckInternal:     "deck failed inside: run it again",
	fault.DeckStopped:      "deck stopped the run, as its work was gone or taken",
	fault.Timeout:          "The run took too long: run it again, or ask Deki to look",
	fault.ScriptFailed:     "The module's script failed: ask Deki to look",
	fault.ResultInvalid:    "The result came in a wrong shape: ask Deki to look",
	fault.TaskFailed:       "The work could not be done, see why: run it again or ask Deki",
	fault.InputInvalid:     "The run got a wrong input: ask Deki to look",
	fault.ProgramMissing:   "A program the work needs is missing: ask Deki to set it up",
	fault.RightsDenied:     "A right was not given: give it in Rights, then run it again",
	fault.Network:          "The internet did not answer: run it again later",
	fault.ToolStatus:       "The service of a tool answered with an error: ask Deki to look",
	fault.Killed:           "Something outside deck stopped the program: run it again",
	fault.Stopped:          "You stopped it",
}

// failedRunHint is the hint of a failed run by the type of its failure.
func failedRunHint(errorType string) string {
	return cmp.Or(runHints[errorType], "The run failed: run it again")
}

// checkHint says what to do about a failing check by its kind.
func checkHint(kind string) string {
	switch kind {
	case "provider", "model":
		return "Check it again, or change the model"
	case "agent":
		return "See its sign-in in Models"
	case "trigger":
		return "Run it again"
	case "secret":
		return "Set it"
	case health.OfUndo:
		return "Return the document from its history"
	case health.OfScreen:
		return "Open the screen: the block says what to do"
	}
	return "See the details, or ask Deki"
}

// failingCheck says what a failing check means for the owner by its kind, naming what it checks.
func failingCheck(kind, subject, title string) string {
	switch kind {
	case "provider", "model":
		return fmt.Sprintf("The model %s does not answer", title)
	case "agent":
		return fmt.Sprintf("The agent %s does not work", title)
	case "command":
		return fmt.Sprintf("%s cannot run", title)
	case "trigger":
		return fmt.Sprintf("The schedule of %s did not start", title)
	case "secret":
		return fmt.Sprintf("The secret %s is not set", title)
	case health.OfUndo:
		return fmt.Sprintf("An undo of a change of %s failed", title)
	case health.OfScreen:
		return fmt.Sprintf("A block of the screen %s is broken", title)
	}
	return fmt.Sprintf("The check %s fails", subject)
}

type feedUndoIn struct {
	Entry int64 `desc:"Id of a change in the feed"`
}

// feedUndo runs the undo of a line of changes as the owner, the last change first, unless a document has changed
// since; a document changed more than once in the line goes back once, to before the first change.
func (s *Service) feedUndo(ctx context.Context, act registry.Actor, in feedUndoIn) (any, error) {
	r, err := s.St.Q.GetFeed(ctx, in.Entry)
	if err != nil || r.WorkspaceID != act.Workspace || r.Kind != store.FeedChange || r.LineID.Valid {
		return nil, registry.NotFound("no change %d", in.Entry)
	}
	_, undoable, err := store.Line(ctx, s.St.Q, r)
	switch {
	case err != nil:
		return nil, err
	case r.UndoneAt.Valid:
		return nil, registry.Conflict("this change is already undone")
	case !undoable:
		return nil, registry.Invalid("this change has no earlier version to return to")
	}
	line, err := s.St.Q.ListChangeLine(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	type undo struct {
		ids    []int64
		call   db.Feed
		params map[string]any
		// gap marks a document that changed between two changes of the line, by the owner or another run.
		gap bool
	}
	var undos []*undo
	byDoc := map[int64]*undo{}
	for _, c := range line {
		if c.UndoneAt.Valid || c.Command == "" {
			continue
		}
		if u := byDoc[c.DocumentID.Int64]; c.DocumentID.Valid && u != nil {
			var from struct{ Revision int64 }
			_ = json.Unmarshal([]byte(c.Params), &from)
			u.gap = u.gap || from.Revision != u.call.Revision
			u.ids, u.call.Revision = append(u.ids, c.ID), c.Revision
			u.params["if_revision"] = c.Revision
			continue
		}
		u := &undo{ids: []int64{c.ID}, call: c}
		if c.DocumentID.Valid {
			_ = json.Unmarshal([]byte(c.Params), &u.params)
			byDoc[c.DocumentID.Int64] = u
		}
		undos = append(undos, u)
	}
	for _, u := range undos {
		if !u.call.DocumentID.Valid {
			continue
		}
		d, err := docs.Get(ctx, s.St.Q, u.call.DocumentID.Int64)
		if err != nil {
			return nil, err
		}
		if d.Current != u.call.Revision || u.gap {
			return nil, registry.Conflict("the document changed after this; return to an earlier version from its history")
		}
	}
	var out any
	for _, u := range slices.Backward(undos) {
		params := json.RawMessage(u.call.Params)
		if u.params != nil {
			params, _ = json.Marshal(u.params)
		}
		if out, err = s.Call(ctx, gateway.Call{Who: act, Command: u.call.Command, Input: params}); err != nil {
			return nil, s.undoFailed(ctx, r, u.call.Command, err)
		}
		if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			for _, id := range u.ids {
				if _, err := q.MarkFeedUndone(ctx, db.MarkFeedUndoneParams{ID: id, Now: store.Time(s.St.Now())}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if _, err := q.MarkFeedUndone(ctx, db.MarkFeedUndoneParams{ID: r.ID, Now: store.Time(s.St.Now())}); err != nil {
			return err
		}
		p, err := q.GetProject(ctx, r.ProjectID)
		if err != nil {
			return err
		}
		return health.Clear(ctx, q, health.Project(p), health.Undo(p.Name))
	})
	return out, err
}

// undoFailed tells the owner of a failed undo call by a deck note and a health row; a Conflict or Invalid does not.
// spec: GATE-017, DGATE-010
func (s *Service) undoFailed(ctx context.Context, r db.Feed, command string, err error) error {
	if st := fault.Status(err); fault.Refusal(err) != nil && (st == http.StatusConflict || st == http.StatusUnprocessableEntity) {
		return err
	}
	why := untrusted.Line(err.Error(), 300)
	if terr := s.St.Tx(context.WithoutCancel(ctx), func(ctx context.Context, q *db.Queries) error {
		p, err := q.GetProject(ctx, r.ProjectID)
		if err != nil {
			return err
		}
		now := s.St.Now()
		if _, err := health.Set(ctx, q, now, health.Project(p), health.Undo(p.Name), health.Error, why); err != nil {
			return err
		}
		_, err = store.AddNote(ctx, q, db.AddFeedParams{CreatedAt: store.Time(now), WorkspaceID: p.WorkspaceID, ProjectID: p.ID,
			Author: "deck", Text: fmt.Sprintf("The undo of %s failed: %s", command, why), Actions: "[]", Params: "{}"})
		return err
	}); terr != nil {
		return errors.Join(err, terr)
	}
	return err
}

type feedMarkReadIn struct {
	Entry int64 `opt:"" desc:"Id of a note or change in the feed"`
	All   bool  `opt:"" desc:"Every unread note and change instead of one, and every open failure no run of the master works on; each stays in the history"`
}

// feedRead marks a note or change of the feed read, or every unread one with the open failures closed.
func (s *Service) feedRead(ctx context.Context, act registry.Actor, in feedMarkReadIn) (any, error) {
	if in.All == (in.Entry != 0) {
		return nil, registry.Invalid("give the entry of one note, or all")
	}
	n, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		if in.All {
			return q.MarkAllFeedRead(ctx, db.MarkAllFeedReadParams{WorkspaceID: act.Workspace, Now: store.Time(s.St.Now())})
		}
		return q.MarkFeedRead(ctx, db.MarkFeedReadParams{ID: in.Entry, WorkspaceID: act.Workspace, Now: store.Time(s.St.Now())})
	})
	if err != nil {
		return nil, err
	}
	if n == 0 && !in.All {
		return nil, registry.NotFound("no unread note %d", in.Entry)
	}
	out := map[string]any{"ok": true, "read": n}
	if !in.All {
		return out, nil
	}
	closed, err := s.closeFailures(ctx, act)
	if err != nil {
		return nil, err
	}
	out["closed"] = closed
	// spec: SCR-023
	out["line"] = fmt.Sprintf(manifest.TrText(words.In(registry.Lang(ctx)), "Notes and changes read: %d; failures closed: %d"), n, closed)
	return registry.Result{Data: out, Line: &registry.Line{Params: fmt.Sprintf(`{"all": true, "read": %d, "closed": %d}`, n, closed)}}, nil
}

// closeFailures closes the open failures as their own buttons do, a failed run by process_dismiss and a failing check
// by health_mark_seen, and leaves those a run of the master works on.
func (s *Service) closeFailures(ctx context.Context, act registry.Actor) (int64, error) {
	fails, err := s.failures(ctx, act, feedListIn{})
	if err != nil {
		return 0, err
	}
	var n int64
	for _, f := range fails {
		var call gateway.Call
		switch {
		case f.OnIt:
			continue
		case f.Process != 0:
			call = gateway.Call{Who: act, Command: registry.Deck("process_dismiss"), Input: json.RawMessage(fmt.Sprintf(`{"process": %d}`, f.Process))}
		default:
			in := map[string]any{"subject": f.Check}
			if f.Project != "" {
				in["project"] = f.Project
			}
			raw, _ := json.Marshal(in)
			call = gateway.Call{Who: act, Command: registry.Deck("health_mark_seen"), Input: raw}
		}
		// A refusal is a failure closed since it was listed.
		if _, err := s.Call(ctx, call); fault.Refusal(err) != nil {
			continue
		} else if err != nil {
			return n, err
		}
		n += max(1, f.Repeats)
	}
	return n, nil
}

func (s *Service) feedCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("feed_list", "Feed",
			"Lists the owner's feed, newest first: notes written with owner_notify, with the screen each opens and its buttons, changes made without the owner, with whether they can be undone, and with failures the open failures.",
			registry.OwnerSide, s.feedList).Brief("id", "text", "read").On(events.Feed, events.Processes, events.Asks, events.Projects, events.Documents, events.Health, events.Secrets, events.Models, events.Assignments, events.Triggers, events.Settings),
		registry.Def("feed_undo", "Undo",
			"Undoes a change made without the owner, unless the document changed since.",
			registry.OwnerOnly, s.feedUndo).Stays(),
		registry.Def("feed_mark_read", "Mark read",
			"Marks a note of the feed read; with all, reads every unread note and change and closes the open failures but those the master is on.",
			registry.OwnerOnly, s.feedRead).Stays(),
	}
}

// Langs are the languages of what a process says.
type Langs interface {
	// Gives is the language a push of a process speaks, that of its topic or of the settings.
	Gives(ctx context.Context, workspace, process int64) string
	// LangOf is the language a reader reads a row of a process in.
	LangOf(ctx context.Context, workspace, process int64) string
}

// options are values with their labels, a value its own label where none is given.
func options(values, labels []string) []provider.Option {
	out := make([]provider.Option, len(values))
	for i, v := range values {
		out[i] = provider.Option{Value: v, Label: v}
		if i < len(labels) {
			out[i].Label = labels[i]
		}
	}
	return out
}
