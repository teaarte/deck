package process

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/trigger"
	"deck2/internal/untrusted"
)

// Started is what a call that starts a process gives back; Running is a process of the same call that was going
// already, which the call joined.
type Started struct {
	Process int64 `json:"process"`
	Running bool  `json:"running,omitempty"`
	// Note tells a turn that called the same work again what to do with the one going.
	Note string `json:"note,omitempty"`
}

func (s Started) Effect() (registry.Effect, int64) { return registry.Started, s.Process }

// Origin is who started a process: the process that called or triggered it, the trigger, the retry key;
// Trial asks for a trial run, which processes of a draft and children of a trial run always are.
type Origin struct {
	// Owners is a process that answers the owner's own word, such as a reply of the master: what it starts
	// counts as started by the owner.
	Owners  bool
	Parent  int64
	Trigger int64
	// Confirmed is a call of the trigger the owner said yes to; its schedule checks do not apply.
	Confirmed bool
	// Now is a run of the trigger by Run now, beside its schedule.
	Now   bool
	Key   string
	Trial bool
	// Alone is a trial of only this command: the commands after it do not start.
	Alone bool
	// Session is an existing session the agent continues, by resume with Message when Resume is set.
	Session string
	Resume  bool
	Message Text
	// Note goes into the first prompt of a fresh session, also of one that replaces a lost session.
	Note Text
	// From are where the input of the process came from beside its parent, as a token from outside deck.
	From []Source
	// Files are stored files of the project given to the agent with its first message, as with Give.
	Files []int64
	// Provider starts an agent on this provider rather than the one its assignment picks.
	Provider string
	// Follows is the failed process this one repeats or continues.
	Follows int64
	// Same joins an agent command a turn calls to its process going in the same topic, or to any going of a command
	// that runs one at a time, instead of starting another.
	Same bool
	// Allows are the calls the owner's press named and the yes the owner's start gave, as gateway.Allows keeps them.
	Allows string
	// Own is the owner's own start, which keeps the yes of a work it joins; another call takes it.
	Own bool
	// again is the one run after Follows with the last call that came for its record while it ran.
	again bool
	// closes is the process Follows the start hands the work on from, closed in the same transaction.
	closes *closing
}

// chainOf is the commands of the chain that ends in p, from its first: "a → b → c".
func chainOf(ctx context.Context, q *db.Queries, p db.Process) (string, error) {
	names := []string{p.Command}
	for p.ParentID.Valid && len(names) <= 3*MaxDepth {
		var err error
		if p, err = q.GetProcess(ctx, p.ParentID.Int64); err != nil {
			return "", err
		}
		names = append(names, p.Command)
	}
	slices.Reverse(names)
	return strings.Join(names, " → "), nil
}

func (r *Runner) ceilingOf(m *manifest.Manifest, cmd *manifest.Command) time.Duration {
	if cmd.TimeoutMinutes > 0 {
		return time.Duration(cmd.TimeoutMinutes) * time.Minute
	}
	if cmd.Executor.Type == KindModel && cmd.Executor.Kind == "video" {
		return Ceiling
	}
	if cmd.Executor.Type == KindTool || cmd.Executor.Type == KindModel {
		return ScriptCeiling
	}
	if cmd.Executor.Type != KindScript {
		return Ceiling
	}
	if s := m.Script(cmd.Executor.Script); s != nil && s.TimeoutMinutes > 0 {
		return time.Duration(s.TimeoutMinutes) * time.Minute
	}
	return ScriptCeiling
}

// Start runs a command of the manifest revision the caller was authorized against in the background. A key
// of a process still going returns that process; a chain longer than MaxDepth is refused with a warning.
func (r *Runner) Start(ctx context.Context, projectID int64, m *manifest.Manifest, command string, input map[string]any, o Origin) (int64, error) {
	s, err := r.Begin(ctx, projectID, m, command, input, o)
	return s.Process, err
}

// Begin is Start that tells a process it joined, already going, from one it started.
func (r *Runner) Begin(ctx context.Context, projectID int64, m *manifest.Manifest, command string, input map[string]any, o Origin) (Started, error) {
	proj, err := r.st.Q.GetProject(ctx, projectID)
	if err != nil {
		return Started{}, err
	}
	cmd := m.Command(command)
	if cmd == nil {
		return Started{}, fmt.Errorf("project %q has no command %q", proj.Name, command)
	}
	at, err := r.placement(ctx, projectID, m, cmd, input, o)
	if err != nil {
		return Started{}, err
	}
	if input == nil {
		input = map[string]any{}
	}
	in, _ := json.Marshal(input)
	a := &admitted{in: in, input: input}
	if o.closes != nil {
		// The process it hands on from is taken only now, so a stop before the start wins.
		if o.closes.owned = r.own(o.closes.process); !o.closes.owned {
			return Started{}, errNotRunning
		}
	}
	if err := r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := r.admitIn(ctx, q, proj, m, cmd, command, at, a, o); err != nil || a.refused != nil {
			return err
		}
		if o.again && at.kind == KindAgent && a.p.ID != 0 {
			// What the agent before did not hear goes on with its run again, before that run can end.
			var err error
			a.moved, err = r.passOnIn(ctx, q, o.Follows, a.p.ID, lastJoined(ctx, q, o.Follows))
			return err
		}
		if o.closes == nil {
			return nil
		}
		return r.closeIn(ctx, q, o.closes, a.p.ID)
	}); err != nil {
		return Started{}, err
	}
	id, err := r.launch(ctx, projectID, m, cmd, at, a, o)
	if err == nil && a.moved {
		_ = r.Deliver(context.WithoutCancel(ctx), id)
	}
	return Started{Process: id, Running: a.reused && id != 0, Note: a.same}, err
}

// placed is where a command runs: its kind, the provider of an agent, its session and folder.
type placed struct{ kind, provider, session, folder string }

// placement finds where a command of a project runs and checks what it needs is there.
func (r *Runner) placement(ctx context.Context, projectID int64, m *manifest.Manifest, cmd *manifest.Command, input map[string]any, o Origin) (placed, error) {
	at := placed{kind: cmd.Executor.Type, session: uuid.NewString()}
	switch at.kind {
	case KindAgent:
		var pv provider.Provider
		var err error
		if o.Provider == "" {
			pv, err = r.deps.Router.Pick(ctx, projectID, cmd, namedModel(cmd, input))
		} else {
			if pv, err = r.deps.Router.Named(ctx, projectID, o.Provider); err == nil {
				if missing := pv.Caps().Missing(cmd.Requires); len(missing) > 0 {
					err = registry.Invalid("provider %s lacks %s for %s", o.Provider, strings.Join(missing, ", "), cmd.Name)
				}
			}
		}
		if err != nil {
			return at, err
		}
		at.provider = pv.Name()
		if _, err := r.commandBody(ctx, projectID, cmd); err != nil {
			return at, err
		}
		if _, err := r.deps.Brief.Skills(ctx, projectID, cmd.Executor.Skills); err != nil {
			return at, err
		}
		if o.Session != "" {
			at.session = o.Session
		}
		if !cmd.Executor.Folder.IsZero() {
			if err := r.holdsFolder(ctx, projectID, m, cmd); err != nil {
				return at, err
			}
			if at.folder, err = r.deps.Places.Folder(ctx, projectID, cmd.Executor.Folder, at.provider); err != nil {
				return at, err
			}
		}
	case KindScript:
		if _, err := r.scriptSource(ctx, projectID, m, cmd); err != nil {
			return at, err
		}
		at.session = ""
	case KindTool:
		at.session = ""
	case KindModel:
		if _, err := r.commandBody(ctx, projectID, cmd); err != nil {
			return at, err
		}
		at.session = ""
	default:
		return at, registry.Invalid("%s executors are not available yet", at.kind)
	}
	return at, nil
}

// namedModel is the model a field of format model of the input names, empty for none.
// spec: MST-033
func namedModel(cmd *manifest.Command, input map[string]any) string {
	for _, f := range manifest.ObjectOf(cmd.Input).Format("model") {
		if s, _ := input[f].(string); strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// holdsFolder refuses an agent a folder of its project its module does not hold the right files on.
func (r *Runner) holdsFolder(ctx context.Context, projectID int64, m *manifest.Manifest, cmd *manifest.Command) error {
	g, err := docs.Grants(ctx, r.st.Q, projectID)
	if err != nil {
		return err
	}
	n := registry.Need{Right: manifest.Files, Subject: cmp.Or(cmd.Executor.Folder.Name, "*")}
	if !m.Holds(g, n) {
		return registry.Refuse("%s works in the folder %s, but its module does not hold the right files on it: it declares it in rights, and the owner grants it", cmd.Name, n.Subject)
	}
	return nil
}

// admitted is what the start of a process came to in its transaction: the process, a refusal with its note written,
// a process of the same call already going, and the remark a joined agent hears.
type admitted struct {
	p       db.Process
	refused error
	reused  bool
	same    string
	joined  string
	remark  int64
	in      []byte
	input   map[string]any
	// moved says messages the process before did not hear went on to this one.
	moved bool
}

// admitIn writes the start of a process in a transaction, unless a process of the same call goes already, the call
// joins one for its record, or the chain it would lengthen is too long.
func (r *Runner) admitIn(ctx context.Context, q *db.Queries, proj db.Project, m *manifest.Manifest, cmd *manifest.Command, command string, at placed,
	a *admitted, o Origin) error {
	projectID, trial := proj.ID, o.Trial
	pr, err := q.GetProject(ctx, projectID)
	if err != nil {
		return err
	}
	trial = trial || pr.Status == store.ProjectDraft
	var parent db.Process
	if o.Parent != 0 {
		if parent, err = q.GetProcess(ctx, o.Parent); err != nil {
			return err
		}
		trial = trial || parent.Trial == 1
	}
	// A turn's start leaves a paused module alone; the owner's own starts and the module's own runs pass. spec: CMD-021
	if pr.Paused == 1 && o.Parent != 0 && o.Trigger == 0 && parent.ProjectID != projectID {
		return registry.Refuse("%s was not started: %s", command, access.LeftText(pr))
	}
	if o.Trigger != 0 && !o.Confirmed {
		t, err := q.GetTrigger(ctx, o.Trigger)
		if err != nil {
			return err
		}
		if t.Paused == 1 || pr.Paused == 1 {
			return registry.Invalid("%s was not started: its trigger or project is paused", command)
		}
		if t.Kind == trigger.KindCron && t.NextRunAt.String > store.Time(r.now()) {
			return registry.Invalid("%s was not started: its trigger moved to %s since it was due", command, t.NextRunAt.String)
		}
		if pr.Status == store.ProjectDraft && parent.Trial != 1 {
			return registry.Invalid("%s was not started: project %s is a draft; only a trial run starts its triggers", command, pr.Name)
		}
	}
	// A finish heard again after a crash starts each of its after triggers once.
	if o.Parent != 0 && o.Trigger != 0 {
		old, err := q.FindTriggeredChild(ctx, db.FindTriggeredChildParams{ParentID: store.ID(o.Parent), TriggerID: store.ID(o.Trigger)})
		if err == nil {
			a.p, a.reused = old, true
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if o.Key != "" {
		old, err := q.FindActiveProcess(ctx, db.FindActiveProcessParams{ProjectID: projectID, Command: command, RetryKey: o.Key, Trial: store.Bool(trial)})
		if err == nil && old.ID != o.Follows {
			a.p, a.reused = old, true
			return nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if o.again {
		// The run after takes the last call that came for its record, even one that came as it closed.
		prev, err := q.GetProcess(ctx, o.Follows)
		if err != nil {
			return err
		}
		if fs, err := q.ListFollowers(ctx, store.ID(prev.ID)); err != nil || len(fs) > 0 || prev.Again == "" {
			if err == nil && len(fs) > 0 {
				a.p.ID = fs[0].ID
			}
			a.reused = true
			return err
		}
		a.in = []byte(prev.Again)
		a.input = map[string]any{}
		if err := json.Unmarshal(a.in, &a.input); err != nil {
			return err
		}
	}
	// A call for a record whose process of the command is still going joins it instead of racing it.
	if record := RecordOf(string(a.in)); record != 0 && o.Follows == 0 {
		old, err := q.FindRecordProcess(ctx, db.FindRecordProcessParams{ProjectID: projectID, Command: command, Trial: store.Bool(trial), Record: record})
		mine := false
		if err == nil {
			mine, err = ancestor(ctx, q, o.Parent, old.ID)
		}
		if err == nil && !mine {
			a.p, a.reused = old, true
			if err := bindInput(ctx, q, cmd, projectID, old.ID, a.input); err != nil {
				return err
			}
			if err := joinsYes(ctx, q, old, o); err != nil {
				return err
			}
			if err := q.SetAgain(ctx, db.SetAgainParams{Again: string(a.in), ID: old.ID}); err != nil || at.kind != KindAgent {
				return err
			}
			a.joined = joinText(cmd, a.in, o)
			a.remark, err = q.CreateDeckRemark(ctx, db.CreateDeckRemarkParams{ProcessID: old.ID, Text: a.joined, CreatedAt: r.stamp().String})
			if old.FinishedAt.Valid {
				a.remark = 0
			}
			if err != nil {
				return err
			}
			return inherit(ctx, q, old.ID, o)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if o.Same && o.Key == "" && o.Follows == 0 && at.kind == KindAgent && RecordOf(string(a.in)) == 0 {
		if topic := TopicOf(string(a.in)); topic != 0 || cmd.Runs == manifest.RunsOne {
			old, err := q.FindSameWork(ctx, db.FindSameWorkParams{ProjectID: projectID, Command: command, Trial: store.Bool(trial), Topic: topic})
			mine := false
			if err == nil {
				mine, err = ancestor(ctx, q, o.Parent, old.ID)
			}
			// Another call of a topic goes to the work of the topic as a message; another input of a command that
			// runs one at a time waits its turn.
			if err == nil && !mine && (topic != 0 || old.Input == string(a.in)) {
				a.p, a.reused = old, true
				a.same = fmt.Sprintf("process %d of %s is already going, so deck did not start another", old.ID, command)
				if old.Input == string(a.in) {
					a.same += ". Read what it does with process_chat_get, wait for it with process_get and wait, or call again with a retry_key of your own to run another beside it"
					return nil
				}
				a.same = fmt.Sprintf("process %d of %s is already going in this topic, so deck gave it your call as a message and it does that too. "+
					"Read what it does with process_chat_get or wait for it with process_get and wait", old.ID, command)
				if err := bindInput(ctx, q, cmd, projectID, old.ID, a.input); err != nil {
					return err
				}
				if err := q.SetAgain(ctx, db.SetAgainParams{Again: string(a.in), ID: old.ID}); err != nil {
					return err
				}
				a.joined = topicText(cmd, a.in, o)
				a.remark, err = q.CreateDeckRemark(ctx, db.CreateDeckRemarkParams{ProcessID: old.ID, Text: a.joined, CreatedAt: r.stamp().String})
				if err != nil {
					return err
				}
				if err := joinsYes(ctx, q, old, o); err != nil {
					return err
				}
				return inherit(ctx, q, old.ID, o)
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
	}
	depth := int64(1)
	switch {
	case o.Owners:
		depth = 0
	case o.Parent != 0 && o.Trigger == 0 && at.kind != KindAgent && parent.Kind == KindAgent && parent.ProjectID == projectID:
		depth = max(parent.Depth, 1)
	case o.Parent != 0:
		if depth = parent.Depth + 1; depth > MaxDepth {
			chain, err := chainOf(ctx, q, parent)
			if err != nil {
				return err
			}
			text := fmt.Sprintf("deck stopped a chain of %d steps: %s.%s was not started after %s (process %d).",
				MaxDepth, proj.Name, command, chain, parent.ID)
			a.refused = registry.Refuse("%s was not started: a chain may be at most %d steps long: %s", command, MaxDepth, chain)
			return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(r.now()), ProjectID: proj.ID, Text: text})
		}
	}
	// A call the owner allowed later may come from a trigger its manifest dropped by then.
	t, err := q.GetTrigger(ctx, o.Trigger)
	if errors.Is(err, sql.ErrNoRows) {
		t = db.Trigger{}
	}
	allows := cmp.Or(o.Allows, "[]")
	if o.again || o.closes != nil {
		// The hand-on, and the run again while no other caller joined, go on with what the owner allowed the work.
		prev, err := q.GetProcess(ctx, o.Follows)
		if err != nil {
			return err
		}
		if o.closes != nil || gateway.Owned(prev.Allows) {
			allows = prev.Allows
		}
	}
	a.p, err = q.CreateProcess(ctx, db.CreateProcessParams{Trial: store.Bool(trial), ProjectID: projectID, Command: command, Kind: at.kind, State: StateRunning,
		Provider: at.provider, Input: string(a.in), SessionID: at.session, ParentID: store.ID(o.Parent), Depth: depth,
		TriggerID: store.ID(t.ID), RetryKey: o.Key, CeilingMs: r.ceilingOf(m, cmd).Milliseconds(), ManifestRevision: m.Revision, Folder: at.folder,
		StartNote: o.Note.Body, Alone: store.Bool(o.Alone && trial), StartedAt: store.Time(r.now()), FollowsID: store.ID(o.Follows), Allows: allows, RunNow: store.Bool(o.Now)})
	if err != nil {
		return err
	}
	if err := inherit(ctx, q, a.p.ID, o); err != nil {
		return err
	}
	if t.ID != 0 {
		if err := q.SetTriggerLast(ctx, db.SetTriggerLastParams{LastProcessID: sql.NullInt64{Int64: a.p.ID, Valid: true}, ID: t.ID}); err != nil {
			return err
		}
	}
	// The owner's yes to a slot's call starts its run: the health that it waits for the answer goes.
	if t.Kind == trigger.KindCron && o.Confirmed {
		if err := health.Clear(ctx, q, health.Project(pr), health.Trigger(pr.Name, t.Command)); err != nil {
			return err
		}
	}
	// A cron slot moves with its run, so a crash between them cannot start it twice.
	if t.Kind == trigger.KindCron && !o.Confirmed {
		next, err := trigger.Next(t.Spec, r.now().In(settings.Zone(ctx, q, pr.WorkspaceID)))
		if err != nil {
			return err
		}
		if err := q.SetTriggerNext(ctx, db.SetTriggerNextParams{NextRunAt: sql.NullString{String: next, Valid: true}, ID: t.ID}); err != nil {
			return err
		}
	}
	return bindInput(ctx, q, cmd, projectID, a.p.ID, a.input)
}

// joinsYes takes the yes of the work old from a call that joins it and is not the owner's own start; a yes taken stays
// taken, as the text of that call stays in the work.
func joinsYes(ctx context.Context, q *db.Queries, old db.Process, o Origin) error {
	if allows := gateway.Joined(old.Allows, o.Own); allows != old.Allows {
		return q.SetProcessAllows(ctx, db.SetProcessAllowsParams{Allows: allows, ID: old.ID})
	}
	return nil
}

// inherit marks a process with the untrusted text what it was given carries: its note and message, the input or work
// of a marked process it starts from, the session of a marked process it goes on, files given with it.
func inherit(ctx context.Context, q *db.Queries, id int64, o Origin) error {
	text, from := carried(ctx, q, append(append([]Source{inputOf(o.Parent), workOf(o.Follows)}, o.Note.From...), append(o.Message.From, o.From...)...)...)
	if text == "" && o.Resume && o.Session != "" {
		read, err := q.SessionRead(ctx, db.SessionReadParams{Session: o.Session, ID: id})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		text, from = read.ReadUntrusted, untrusted.FromOf(read.ReadFrom)
	}
	if text == "" && len(o.Files) > 0 {
		text, from = "files given with the message", untrusted.Of(untrusted.File, "")
	}
	return mark(ctx, q, id, untrusted.Cut(text, 500), from)
}

// launch hands the process admitted to its turn, after a joined agent hears its remark and the files of the call
// are given; a process already going is returned as it is.
func (r *Runner) launch(ctx context.Context, projectID int64, m *manifest.Manifest, cmd *manifest.Command, at placed, a *admitted, o Origin) (int64, error) {
	if a.refused != nil {
		return 0, a.refused
	}
	if a.remark != 0 {
		r.join(ctx, a.p.ID, a.remark, a.joined, cmd, a.input)
	}
	if a.reused {
		return a.p.ID, nil
	}
	if len(o.Files) > 0 {
		line, err := r.Give(ctx, a.p.ID, o.Files)
		if err == nil {
			o.Message.Body = strings.TrimSpace(o.Message.Body + "\n\n" + line)
			err = r.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
				return q.SetStartNote(ctx, db.SetStartNoteParams{StartNote: strings.TrimSpace(o.Note.Body + "\n\n" + line), ID: a.p.ID})
			})
		}
		if err != nil {
			r.apply(ctx, a.p.ID, Fail{F: fault.Wrap("give files", err)})
			return a.p.ID, err
		}
	}
	resume := o.Resume && at.kind == KindAgent && o.Session != ""
	r.spawn(turn{process: a.p.ID, project: projectID, m: m, cmd: cmd, input: string(a.in), session: at.session, resume: resume, message: o.Message.Body})
	return a.p.ID, nil
}

// ancestor reports whether process id is of or one of the processes that started it, so a helper's call does not
// join the run that waits for it.
func ancestor(ctx context.Context, q *db.Queries, of, id int64) (bool, error) {
	for range 2*MaxDepth + 2 {
		if of == 0 {
			return false, nil
		}
		if of == id {
			return true, nil
		}
		p, err := q.GetProcess(ctx, of)
		if err != nil {
			return false, err
		}
		of = p.ParentID.Int64
	}
	return false, nil
}

// scriptSource is the current text of the script a command runs.
func (r *Runner) scriptSource(ctx context.Context, projectID int64, m *manifest.Manifest, cmd *manifest.Command) (string, error) {
	s := m.Script(cmd.Executor.Script)
	src, err := r.deps.Brief.Text(ctx, projectID, "script", s.File)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(src) == "" {
		return "", registry.Invalid("script file %q of %s is missing, empty or not a script document", s.File, cmd.Name)
	}
	return src, nil
}

func (r *Runner) commandBody(ctx context.Context, projectID int64, cmd *manifest.Command) (string, error) {
	if cmd.Executor.PromptFile == "" {
		return cmd.Executor.Prompt, nil
	}
	body, err := r.deps.Brief.Text(ctx, projectID, "", cmd.Executor.PromptFile)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(body) == "" {
		return "", registry.Invalid("prompt file %q of %s is missing or empty", cmd.Executor.PromptFile, cmd.Name)
	}
	return body, nil
}
