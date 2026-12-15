// Package processes shows the processes of projects to the owner and the master and lets them stop, send back and
// tell them.
package processes

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
	"deck2/internal/words"
)

// Service keeps the commands of processes.
type Service struct {
	Gateway *gateway.Gateway
	St      *store.Store
	Home    home.Layout
	Runner  *process.Runner
	// Named is the provider a process started on.
	Named func(ctx context.Context, projectID int64, name string) (provider.Provider, error)
	// Lookup is a command of the registry by its full name.
	Lookup func(ctx context.Context, workspace int64, name string) (*registry.Command, error)
	// Works is the work of the commands of a workspace in a language: its model and the models that could take it.
	Works func(ctx context.Context, workspace int64, lang string) func(projectID int64, command string) provider.Work
	// Standing is whether a new start may take a provider (providers.Service.Standing).
	Standing func(ctx context.Context, workspace int64, name string) process.Ready
	// Sign is the field deck signs on a button of command it draws (registry.SignAllows).
	Sign func(command, calls string) string
	// Await waits for a change of topics in a workspace (events.Bus.Await).
	Await func(ctx context.Context, workspace int64, topics []string, check func() (bool, time.Duration, error)) error
	// WhyWaits is why a frozen call waits for the owner in a language (asks.Service.WhyWaits).
	WhyWaits func(ctx context.Context, payload, lang string) string
}

// Commands are the commands of processes.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.processCommands(), s.cockpitCommands(), s.liveCommands(), s.chatCommands())
}

type processView struct {
	ID      int64  `json:"id"`
	Project string `json:"project"`
	// ProjectTitle is its module as the owner reads it: the module's title, Deki for deck's own. spec: SCR-034
	ProjectTitle string `json:"project_title,omitempty"`
	Command      string `json:"command"`
	Kind         string `json:"kind" enum:"agent|script|tool|model"`
	State        string `json:"state" enum:"running|waiting|done|error|interrupted|stopped"`
	// Wait is why a waiting process waits, on what, until when and what its silence comes to.
	Wait   *waitView       `json:"wait,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	// Input is what the process was started with; only process_get gives it.
	Input       json.RawMessage `json:"input,omitempty"`
	NotBySchema bool            `json:"not_by_schema"`
	Trial       bool            `json:"trial,omitempty"`
	Error       string          `json:"error,omitempty"`
	// ErrorType is the type of a failure, of a closed set, and Whose whose it is: model, deck, module, environment,
	// owner; only process_get gives ErrorDetails.
	ErrorType    string `json:"error_type,omitempty"`
	Whose        string `json:"whose,omitempty"`
	ErrorDetails string `json:"error_details,omitempty"`
	// Follows is the failed process this one repeats, continues or fixes; FollowedBy those that do so for this one.
	Follows    int64   `json:"follows,omitempty"`
	FollowedBy []int64 `json:"followed_by,omitempty"`
	// Repeats is how many open failures of its command one row of the failed stands for.
	Repeats    int64  `json:"repeats,omitempty"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
	// SubmittedAt is when the agent handed in the result, which the process keeps whatever comes after.
	SubmittedAt string `json:"submitted_at,omitempty"`
	Parent      int64  `json:"parent,omitempty"`
	Depth       int64  `json:"depth"`
	Trigger     int64  `json:"trigger,omitempty"`
	// RunNow is a run of its trigger by Run now, beside its schedule.
	RunNow   bool   `json:"run_now,omitempty"`
	RetryKey string `json:"retry_key,omitempty"`
	// Empty marks a process that had nothing to do; it shows collapsed in the history.
	Empty       bool   `json:"empty,omitempty"`
	SilentSince string `json:"silent_since,omitempty"`
	// SessionID is the provider's session an agent process goes on in.
	SessionID string `json:"session_id,omitempty"`
	// Silent is an open process whose provider has said nothing for a while.
	Silent   bool   `json:"silent"`
	Folder   string `json:"folder,omitempty"`
	Deadline string `json:"deadline,omitempty"`
	Provider string `json:"provider,omitempty"`
	// Terminal goes on with the session of the process in a terminal.
	Terminal string `json:"terminal,omitempty"`
	// Ask and Question are what an open process waits for the owner to answer; Asking, an ask of it waits for the
	// owner and is not set aside.
	Ask      int64  `json:"ask,omitempty"`
	Asking   bool   `json:"asking,omitempty"`
	Question string `json:"question,omitempty"`
	// HeldBy is the process that holds the folder a waiting one waits for, HeldAsk what that one waits for the owner
	// to answer and HeldUntil the term of its wait.
	HeldBy    int64  `json:"held_by,omitempty"`
	HeldAsk   int64  `json:"held_ask,omitempty"`
	HeldUntil string `json:"held_until,omitempty"`
	// Topic is the title of the chat topic an open reply of the master answers, TopicID its id.
	Topic   string `json:"topic,omitempty"`
	TopicID int64  `json:"topic_id,omitempty"`
	// Marked is that the process read text from outside deck, and Valued that it holds something of value: a turn with
	// both has its ways out only by the owner's once. spec: GATE-040
	Marked bool `json:"marked"`
	Valued bool `json:"valued,omitempty"`
	// Read is the whole chain of where that text came from, Why the same in one line, its first source and the module it
	// last passed through, and Trust the module whose project_trust takes the mark off; only process_get gives them.
	Read  string `json:"read,omitempty"`
	Why   string `json:"why,omitempty"`
	Trust string `json:"trust,omitempty"`
	// WhyWaits is why the first open request of a process waits for the owner, in the owner's words, and WaitsAsk which.
	WhyWaits string `json:"why_waits,omitempty"`
	WaitsAsk int64  `json:"waits_ask,omitempty"`
	// Opens is what an open process holds open: the hosts its box reaches and the CLI whose login it runs on; Marks
	// the same as labels beside its name; Online says it holds any of them open, the one sign Today shows.
	Opens  *process.Opens `json:"opens,omitempty"`
	Marks  []process.Mark `json:"marks,omitempty"`
	Online bool           `json:"online,omitempty"`
	// Models are the models of deck's settings the process called, and CostUSD what they cost, nil when one has no
	// price; SubscriptionUSD is what the calls on a subscription would cost, an estimate out of the money spent.
	Models []string `json:"models,omitempty"`
	// Model is the model that answered its last call. spec: SCR-024
	Model string `json:"model,omitempty"`
	// Speed is how fast its models answered, output tokens a second over its calls that say so; Calls how many.
	Speed float64 `json:"speed,omitempty"`
	Calls int64   `json:"calls,omitempty"`
	// Work is the work of its command now: the model it goes to and those that could take it, for a change of model.
	Work            *provider.Work `json:"work,omitempty"`
	CostUSD         *float64       `json:"cost_usd,omitempty"`
	SubscriptionUSD *float64       `json:"subscription_usd,omitempty"`
	// Record is the record the input field record names, with its title; Since when an open process last started
	// work and Long that it works more than twice as long as its command usually takes.
	Record      int64  `json:"record,omitempty"`
	RecordTitle string `json:"record_title,omitempty"`
	// Title is the title of its command, the way the owner reads it.
	Title string `json:"title,omitempty"`
	// StartedBy says what started it: a schedule, a work, a chat or a run it stands in for; empty when none of them did.
	StartedBy string `json:"started_by,omitempty"`
	Since     string `json:"since,omitempty"`
	Long      bool   `json:"long,omitempty"`
	process.Shown
	// Retry marks a failed process the owner may run again: the owner is among the callers of its command.
	Retry bool `json:"retry,omitempty"`
	// SlotAhead is how many processes wait for an agent slot before one that waits for it.
	SlotAhead *int64 `json:"slot_ahead,omitempty"`
	// Left is what a trial and the processes it started left, and LeftNote what that list does not hold.
	Left     []process.Left `json:"left,omitempty"`
	LeftNote string         `json:"left_note,omitempty"`
	// Hint tells an agent that looked at an open process without a wait how to wait for it.
	Hint string `json:"hint,omitempty"`
}

// waitView is the wait of a process: its reason (answer, sign_in, right, limit, provider, slot, folder, run), the ask,
// provider, folder or run it waits on, its term and what comes at the term: retry, go_on or fail:<type>.
type waitView struct {
	Reason  string `json:"reason" enum:"answer|sign_in|right|limit|provider|slot|folder|run|node"`
	On      string `json:"on,omitempty"`
	Until   string `json:"until,omitempty"`
	Silence string `json:"silence,omitempty"`
}

func msTime(v sql.NullInt64) string {
	if !v.Valid {
		return ""
	}
	return store.Time(time.UnixMilli(v.Int64))
}

func procView(p db.Process, project string) processView {
	v := processView{ID: p.ID, Project: project, Command: p.Command, Kind: p.Kind, State: p.State, NotBySchema: p.NotBySchema == 1, Trial: p.Trial == 1,
		Error: p.Error, ErrorType: p.ErrorType, Whose: fault.Whose(p.ErrorType), Follows: p.FollowsID.Int64, StartedAt: p.StartedAt, FinishedAt: p.FinishedAt.String, SubmittedAt: p.SubmittedAt.String, Parent: p.ParentID.Int64, Depth: p.Depth,
		Trigger: p.TriggerID.Int64, RunNow: p.RunNow == 1, RetryKey: p.RetryKey, Empty: p.State == process.StateDone && p.Result == process.Empty && p.NotBySchema == 0,
		Marked: p.ReadUntrusted != "", Valued: p.HoldsValued == 1,
		SilentSince: msTime(p.SilentSinceMs), SessionID: p.SessionID, Silent: p.SilentSinceMs.Valid, Folder: p.Folder, Deadline: msTime(p.DeadlineMs), Provider: p.Provider}
	if !p.FinishedAt.Valid && p.Opens != "" {
		var o process.Opens
		if json.Unmarshal([]byte(p.Opens), &o) == nil {
			v.Opens, v.Marks = &o, o.Marks()
			v.Online = len(v.Marks) > 0
		}
	}
	if p.State == process.StateWaiting {
		v.Wait = &waitView{Reason: p.WaitReason, On: p.WaitOn, Until: msTime(p.WaitUntilMs), Silence: p.WaitSilence}
	}
	if p.Result != "" {
		if json.Valid([]byte(p.Result)) {
			v.Result = json.RawMessage(p.Result)
		} else {
			v.Result, _ = json.Marshal(p.Result)
		}
	}
	return v
}

type processesListIn struct {
	Project string  `type:"project" opt:"" desc:"Project; without it an agent gets its own, others all"`
	State   string  `opt:"" desc:"Only this state; failed: error, interrupted, off schema"`
	Command string  `opt:"" desc:"Only this command, by its name in the manifest"`
	Open    bool    `opt:"" desc:"Only unfinished ones, oldest first"`
	Limit   int64   `opt:"" desc:"At most this many"`
	Record  int64   `type:"record" opt:"" desc:"Only those whose input record is this one"`
	Topic   int64   `opt:"" desc:"Only the master's replies in this chat topic and their processes"`
	Lang    string  `opt:"" desc:"Language of the state words, such as ru; English by default"`
	Model   string  `opt:"" desc:"Only runs that called this model or account (name or id)"`
	Since   string  `type:"datetime" opt:"" desc:"Started from"`
	Until   string  `type:"datetime" opt:"" desc:"Started before"`
	Cost    float64 `opt:"" desc:"Least paid cost_usd"`
	Sort    string  `opt:"" enum:"started|-started|cost|-cost|model|-model|project|-project|command|-command" desc:"A leading - descends; unknown cost last; newest first without one"`
	Failed  bool    `opt:"" desc:"Open failures of a week (failed or cut by a restart; not trials, closed or made good by a later run of the same record, else input), one row a command, its newest failure with repeats, newest first, retry if the owner may rerun"`
}

func (s *Service) processesList(ctx context.Context, act registry.Actor, in processesListIn) ([]processView, error) {
	pid, runs, err := s.listed(ctx, act, in.Project)
	if err != nil {
		return nil, err
	}
	if runs && (in.Record != 0 || in.Topic != 0) {
		return nil, registry.Invalid("the runs of another project list by state, command and time, not by record or topic")
	}
	since, until, err := period(in.Since, in.Until)
	if err != nil {
		return nil, err
	}
	if (in.Failed || in.Open) && (in.Model != "" || since != "" || until != "") {
		return nil, registry.Invalid("model, since and until filter the history, not the open or failed processes")
	}
	limit := registry.Limit(in.Limit, 50, 500)
	lim := limit
	// A sort or a least cost reads a wider window of the newest, then cuts it to the limit; -started is the read's order.
	if in.Sort != "" && in.Sort != "-started" || in.Cost > 0 {
		lim = 2000
	}
	var ps []db.Process
	switch {
	case in.Failed:
		ps, err = s.St.Q.ListFailedProcesses(ctx, s.failedParams(act, pid, 0, 2000))
	case in.Open:
		ps, err = s.St.Q.ListOpenProcesses(ctx, db.ListOpenProcessesParams{WorkspaceID: act.Workspace, ProjectID: pid, Record: in.Record})
	default:
		var master db.Project
		if in.Topic != 0 {
			if master, err = access.Master(ctx, s.St.Q, act.Workspace); err != nil {
				return nil, err
			}
		}
		ps, err = s.St.Q.ListProcessesFiltered(ctx, db.ListProcessesFilteredParams{WorkspaceID: act.Workspace, ProjectID: pid, State: in.State,
			Command: in.Command, Record: in.Record, Topic: in.Topic, MasterID: master.ID, Since: since, Until: until, Model: in.Model, Lim: lim})
	}
	if err != nil {
		return nil, err
	}
	names, err := access.Names(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	var repeats map[int64]int64
	if in.Failed {
		ps, repeats = sameFailures(ps, int(limit))
	}
	type row struct {
		p db.Process
		v processView
	}
	rows, titled := make([]row, 0, len(ps)), docs.Titles(ctx, s.St.Q, act.Workspace)
	for _, p := range ps {
		if in.Open && (in.State != "" && p.State != in.State || in.Command != "" && p.Command != in.Command) {
			continue
		}
		v := procView(p, names[p.ProjectID])
		v.ProjectTitle = titled(p.ProjectID)
		if err := s.spent(ctx, p.ID, &v); err != nil {
			return nil, err
		}
		if in.Cost > 0 && (v.CostUSD == nil || *v.CostUSD < in.Cost) {
			continue
		}
		rows = append(rows, row{p, v})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return byRun(a.v, b.v, in.Sort) })
	rows = rows[:min(len(rows), int(limit))]
	out := make([]processView, 0, len(rows))
	for _, r := range rows {
		p, v := r.p, r.v
		if runs {
			out = append(out, s.runOf(ctx, p, v, registry.Lang(ctx)))
			continue
		}
		s.ofRecord(ctx, p, &v)
		c, err := s.Lookup(ctx, act.Workspace, v.Project+"."+p.Command)
		if err == nil {
			v.Title = c.Titled(registry.Lang(ctx))
		}
		if in.Failed {
			v.Retry = err == nil && slices.Contains(c.Callers, registry.Owner)
			v.Repeats = repeats[p.ID]
		}
		s.shown(ctx, act, p, &v, registry.Lang(ctx))
		out = append(out, v)
	}
	return out, nil
}

// period is a period of RFC 3339 times as deck stores them, "" for an end not given.
func period(since, until string) (string, string, error) {
	var out [2]string
	for i, at := range []string{since, until} {
		if at == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return "", "", registry.Invalid("%s is not a time of RFC 3339", at)
		}
		out[i] = store.Time(t)
	}
	return out[0], out[1], nil
}

// spent is the model that answered a process and its cost, from the journal of model calls.
func (s *Service) spent(ctx context.Context, id int64, v *processView) error {
	calls, err := s.St.Q.ListTurnCalls(ctx, store.ID(id))
	if err != nil {
		return err
	}
	if len(calls) > 0 {
		c := calls[len(calls)-1]
		v.Model = cmp.Or(c.GenAiResponseModel, c.GenAiRequestModel, c.GenAiProviderName)
	}
	v.CostUSD, v.SubscriptionUSD = process.Spent(calls, func(c db.ListTurnCallsRow) (sql.NullFloat64, bool) { return c.CostUsd, c.Subscription != 0 })
	return nil
}

// byRun orders runs by started, cost or model, descending with a leading -, as listed for none; an unknown cost goes
// last either way.
func byRun(a, b processView, by string) int {
	key, desc := strings.CutPrefix(by, "-")
	var c int
	switch key {
	case "cost":
		if a.CostUSD == nil || b.CostUSD == nil {
			return cmp.Compare(boolInt(a.CostUSD == nil), boolInt(b.CostUSD == nil))
		}
		c = cmp.Compare(*a.CostUSD, *b.CostUSD)
	case "model":
		c = cmp.Compare(a.Model, b.Model)
	case "project":
		c = cmp.Compare(a.Project, b.Project)
	case "command":
		c = cmp.Compare(a.Command, b.Command)
	case "started":
		c = cmp.Compare(a.ID, b.ID)
	}
	if desc {
		return -c
	}
	return c
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// listed is the project a list of processes narrows to, and whether the caller reads it only in brief: another
// project whose runs reads of its manifest gives.
func (s *Service) listed(ctx context.Context, act registry.Actor, name string) (int64, bool, error) {
	if name == "" || !act.Confined() && act.Kind != registry.Master {
		pid, err := access.Filter(ctx, s.St.Q, act, name)
		return pid, false, err
	}
	p, err := access.ByName(ctx, s.St.Q, act, name)
	if err != nil || access.Own(act, p) {
		return p.ID, false, err
	}
	// The master reads the runs its grant gives whole, a module in brief.
	return p.ID, act.Confined(), access.ReadRuns(ctx, s.St.Q, act, p)
}

// runOf is a process of another project as reads runs gives it: what ran, how it ended and on which models.
func (s *Service) runOf(ctx context.Context, p db.Process, v processView, lang string) processView {
	ws := words.In(lang)
	line, _, _ := strings.Cut(deckError(ws, p, v.Error), "\n")
	r := processView{ID: v.ID, Project: v.Project, ProjectTitle: v.ProjectTitle, Command: v.Command, Kind: v.Kind, State: v.State, Trial: v.Trial, Error: line, Marked: v.Marked,
		ErrorType: v.ErrorType, Whose: v.Whose, StartedAt: v.StartedAt, FinishedAt: v.FinishedAt, Provider: v.Provider,
		Model: v.Model, CostUSD: v.CostUSD, SubscriptionUSD: v.SubscriptionUSD}
	if calls, err := s.St.Q.ListProcessModelCalls(ctx, store.ID(p.ID)); err == nil {
		r.Models = modelsOf(calls)
	}
	r.Shown = process.Show(p, "", false, func(phrase string) string { return manifest.Tr(ws, phrase) })
	return r
}

// modelsOf are the models of deck's settings calls went to, each once.
func modelsOf(calls []db.ListProcessModelCallsRow) []string {
	var out []string
	for _, c := range calls {
		if !slices.Contains(out, c.GenAiProviderName) {
			out = append(out, c.GenAiProviderName)
		}
	}
	return out
}

// maxWait is the longest process_get waits; an agent whose tool calls time out sooner waits a little less than that.
const maxWait = 30 * time.Minute

// open says a process still works, rather than ended or waiting for the owner.
func open(p db.Process) bool {
	return !p.FinishedAt.Valid && !process.Waits(p, process.WaitAnswer) && !process.Waits(p, process.WaitSignIn)
}

// ceilingMargin is how long before the ceiling of its own process a wait of an agent ends, for it to act on it.
const ceilingMargin = 2 * time.Minute

type processGetIn struct {
	Process int64  `type:"process" desc:"Process id"`
	Lang    string `opt:"" desc:"Language of its state word, such as ru; English by default"`
	Wait    int64  `opt:"" desc:"Seconds to wait for it to end or to wait for the owner, at most 1800, less near your call limit or ceiling"`
}

func (s *Service) processGet(ctx context.Context, act registry.Actor, in processGetIn) (processView, error) {
	p, err := s.ownProcess(ctx, act, in.Process)
	if err != nil {
		return processView{}, err
	}
	turn := act.Live && act.ProcessID != 0 && act.ProcessID != p.ID
	watch, until := store.Start(), min(time.Duration(max(in.Wait, 0))*time.Second, waitLimit(act))
	if self, err := s.St.Q.GetProcess(ctx, act.ProcessID); act.ProcessID != 0 && err == nil && self.DeadlineMs.Valid {
		left := time.UnixMilli(self.DeadlineMs.Int64).Sub(s.St.Now()) - ceilingMargin
		if end := max(left, 0); end < until {
			until = end
		}
	}
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	first := true
	err = s.Await(ctx, act.Workspace, []string{events.Processes}, func() (bool, time.Duration, error) {
		if !first {
			if p, err = s.St.Q.GetProcess(ctx, in.Process); errors.Is(err, sql.ErrNoRows) {
				return true, 0, registry.NotFound("no process %d", in.Process)
			} else if err != nil {
				return true, 0, err
			}
		}
		first = false
		now := watch.Elapsed()
		if now >= until {
			return true, 0, nil
		}
		// A wait goes on through the process another model took the work over to.
		next, soon := s.handedOn(ctx, p)
		for ; in.Wait > 0 && next != 0; next, soon = s.handedOn(ctx, p) {
			if p, err = s.St.Q.GetProcess(ctx, next); errors.Is(err, sql.ErrNoRows) {
				return true, 0, registry.NotFound("no process %d", next)
			} else if err != nil {
				return true, 0, err
			}
			in.Process = next
		}
		if !soon && (p.FinishedAt.Valid || process.Waits(p, process.WaitAnswer) || process.Waits(p, process.WaitSignIn)) {
			return true, 0, nil
		}
		if release == nil && act.ProcessID != 0 && act.ProcessID != p.ID {
			release = s.Runner.Lend(ctx, act.ProcessID)
		}
		// A process that may hand on is looked at again once its grace may be over.
		if soon {
			return false, min(handOnGrace, until-now), nil
		}
		return false, until - now, nil
	})
	if err != nil {
		return processView{}, err
	}
	project, _ := s.St.Q.GetProject(ctx, p.ProjectID)
	v := procView(p, project.Name)
	v.ProjectTitle = docs.Titles(ctx, s.St.Q, act.Workspace)(p.ProjectID)
	if p.Input != "" && json.Valid([]byte(p.Input)) {
		v.Input = json.RawMessage(p.Input)
	}
	v.ErrorDetails = p.ErrorDetails
	if fs, err := s.St.Q.ListFollowers(ctx, store.ID(p.ID)); err == nil {
		for _, f := range fs {
			v.FollowedBy = append(v.FollowedBy, f.ID)
		}
	}
	v.Terminal = s.terminal(ctx, p)
	s.origin(ctx, act, p, project.Name, &v)
	if p.ReadUntrusted != "" {
		from := untrusted.FromOf(p.ReadFrom)
		v.Read, v.Trust = p.ReadUntrusted, from.Trust()
		v.Why = from.Says(func(t string) string { return manifest.TrText(words.In(registry.Lang(ctx)), t) }, p.ReadUntrusted)
	}
	// The hint says the same each time, so a turn that polls without a wait gives its loop away.
	if turn && in.Wait <= 0 && open(p) {
		v.Hint = fmt.Sprintf("process %d has not ended. To wait for it, call process_get with wait=600 once: while you wait, "+
			"your agent slot is free for it; a look without a wait answers at once and holds your slot", p.ID)
	}
	s.shown(ctx, act, p, &v, registry.Lang(ctx))
	if asks, err := s.St.Q.ListOpenAsksOfProcess(ctx, p.ID); err == nil {
		for _, q := range asks {
			if q.Kind == ask.KindCall && q.State == ask.StateOpen {
				if says := s.WhyWaits(ctx, q.Payload, registry.Lang(ctx)); says != "" {
					v.WhyWaits, v.WaitsAsk = says, q.ID
				}
				break
			}
		}
	}
	if process.Waits(p, process.WaitSlot) {
		ahead, err := s.St.Q.CountSlotAhead(ctx, db.CountSlotAheadParams{WorkspaceID: project.WorkspaceID, ID: p.ID})
		if err != nil {
			return processView{}, err
		}
		v.SlotAhead = &ahead
	}
	calls, err := s.St.Q.ListProcessModelCalls(ctx, store.ID(p.ID))
	if err != nil {
		return processView{}, err
	}
	v.Models = modelsOf(calls)
	v.CostUSD, v.SubscriptionUSD = process.Spent(calls, func(c db.ListProcessModelCallsRow) (sql.NullFloat64, bool) { return c.CostUsd, c.Subscription != 0 })
	if sp, err := s.St.Q.ProcessSpeed(ctx, store.ID(p.ID)); err == nil && sp.Ms > 0 {
		v.Speed, v.Calls = math.Round(float64(sp.Tokens)*10000/float64(sp.Ms))/10, sp.Calls
	}
	// A process among those that did not work may run again, and on another model when it ran on one, until a later
	// run takes its place.
	if len(v.FollowedBy) == 0 && s.stillFailed(ctx, s.St.Q, act, p, true) == nil {
		if c, err := s.Lookup(ctx, act.Workspace, project.Name+"."+p.Command); err == nil {
			v.Retry = slices.Contains(c.Callers, registry.Owner)
		}
		if p.Kind == process.KindAgent || p.Kind == process.KindModel {
			if w := s.Works(ctx, project.WorkspaceID, registry.Lang(ctx))(p.ProjectID, p.Command); w.Role != "" && len(w.Choices) > 0 {
				v.Work = &w
			}
		}
	}
	if p.Trial != 0 {
		if v.Left, err = process.LeftBy(ctx, s.St.Q, p.ID); err != nil {
			return processView{}, err
		}
		v.LeftNote = process.LeftNote
	}
	return v, nil
}

type processLeftListIn struct {
	Process int64 `type:"process" desc:"Process id"`
}

// processLeft is what a process and the processes it started left, for its page.
func (s *Service) processLeft(ctx context.Context, act registry.Actor, in processLeftListIn) ([]process.Left, error) {
	p, err := s.ownProcess(ctx, act, in.Process)
	if err != nil {
		return nil, err
	}
	return process.LeftBy(ctx, s.St.Q, p.ID)
}

// waitLimit is how long process_get may wait for the caller: short of the limit of its tool calls, if it has one.
func waitLimit(act registry.Actor) time.Duration {
	if act.CallLimit > 0 {
		return max(act.CallLimit-10*time.Second, act.CallLimit*3/4)
	}
	return maxWait
}

// ownProcess loads a process of the actor's workspace; agents reach only their own project.
func (s *Service) ownProcess(ctx context.Context, act registry.Actor, id int64) (db.Process, error) {
	p, err := s.St.Q.GetProcess(ctx, id)
	p, _, err = access.Owned(ctx, s.St.Q, act, p, err, p.ProjectID, registry.NotFound("no process %d", id))
	return p, err
}

type processStopIn struct {
	Process int64 `type:"process" desc:"Process id"`
}

func (s *Service) processStop(ctx context.Context, act registry.Actor, in processStopIn) (any, error) {
	p, err := s.St.Q.GetProcess(ctx, in.Process)
	_, mod, err := access.Owned(ctx, s.St.Q, act, p, err, p.ProjectID, registry.NotFound("no process %d", in.Process))
	if err != nil {
		return nil, err
	}
	if err := access.MayChange(ctx, s.St.Q, act, mod); err != nil {
		return nil, err
	}
	if err := s.Runner.Stop(ctx, in.Process, "stopped by "+act.Kind, act.Kind == registry.Owner); err != nil {
		return nil, err
	}
	if p, err := s.St.Q.GetProcess(ctx, in.Process); err == nil && p.SubmittedAt.Valid && p.State == process.StateDone {
		return map[string]any{"ok": true, "state": p.State, "text": "the process had handed in its result, so it ends done with it"}, nil
	}
	return map[string]any{"ok": true}, nil
}

type processReworkIn struct {
	Process int64    `type:"process" desc:"Process id"`
	Remark  string   `type:"text" opt:"" desc:"What to change; without it a failed one goes on"`
	Files   []string `type:"file[]" opt:"" desc:"Owner's uploads of its project, given to the agent read-only"`
}

func (s *Service) processRework(ctx context.Context, act registry.Actor, in processReworkIn) (any, error) {
	p, err := s.St.Q.GetProcess(ctx, in.Process)
	_, mod, err := access.Owned(ctx, s.St.Q, act, p, err, p.ProjectID, registry.NotFound("no process %d", in.Process))
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, mod)
	}
	if err != nil {
		return nil, err
	}
	given, err := s.give(ctx, in.Process, in.Files)
	if err != nil {
		return nil, err
	}
	token := int64(0)
	if act.Outside {
		token = act.Token
	}
	remark := process.Text{Body: strings.TrimSpace(in.Remark + "\n\n" + given), From: []process.Source{process.RemarkOf(act.ProcessID, token)}}
	// The owner's own rework is a press of the button deck signs, which a custom block's frame does not send.
	own := act.Kind == registry.Owner && act.Allows != "" && !act.Trial
	if err := s.Runner.Rework(ctx, in.Process, remark, own); err != nil {
		return nil, err
	}
	return process.Started{Process: in.Process}, nil
}

type processLogGetIn struct {
	Process int64  `type:"process" desc:"Process id"`
	Limit   int64  `opt:"" desc:"At most this many events, 50 by default"`
	Before  int64  `opt:"" desc:"Only events before n: the page before"`
	After   *int64 `opt:"" desc:"Only events after n; 0 from the start"`
	Only    string `opt:"" enum:"errors|tools|messages" desc:"errors (failed tool calls, refusals, stderr, limits hit), tool calls with results, or agent messages"`
}

// logEvent is an event of the log of a process with its number in the log.
type logEventView struct {
	N      int64  `json:"n"`
	At     string `json:"at"`
	Kind   string `json:"kind"`
	ID     string `json:"id,omitempty"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
	Text   string `json:"text,omitempty"`
}

// logText is how much of the text of an event a page of more than one gives.
const logText = 1000

// processLog is a page of the events of a process, oldest first; deck clears the logs of old runs.
func (s *Service) processLog(ctx context.Context, act registry.Actor, in processLogGetIn) ([]logEventView, error) {
	if _, err := s.ownProcess(ctx, act, in.Process); err != nil {
		return nil, err
	}
	raw, err := s.Runner.Tail(in.Process, math.MaxInt)
	if err != nil {
		return nil, err
	}
	all := make([]logEventView, 0, len(raw))
	failed := map[string]bool{}
	for i, r := range raw {
		var e logEventView
		_ = json.Unmarshal(r, &e)
		e.N = int64(i + 1)
		if e.Kind == provider.EventToolUpdate && e.Status == "failed" {
			failed[e.ID] = true
		}
		all = append(all, e)
	}
	var page []logEventView
	for _, e := range all {
		if (in.Before == 0 || e.N < in.Before) && (in.After == nil || e.N > *in.After) && logKind(e, in.Only, failed) {
			page = append(page, e)
		}
	}
	limit := int(registry.Limit(in.Limit, 50, 1000))
	if len(page) > limit {
		if in.After != nil {
			page = page[:limit]
		} else {
			page = page[len(page)-limit:]
		}
	}
	for i := range page {
		if t := page[i].Text; limit > 1 && len(t) > logText {
			page[i].Text = fmt.Sprintf("%s [%d of %d bytes; limit 1 with after %d gives it whole]", untrusted.Cut(t, logText), logText, len(t), page[i].N-1)
		}
	}
	return page, nil
}

// logKind reports whether an event is of the kind asked: errors, tools or messages; every one for none.
func logKind(e logEventView, only string, failed map[string]bool) bool {
	switch only {
	case "errors":
		return e.Kind == provider.EventStderr || e.Kind == provider.EventDenied || failed[e.ID] && e.ID != "" ||
			e.Kind == provider.EventRateLimit && !strings.HasPrefix(e.Text, "allowed")
	case "tools":
		return e.Kind == provider.EventTool || e.Kind == provider.EventToolUpdate || e.Kind == provider.EventDenied
	case "messages":
		return e.Kind == provider.EventMessage
	}
	return true
}

func (s *Service) processCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("processes_list", "List processes",
			"Recent processes, newest first, or the open ones; each with the model that answered, cost_usd (none if unknown, never 0), subscription_usd.",
			registry.Everyone, s.processesList).Brief("id", "title", "state").On(events.Processes, events.Asks, events.Projects, events.Documents),
		registry.Read("process_get", "Process status",
			"State, result, models and cost_usd of a process. To wait for it call once with wait (such as 600), not in a loop: it answers when it ends or waits for the owner; your agent slot is free meanwhile. slot_ahead: how many wait for a slot before it.",
			registry.Everyone, s.processGet).On(events.Processes, events.Usage, events.Asks).
			Answers(`Answer: {"id", "project", "command", "state", "wait": {"reason", "on", "until", "silence"} while waiting, "result" by its result schema (else not_by_schema true), "error", "error_type", "input", "started_at", "finished_at", "marked", "why": where text from outside came from, "trust": the module whose project_trust clears that mark, …}; result and error once the state is final.`),
		registry.Read("process_left_list", "Left by a process",
			"What a process and those it started left: document changes of an enabled project and whether they undo, records and deck files made; not writes to the data folder.",
			registry.Everyone, s.processLeft).Brief("id", "kind", "text").On(events.Collection, events.Files, events.Feed, events.Processes),
		registry.Def("process_stop", "Stop process",
			"Stops a process: a running agent is killed, its work so far stays; one that handed in its result ends done.",
			registry.OwnerSide, s.processStop).Brings(registry.FromDeck).Stays(),
		registry.Def("process_rework", "Send back for rework",
			"Sends a finished agent process back to its session with a remark, or a failed or stopped one on from where it stopped; changed artifacts get new revisions.",
			registry.OwnerSide, s.processRework).Brings(registry.FromDeck).Stays(),
		registry.Read("process_log_get", "Process log",
			"Events of a process, oldest first, numbered n: the last page, or before or after n; a text over 1000 bytes is cut, whole on a page of one; kept a week after the end.",
			registry.Everyone, s.processLog).On(events.Log),
		registry.Read("episodes_list", "Episodes",
			"What happened in a period, oldest first: finished processes (not trials nor empty) with failure, models and duration, incidents handed to the master, the owner's chat messages, topics whose summary changed; long texts cut. more names a part cut at the limit: call again with since its last finished_at or at (rows of that time may repeat). Processes stay for good, logs a week.",
			registry.OwnerSide, s.episodesList).Brief("more", "processes.id", "processes.command", "processes.state", "incidents.kind", "incidents.process", "messages.topic_title", "messages.at", "summaries.topic_title", "summaries.at").On(events.Processes, events.Chat, events.Documents).NoTokens(),
	}
}

// holds is an open ask its process cannot go on without: a question, or a call its turn waits to make; a frozen call
// deck makes lets it work on.
func holds(a db.Ask) bool {
	return a.State == ask.StateOpen && (a.Kind == ask.KindQuestion || a.Kind == ask.KindCall && gateway.Holds(a.Payload))
}

// handedOn is the process that took over the work of p after its model refused it; soon while it is about to start.
func (s *Service) handedOn(ctx context.Context, p db.Process) (int64, bool) {
	if !p.FinishedAt.Valid || fault.Whose(p.ErrorType) != fault.OfModel {
		return 0, false
	}
	if fs, err := s.St.Q.ListFollowers(ctx, store.ID(p.ID)); err == nil && len(fs) > 0 {
		return fs[len(fs)-1].ID, false
	}
	at, err := store.ParseTime(p.FinishedAt.String)
	return 0, err == nil && s.St.Now().Sub(at) < handOnGrace
}

// handOnGrace is how long after a model refused a process a wait looks for the process that goes on with it.
const handOnGrace = 3 * time.Second

// sameFailures keeps the newest of the failures of each command, at most n of them, with how many each stands for.
func sameFailures(ps []db.Process, n int) ([]db.Process, map[int64]int64) {
	type key struct {
		project int64
		command string
	}
	first := map[key]int64{}
	repeats := map[int64]int64{}
	var out []db.Process
	for _, p := range ps {
		k := key{p.ProjectID, p.Command}
		if id, ok := first[k]; ok {
			repeats[id]++
			continue
		}
		if len(out) == n {
			continue
		}
		first[k] = p.ID
		repeats[p.ID] = 1
		out = append(out, p)
	}
	return out, repeats
}

// quickWait is how long a call of a command that is not an agent, from an agent's turn, waits for its outcome.
const quickWait = 15 * time.Second

// outcomeView is a process a call started with its outcome, when it came within quickWait, or what it waits for.
type outcomeView struct {
	Process   int64           `json:"process"`
	Running   bool            `json:"running,omitempty"`
	State     string          `json:"state,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	ErrorType string          `json:"error_type,omitempty"`
	Ask       int64           `json:"ask,omitempty"`
	Question  string          `json:"question,omitempty"`
}

// Effect is that the call started its process, whatever its state.
func (o outcomeView) Effect() (registry.Effect, int64) { return registry.Started, o.Process }

// Outcome is what a call from an agent's turn that started a process of a command that is not an agent gives back:
// its result or failure when it ends within quickWait, the ask it waits on, or the process going on.
func (s *Service) Outcome(ctx context.Context, act registry.Actor, st process.Started) (any, error) {
	v, err := s.processGet(ctx, act, processGetIn{Process: st.Process, Wait: int64(quickWait / time.Second)})
	if err != nil {
		return st, nil
	}
	out := outcomeView{Process: v.ID, Running: st.Running, State: v.State, Ask: v.Ask, Question: v.Question}
	if v.FinishedAt != "" {
		out.Result, out.Error, out.ErrorType = v.Result, v.Error, v.ErrorType
	}
	return out, nil
}
