package process

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"deck2/internal/boxes"
	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/sandbox"
	"deck2/internal/store/db"
	"deck2/master"
)

// turn is one provider session run of a process: a fresh start or a resume of its session.
type turn struct {
	process, project int64
	m                *manifest.Manifest
	cmd              *manifest.Command
	input            string
	session          string
	resume           bool
	// message is the resume message; a fresh start builds its prompt from the command and the start note.
	message string
	asks    told
	pv      provider.Provider
	// folder is the project folder the turn works in, or empty for a work folder of its own.
	folder string
	// live is the entry of the turn among the live ones, set when it is spawned.
	live *liveTurn
	// slot is the agent slot the turn holds, handed to it or taken when it starts.
	slot *slot
	// work are the rights the owner gave the work of the process as it started, beside its module's.
	work manifest.Grants
}

func (r *Runner) run(ctx context.Context, t turn) {
	bg := context.WithoutCancel(ctx)
	defer func() { t.slot.release(bg) }()
	p, err := r.st.Q.GetProcess(bg, t.process)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		// A failed read ends the process with it: none stays running with no turn.
		slog.Error("read the process of a turn", "process", t.process, "err", err)
		r.apply(bg, t.process, Fail{F: fault.Of(err)})
		return
	}
	if err != nil || p.State != StateRunning {
		return
	}
	trial := p.Trial == 1
	if (t.cmd.Runs == manifest.RunsOne || r.onNode(bg, t)) && !t.resume && !r.holdRun(bg, t) {
		return
	}
	switch t.cmd.Executor.Type {
	case KindScript:
		r.runScript(ctx, t, p)
	case KindTool:
		r.runTool(ctx, t, p)
	case KindModel:
		r.runModel(ctx, t, p)
	default:
		r.runAgent(ctx, &t, p, trial)
	}
}

// agentTurn is what an agent turn runs with once it holds its provider, folder and slot.
type agentTurn struct {
	run     *run
	req     provider.Request
	sub     *gateway.Submit
	proj    db.Project
	tools   []string
	dir     string
	data    string
	listen  func(on bool)
	cleanup func()
}

func (r *Runner) runAgent(ctx context.Context, t *turn, p db.Process, trial bool) {
	bg := context.WithoutCancel(ctx)
	fail := func(f *fault.F) { r.apply(bg, t.process, Fail{F: f}) }
	a, ok := r.prepare(bg, t, p, trial, fail)
	if !ok {
		return
	}
	defer a.cleanup()
	r.converse(ctx, t, a)
}

// prepare gets a turn its provider, folder and slot, or leaves it waiting for them, then its folders, gateway
// session, log and request; false when the turn does not go on.
func (r *Runner) prepare(ctx context.Context, t *turn, p db.Process, trial bool, fail func(*fault.F)) (*agentTurn, bool) {
	pv, err := r.deps.Router.Named(ctx, t.project, p.Provider)
	if err != nil {
		fail(fault.Of(err))
		return nil, false
	}
	if missing := pv.Caps().Missing(t.cmd.Requires); len(missing) > 0 {
		fail(fault.New(fault.DeckInternal, fmt.Sprintf("deck: provider %s no longer fits %s: it lacks %s", pv.Name(), t.cmd.Name, strings.Join(missing, ", "))))
		return nil, false
	}
	t.pv = pv
	proj, err := r.st.Q.GetProject(ctx, t.project)
	if err != nil {
		fail(fault.Of(err))
		return nil, false
	}
	if day, err := Budgeted(ctx, r.st.Q, proj.WorkspaceID, t.project, r.now()); err == nil && day.Over {
		r.hold(ctx, *t, wait{reason: WaitLimit, on: OnBudget, silence: SilenceRetry, until: day.Until})
		return nil, false
	}
	if !r.started(ctx, t, p, proj, fail) {
		return nil, false
	}
	if !r.deps.Router.State(ctx, proj.WorkspaceID, pv.Name()).Goes {
		r.hold(ctx, *t, wait{reason: WaitProvider, on: pv.Name(), silence: SilenceFail + fault.ModelUnavailable, until: r.providerUntil(pv.Name())})
		return nil, false
	}
	t.folder = p.Folder
	var node int64
	if n, ok := pv.(provider.Noded); ok {
		node = n.NodeOf()
	}
	if t.folder != "" {
		// The node checks a folder of its own machine as the turn starts there.
		if real, err := filepath.EvalSymlinks(t.folder); node == 0 && (err != nil || real != t.folder) {
			fail(fault.New(fault.ProgramMissing, fmt.Sprintf("deck: the project folder %s is gone or moved", t.folder)))
			return nil, false
		}
		if !r.holdFolder(ctx, *t, lockOf(t.folder, pv.Name())) {
			return nil, false
		}
	}
	if t.slot == nil {
		if t.slot = r.takeSlot(ctx, proj.WorkspaceID); t.slot == nil {
			r.hold(ctx, *t, wait{reason: WaitSlot})
			return nil, false
		}
		r.mu.Lock()
		t.live.slot = t.slot
		r.mu.Unlock()
	}
	a := &agentTurn{proj: proj, dir: r.runDir(t.process), data: r.cfg.Home.Data(t.project)}
	if t.cmd.WebOnly() {
		// A reader of the web holds nothing of its module: it works in the folder of its results.
		a.data = r.cfg.Home.Results(t.process)
	}
	work, repo := r.cfg.Home.RunWork(t.process), false
	if t.folder != "" {
		work = t.folder
		_, err := os.Stat(filepath.Join(work, ".git"))
		repo = err == nil && node == 0
	} else if err := os.MkdirAll(work, 0o700); err != nil {
		fail(fault.Of(err))
		return nil, false
	}
	if err := os.MkdirAll(a.data, 0o700); err != nil {
		fail(fault.Of(err))
		return nil, false
	}
	inputs, err := r.inputDirs(ctx, p)
	if err != nil {
		fail(fault.Of(err))
		return nil, false
	}
	r.deps.Places.Servers(ctx, t.project)
	if len(t.cmd.Result) > 0 && !slices.Contains(pv.Caps(), provider.StructuredOutput) {
		processID := t.process
		a.sub = &gateway.Submit{Schema: t.cmd.Result, Validate: func(raw json.RawMessage) error { return validate(t.cmd, raw) },
			Accepted: func(raw json.RawMessage) { r.keep(context.WithoutCancel(ctx), processID, raw) }}
		if p.SubmittedAt.Valid {
			a.sub.Kept(json.RawMessage(p.Result))
		}
	}
	var reached sync.Once
	who := registry.ProcessOf(p, proj)
	who.Commands = t.cmd.Executor.Calls
	u, f := r.begin(ctx, *t, proj, &gateway.Session{Who: who, Submit: a.sub,
		Question: pv.QuestionTool(), Approve: provider.Prompts(pv), Wait: callLimit(pv),
		Heard: func() { r.answered(t.process); reached.Do(func() { r.reached(ctx, t.process) }) }})
	if f != nil {
		fail(f)
		return nil, false
	}
	a.run, a.tools = u, r.gw.Tools(u.tok)
	tok, stream := u.tok, u.stream
	a.cleanup = func() { u.close(r) }
	read := r.deps.Places.Paths(ctx, t.project, node)
	var box sandbox.Box
	_, login := pv.(provider.Subscribed)
	if now, granted, err := docs.Rights(ctx, r.st.Q, t.project); err == nil {
		box = boxes.For(sandbox.KindAgent, now, append(granted, t.work...), login, read)
	}
	cli := ""
	if sub, ok := pv.(provider.Subscribed); ok {
		cli = sub.OnLogin()
	}
	r.know(ctx, t.process, box.Hosts, cli, login || len(box.Hosts) == 0 && !t.cmd.WebOnly())
	processID := t.process
	a.req = provider.Request{
		Project: t.project, Cwd: work, Repo: repo, Folder: t.folder != "", Prompt: t.message, ResultSchema: t.cmd.Result,
		MCPURL: r.cfg.MCPBase + "/mcp/" + tok, AllowedTools: r.gw.AllowedTools(tok), PermissionMCP: gateway.PermissionTool(),
		SessionID: t.session, Resume: t.resume, Dirs: []string{a.data, r.cfg.Home.Results(processID)}, Given: inputs, Data: a.data, Read: read, Hosts: box.Hosts, Local: box.Local, GPU: box.GPU,
		OnStart: func(pid int) { r.setGroup(ctx, processID, pid) },
		OnReach: func(host string) { r.gw.Went(tok, host) },
		OnEvent: func(e provider.Event) { r.event(ctx, processID, stream, e) },
		OnUsage: func(u provider.Usage) { r.usage(ctx, proj.WorkspaceID, processID, pv, u) },
	}
	var in chan provider.Message
	if slices.Contains(pv.Caps(), provider.LiveInput) && t.live != nil {
		in = make(chan provider.Message)
		a.req.Live = in
	}
	if t.live != nil {
		r.mu.Lock()
		t.live.node = node != 0
		r.mu.Unlock()
	}
	live := t.live
	a.listen = func(on bool) {
		if in == nil {
			return
		}
		r.mu.Lock()
		if live.input = nil; on {
			live.input = in
		}
		r.mu.Unlock()
	}
	if a.sub != nil {
		a.req.ResultSchema = nil
		if t.resume {
			a.req.Prompt += master.Text("again", again{Why: "resume", Submit: true})
		}
	}
	var skills map[string]Text
	if skills, err = r.deps.Brief.Skills(ctx, t.project, t.cmd.Executor.Skills); err == nil {
		a.req.Skills = r.given(ctx, processID, skills)
		t.input, _, err = r.inputFiles(ctx, t.cmd, t.project, processID, t.input, true)
	}
	if err == nil && !t.resume {
		a.req.Prompt, err = r.firstPrompt(ctx, proj, *t, a.tools, a.data, false)
		// Messages that came before the first turn, such as another call for its record, go with it.
		if u, uerr := r.untold(ctx, processID); err == nil && uerr == nil {
			if ids := u.except(t.asks, nil).ids().Remarks; len(ids) > 0 {
				t.asks.Remarks = append(t.asks.Remarks, ids...)
				a.req.Prompt += r.remarksText(ctx, processID, ids)
			}
		}
	}
	if err != nil {
		a.cleanup()
		fail(fault.Of(err))
		return nil, false
	}
	return a, true
}

// converse runs the provider until the turn has an outcome by the rules of classify, then applies it; a run again of
// the same turn is the outcome rerun.
func (r *Runner) converse(ctx context.Context, t *turn, a *agentTurn) {
	bg := context.WithoutCancel(ctx)
	processID, pv, req := t.process, t.pv, a.req
	asks := t.asks
	f := &facts{pv: pv, run: a.run, workspace: a.proj.WorkspaceID, sub: a.sub != nil}
	for {
		a.listen(true)
		stop := r.watchCall(processID, a.proj.WorkspaceID, pv)
		res, err := provider.Run(ctx, pv, req)
		stop()
		a.listen(false)
		r.setGroup(bg, processID, 0)
		t.asks = asks
		f.t, f.res, f.err, f.heard = *t, res, err, nil
		f.resume, f.prompt, f.session = req.Resume, req.Prompt, req.SessionID
		f.taken = a.sub != nil && a.sub.Taken()
		f.nodeAway = false
		if _, ok := pv.(provider.Noded); ok && res.Is(fault.ModelUnavailable) {
			f.nodeAway = !r.deps.Router.State(bg, a.proj.WorkspaceID, pv.Name()).Goes
		}
		f.submitted = a.sub != nil && submitted(a.sub)
		f.left = leftModel(ctx)
		if f.left != nil && f.taken {
			// A model that went quiet after it handed in its result ends the turn done, not on another model.
			f.left, ctx = nil, bg
		}
		f.cut, f.running, f.questioned = false, true, false
		if f.left != nil {
			p, err := r.st.Q.GetProcess(bg, processID)
			f.running = err == nil && p.State == StateRunning
			f.questioned = f.running && r.questioned(bg, processID)
		} else {
			f.cut = r.cut(bg, ctx, processID)
		}
		o := classify(f)
		if in, ok := o.(takeIn); ok {
			f.res, f.err = in.res, in.err
			if err := r.st.Tx(bg, func(ctx context.Context, q *db.Queries) error { return asks.mark(ctx, q, r.now()) }); err != nil {
				slog.Error("mark what a turn was told", "process", processID, "err", err)
			} else {
				r.gw.Told(asks.Asks)
			}
			asks = told{}
			r.providerHealth(bg, pv, f.res, f.err)
			r.deps.Router.Heard(bg, a.proj.WorkspaceID, pv.Name(), Heard{OK: f.err == nil && f.res.Fault == nil, Windows: f.res.Quota})
			settled := f.err == nil && f.res.Fault == nil
			if a.sub != nil && settled {
				var spent bool
				f.res.Structured, spent = a.sub.Result()
				f.retried = f.retried || spent
			}
			f.heard = &heard{blocked: settled && r.blocked(bg, processID)}
			if settled && !f.heard.blocked {
				f.heard.invalid = validate(t.cmd, f.res.Structured)
			}
			if settled && !f.heard.blocked && f.heard.invalid == nil {
				if left := r.leftWork(bg, a.run, resultOf(f)); left != nil {
					f.heard.working = left.Text
				}
			}
			f.questioned = !settled && r.questioned(bg, processID)
			o = classify(f)
		}
		if next, ok := o.(rerun); ok {
			if o = r.runAgain(bg, t, a, f, &req, &asks, next); o == nil {
				continue
			}
		}
		r.apply(bg, processID, o)
		return
	}
}

// runAgain readies the request of a turn that runs again by next; a failure to ready it is the outcome, else nil.
func (r *Runner) runAgain(ctx context.Context, t *turn, a *agentTurn, f *facts, req *provider.Request, asks *told, next rerun) Outcome {
	switch next.Why {
	case lostSession:
		// The owner's messages go with the fresh session; the asks stay undelivered, so it parks for them.
		*asks = told{Remarks: asks.Remarks}
		req.Resume = false
		var err error
		if req.Prompt, err = r.firstPrompt(ctx, a.proj, *t, a.tools, a.data, true); err != nil {
			return Fail{F: fault.Of(err)}
		}
		req.Prompt += r.remarksText(ctx, t.process, asks.Remarks)
	case withTools:
		// The session began before deck's tools reached it: it goes on in its session once, deck's tools with it.
		f.rejoined = true
		req.Emit(provider.Event{Kind: provider.EventStderr, Text: "deck: the agent began without deck's tools; the turn goes on in its session"})
		req.Resume = true
		req.Prompt = master.Text("again", again{Why: "tools", Submit: a.sub != nil})
	case afterKill:
		// A signal from outside cut the turn once: it goes on in its session, which keeps what it did.
		f.revived = true
		req.Emit(provider.Event{Kind: provider.EventStderr, Text: "deck: " + next.Text + "; the turn goes on in its session"})
		req.Resume = true
		req.Prompt = master.Text("again", again{Why: "killed", Submit: a.sub != nil})
	case forWork:
		// The turn ended while the processes it started run: it goes on in its session once, told to wait for them.
		f.waited = true
		req.Emit(provider.Event{Kind: provider.EventStderr, Text: "deck: " + next.Text + "; the turn goes on in its session"})
		req.Resume = true
		req.Prompt = master.Text("again", again{Why: "work", Submit: a.sub != nil, Error: next.Text})
	case forResult:
		f.retried = true
		req.Resume = true
		if a.sub != nil {
			a.sub.Spend()
		}
		req.Prompt = master.Text("again", again{Why: "result", Submit: a.sub != nil, Error: next.Text})
	default:
		panic(fmt.Sprintf("process: a turn runs again for %q", next.Why))
	}
	return nil
}

// validate checks structured output against the result schema; null, nothing to do, only where the schema takes it.
func validate(cmd *manifest.Command, structured json.RawMessage) error {
	if len(cmd.Result) == 0 {
		return nil
	}
	if len(structured) == 0 {
		return errors.New("no structured output")
	}
	var v any
	if err := json.Unmarshal(structured, &v); err != nil {
		return err
	}
	return cmd.ValidateResult(v)
}

func callLimit(pv provider.Provider) time.Duration {
	if l, ok := pv.(provider.CallLimiter); ok {
		return l.CallLimit()
	}
	return 0
}

// submitted reports whether the session handed in a result.
func submitted(s *gateway.Submit) bool {
	got, _ := s.Result()
	return got != nil
}

// again is what deck says to a turn it sends on, master/templates/again.md filled in: after a kill, on a resume, for
// the work it started and left running, or for a result it could not take.
type again struct {
	Why, Error string
	Submit     bool
}

// started asks the owner, before a turn starts, for the rights it needs that are not answered yet: the login of its
// CLI and the network of the shells of its agents; false when it waits for the answer or a login was not given.
func (r *Runner) started(ctx context.Context, t *turn, p db.Process, proj db.Project, fail func(*fault.F)) bool {
	login := ""
	if sub, ok := t.pv.(provider.Subscribed); ok {
		login = sub.OnLogin()
	}
	m, granted, err := docs.Rights(ctx, r.st.Q, t.project)
	if err != nil {
		fail(fault.Of(err))
		return false
	}
	act := registry.ProcessOf(p, proj)
	ask, work, err := r.gw.Start(ctx, act, proj.Name+"."+t.cmd.Name, m, granted, login, manifest.Agents, false)
	switch {
	case err != nil:
		fail(fault.New(fault.RightsDenied, err.Error()))
		return false
	case ask != 0:
		r.hold(ctx, *t, wait{reason: WaitRight, on: fmt.Sprint(ask)})
		return false
	}
	t.work = work
	return true
}
