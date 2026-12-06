package asks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"deck2/internal/access"
	"deck2/internal/ask"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type processAsksListIn struct {
	Process int64  `desc:"The process a button of the owner started"`
	Lang    string `opt:"" desc:"Language of the sentences of deck, such as ru; English without one"`
}

// processAsksWait is how long process_asks_list waits for a script or tool to ask or end, processAsksQuiet how long
// after its last ask for one more.
const (
	processAsksWait  = 15 * time.Second
	processAsksQuiet = 2 * time.Second
)

// pressRun is what the run of a press came to for its button: the calls it waits to make, where it stands, its result
// once done and why it failed, in the owner's words.
type pressRun struct {
	Asks   []pressAsk      `json:"asks"`
	State  string          `json:"state"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// processAsks is the run of a press once it ends or asks no more, a few seconds at most, an agent not waited: the calls
// it waits to make or names in its result as {"waiting": <ask>}, to answer at the button, and where it stands.
func (s *Service) processAsks(ctx context.Context, act registry.Actor, in processAsksListIn) (any, error) {
	asks, err := s.pressAsks(ctx, act, in)
	if err != nil {
		return nil, err
	}
	p, err := s.St.Q.GetProcess(ctx, in.Process)
	if err != nil {
		return nil, err
	}
	out := pressRun{Asks: asks, State: p.State}
	if p.State == process.StateDone && json.Valid([]byte(p.Result)) {
		out.Result = json.RawMessage(p.Result)
	}
	if p.Error != "" {
		out.Error = manifest.TrText(words.In(registry.Lang(ctx)), p.Error)
	}
	return out, nil
}

func (s *Service) pressAsks(ctx context.Context, act registry.Actor, in processAsksListIn) ([]pressAsk, error) {
	p, err := s.St.Q.GetProcess(ctx, in.Process)
	if err == nil {
		var pr db.Project
		if pr, err = s.St.Q.GetProject(ctx, p.ProjectID); err == nil && pr.WorkspaceID != act.Workspace {
			err = sql.ErrNoRows
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, registry.NotFound("no process %d", in.Process)
	}
	if err != nil {
		return nil, err
	}
	if p.Kind == process.KindAgent {
		out, _, err := s.asksOf(ctx, act, p.ID, p.ProjectID, registry.Lang(ctx))
		return out, err
	}
	watch, quiet, seen := store.Start(), time.Duration(0), 0
	var out []pressAsk
	err = s.Await(ctx, act.Workspace, []string{events.Asks, events.Processes}, func() (bool, time.Duration, error) {
		var ended bool
		var err error
		now := watch.Elapsed()
		if out, ended, err = s.asksOf(ctx, act, p.ID, p.ProjectID, registry.Lang(ctx)); len(out) != seen {
			quiet, seen = now, len(out)
		}
		if err != nil || ended || now >= processAsksWait || seen > 0 && now-quiet > processAsksQuiet {
			return true, 0, err
		}
		// Asks that stay as they are for the quiet window are all the run makes before it waits.
		if seen > 0 {
			return false, min(quiet+processAsksQuiet+time.Millisecond-now, processAsksWait-now), nil
		}
		return false, processAsksWait - now, nil
	})
	return out, err
}

// pressAsk is a call a pressed button's run waits to make, with the buttons that allow and deny it.
type pressAsk struct {
	askView
	Allow *manifest.Press `json:"allow"`
	Deny  *manifest.Press `json:"deny"`
}

func answer(id int64, verb string) *manifest.Press { return button(id, verb, verb) }

// asksOf are the open calls of a process and of its result, and whether it ended.
func (s *Service) asksOf(ctx context.Context, act registry.Actor, id, project int64, lang string) ([]pressAsk, bool, error) {
	p, err := s.St.Q.GetProcess(ctx, id)
	if err != nil {
		return nil, false, err
	}
	var named []int64
	var res struct {
		Waiting json.RawMessage `json:"waiting"`
	}
	if json.Unmarshal([]byte(p.Result), &res) == nil && json.Unmarshal(res.Waiting, &named) != nil {
		var one int64
		if json.Unmarshal(res.Waiting, &one) == nil && one > 0 {
			named = []int64{one}
		}
	}
	open, err := s.St.Q.ListWorkspaceOpenAsks(ctx, act.Workspace)
	if err != nil {
		return nil, false, err
	}
	names, err := access.Names(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, false, err
	}
	out := []pressAsk{}
	for _, q := range open {
		if q.Kind == ask.KindCall && q.ProjectID.Int64 == project && (q.ProcessID.Int64 == id || slices.Contains(named, q.ID)) {
			lang := s.langOf(ctx, act.Workspace, q.ProcessID.Int64, lang)
			r, err := s.askRow(ctx, q, names, lang)
			if err != nil {
				return nil, false, err
			}
			r = s.said(ctx, q, r, lang, true)
			out = append(out, pressAsk{askView: r, Allow: answer(q.ID, "allow"), Deny: answer(q.ID, "deny")})
		}
	}
	return out, p.FinishedAt.Valid, nil
}

func (s *Service) processAsksCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("process_asks_list", "Asks of a run",
			"Gives what a process the owner started by a button came to once it asks or ends, a few seconds at most: the calls it waits to make and those its result names as {\"waiting\": <ask>}, so the owner answers them at the button, where it stands and why it failed.",
			registry.OwnerOnly, s.processAsks).Stays(),
	}
}
