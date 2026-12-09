package processes

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"deck2/internal/access"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/trigger"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// origin gives the page of a run its title, the title of its command, and what started it in the owner's words.
func (s *Service) origin(ctx context.Context, act registry.Actor, p db.Process, project string, v *processView) {
	ws := words.In(registry.Lang(ctx))
	tr := func(phrase string) string { return manifest.Tr(ws, phrase) }
	title := func(command string) string {
		if c, err := s.Lookup(ctx, act.Workspace, project+"."+command); err == nil {
			return cmp.Or(c.Tr(ws, registry.Lang(ctx), c.Title), command)
		}
		return command
	}
	v.Title = title(p.Command)
	if p.FollowsID.Valid {
		v.StartedBy = tr("In place of an earlier run that did not work")
		return
	}
	if p.TriggerID.Valid {
		if t, err := s.St.Q.GetTrigger(ctx, p.TriggerID.Int64); err == nil && t.Kind == trigger.KindAfter {
			v.StartedBy = fmt.Sprintf(tr("After %s"), title(t.Spec))
		} else {
			v.StartedBy = tr("Its schedule")
		}
		return
	}
	if p.ParentID.Valid {
		if parent, err := s.St.Q.GetProcess(ctx, p.ParentID.Int64); err == nil {
			v.StartedBy = fmt.Sprintf(tr("The work %s"), title(parent.Command))
		}
		return
	}
	if t, err := s.St.Q.TopicOfProcess(ctx, p.ID); err == nil {
		v.StartedBy = fmt.Sprintf(tr("The chat %s"), untrusted.Line(t.Title, 120))
	}
}

// terminal is how the owner goes on with the session of an agent process in a terminal: the folder of its turn
// and the command of its provider; empty when there is no session to go on with.
func (s *Service) terminal(ctx context.Context, p db.Process) string {
	if p.Kind != process.KindAgent || p.SessionID == "" {
		return ""
	}
	pv, err := s.Named(ctx, p.ProjectID, p.Provider)
	if err != nil {
		return ""
	}
	tm, ok := pv.(provider.Terminal)
	if !ok {
		return ""
	}
	cmd, err := tm.Terminal(p.ProjectID, p.SessionID)
	if err != nil {
		return ""
	}
	dir := p.Folder
	if dir == "" {
		dir = s.Home.RunWork(p.ID)
	}
	if _, err := os.Stat(dir); err != nil {
		return cmd
	}
	return "cd " + provider.Quote(dir) + " && " + cmd
}

type processTellIn struct {
	Process int64    `type:"process" desc:"Process id"`
	Text    string   `type:"text" desc:"The message"`
	Files   []string `type:"file[]" opt:"" desc:"Uploads the owner attaches"`
}

// give puts read-only copies of uploads of a process's project in its input folder and says where, for its message.
func (s *Service) give(ctx context.Context, processID int64, files []string) (string, error) {
	if len(files) == 0 {
		return "", nil
	}
	ids := make([]int64, 0, len(files))
	for _, f := range files {
		id, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			return "", registry.Invalid("a file is the id of an upload: %q", f)
		}
		ids = append(ids, id)
	}
	given, err := s.Runner.Give(ctx, processID, ids)
	if err != nil {
		return "", registry.Invalid("%v", err)
	}
	return given, nil
}

// processTell gives a message to an agent process at work: into its live turn, else with the resume after it; the owner
// tells any process, an agent one its own process started, at any depth. spec: PROC-030
func (s *Service) processTell(ctx context.Context, act registry.Actor, in processTellIn) (any, error) {
	p, err := s.toldProcess(ctx, act, in)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(in.Text)
	switch {
	case text == "" && len(in.Files) == 0:
		return nil, registry.Invalid("the message is empty")
	case p.Kind != process.KindAgent:
		return nil, registry.Invalid("process %d is a %s; only an agent takes a message", p.ID, p.Kind)
	case p.FinishedAt.Valid:
		return nil, registry.Invalid("process %d has finished; send it back with a remark instead", p.ID)
	}
	given, err := s.give(ctx, p.ID, in.Files)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text + "\n\n" + given)
	said := process.Text{Body: "deck: the owner wrote while you work:\n" + text}
	kept := text
	if act.ProcessID != 0 {
		sender, err := s.St.Q.GetProcess(ctx, act.ProcessID)
		if err != nil {
			return nil, err
		}
		who := fmt.Sprintf("process %d (%s), which started this work or one above it,", sender.ID, sender.Command)
		said = process.Text{Body: "deck: " + who + " wrote while you work:\n" + text, From: []process.Source{process.RemarkOf(sender.ID, 0)}}
		kept = "Message from " + who + " while you worked:\n" + text
	}
	// The message is kept as taken before the turn hears it: a turn that ends on it hands it on with the rest.
	remark, err := store.TxGet(s.St, ctx, func(ctx context.Context, q *db.Queries) (int64, error) {
		at := store.Time(s.St.Now())
		if act.ProcessID != 0 {
			return q.CreateProcessRemark(ctx, db.CreateProcessRemarkParams{ProcessID: p.ID, Text: kept, CreatedAt: at, DeliveredAt: sql.NullString{String: at, Valid: true}})
		}
		return q.CreateTakenRemark(ctx, db.CreateTakenRemarkParams{ProcessID: p.ID, Text: kept, CreatedAt: at})
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, registry.Invalid("process %d has finished; send it back with a remark instead", p.ID)
	}
	if err != nil {
		return nil, err
	}
	switch s.Runner.Say(ctx, p.ID, said) {
	case process.Taken:
		return toldResult(act, p, text, "now"), nil
	case process.Unsure:
		return toldResult(act, p, text, "sent; the provider did not confirm it"), nil
	}
	err = s.St.Tx(context.WithoutCancel(ctx), func(ctx context.Context, q *db.Queries) error { return q.ReturnRemark(ctx, remark) })
	if err != nil {
		return nil, err
	}
	_ = s.Runner.Deliver(context.WithoutCancel(ctx), p.ID)
	if now, err := s.St.Q.GetProcess(ctx, p.ID); err == nil && act.ProcessID != 0 && process.Waits(now, process.WaitAnswer) {
		return toldResult(act, p, text, "when the owner answers what it waits for"), nil
	}
	return toldResult(act, p, text, "after the turn"), nil
}

// toldResult is what process_tell gives; an agent's call keeps its journal line with the sender, the receiver and the text.
func toldResult(act registry.Actor, p db.Process, text, delivered string) any {
	out := map[string]any{"process": p.ID, "delivered": delivered}
	if act.ProcessID == 0 {
		return out
	}
	params, _ := json.Marshal(map[string]any{"from": act.ProcessID, "process": p.ID, "text": untrusted.Cut(text, 300)})
	return registry.Result{Data: out, Line: &registry.Line{Params: string(params), Project: p.ProjectID}}
}

// toldProcess is the process a call of process_tell may reach: any of the owner's, of an agent one its process started,
// or one an earlier process of its project started when it holds the right modules on that one's module.
func (s *Service) toldProcess(ctx context.Context, act registry.Actor, in processTellIn) (db.Process, error) {
	if act.Kind == registry.Owner {
		return s.ownProcess(ctx, act, in.Process)
	}
	if act.ProcessID == 0 {
		return db.Process{}, registry.Refuse("only the owner or an agent whose process started process %d tells it", in.Process)
	}
	if len(in.Files) > 0 {
		return db.Process{}, registry.Invalid("only the owner attaches files to a message")
	}
	n, err := s.St.Q.DescendsFrom(ctx, db.DescendsFromParams{ID: in.Process, Ancestor: act.ProcessID})
	if err == nil && n == 0 {
		// A later turn of a project reaches the works an earlier one started: the master's replies are a process a message.
		if n, err = s.St.Q.DescendsFromProject(ctx, db.DescendsFromProjectParams{ID: in.Process, ProjectID: act.ProjectID}); err == nil && n > 0 {
			return s.toldAcross(ctx, act, in.Process)
		}
	}
	if err != nil {
		return db.Process{}, err
	}
	if n == 0 {
		return db.Process{}, registry.Refuse("process %d was not started by your process or one it started", in.Process)
	}
	return s.St.Q.GetProcess(ctx, in.Process)
}

// toldAcross is a process an earlier process of the caller's project started, which the caller tells by its right
// modules on that process's module. spec: GATE-002, PROC-030
func (s *Service) toldAcross(ctx context.Context, act registry.Actor, id int64) (db.Process, error) {
	p, err := s.St.Q.GetProcess(ctx, id)
	if err != nil {
		return p, err
	}
	proj, err := s.St.Q.GetProject(ctx, p.ProjectID)
	if err != nil {
		return p, err
	}
	if held, err := access.HoldsModules(ctx, s.St.Q, act, proj); err != nil || held {
		return p, err
	}
	return p, registry.Refuse("process %d was not started by your process or one it started but by another of your module; you tell it only by the right modules on %s, which your module does not hold", id, proj.Name)
}

func (s *Service) liveCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("process_tell", "Tell a process",
			"Gives a message to a running agent process: into its turn, else right after it. An agent tells those its own process started, and those an earlier process of its module started where it holds the right modules on theirs.",
			registry.Everyone, s.processTell).Brings(registry.FromDeck).Stays(),
	}
}
