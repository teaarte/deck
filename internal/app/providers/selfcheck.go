package providers

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"deck2/internal/fault"
	"deck2/internal/health"
	"deck2/internal/manifest"
	"deck2/internal/modelproxy"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

// selfCheckRetry repeats a self-check that holds turns or was cut short, and is the least time between self-checks a
// broken turn starts.
const (
	selfCheckRetry = 30 * time.Minute
	versionTimeout = 30 * time.Second
)

type checks struct {
	running bool
	// again is set when the provider changed during a running check, which then checks it once more.
	again   bool
	started bool
	// broke is set when a turn turned the provider red during a running check, whose green is then stale.
	broke bool
	last  time.Time
	retry time.Time
	// done closes when the running check ends.
	done chan struct{}
}

// end marks the check stopped; s.mu is held.
func (c *checks) end() {
	c.running = false
	if c.done != nil {
		close(c.done)
		c.done = nil
	}
}

// checkEnded waits until no self-check of the provider runs, as one writes into the homes of its login.
func (s *Service) checkEnded(ctx context.Context, name string) error {
	for {
		s.mu.Lock()
		var done chan struct{}
		if c := s.check[name]; c != nil && c.running {
			done = c.done
		}
		s.mu.Unlock()
		if done == nil {
			return nil
		}
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *Service) checksOf(name string) *checks {
	if s.check == nil {
		s.check = map[string]*checks{}
	}
	c := s.check[name]
	if c == nil {
		c = &checks{}
		s.check[name] = c
	}
	return c
}

// Checks finds the ACP agents and runs the self-check of each provider that has one at the first call, and again
// while it is red; a CLI spends turns, so only when never checked or left red, else on a button and a broken turn.
func (s *Service) Checks(ctx context.Context, now time.Time) {
	s.mu.Lock()
	found := s.found
	s.found = true
	s.mu.Unlock()
	if !found {
		s.Go(func(ctx context.Context) {
			for _, name := range s.ACPAgents(ctx) {
				s.discover(ctx, name)
			}
		})
	}
	for _, pv := range s.Builtin {
		if _, ok := pv.(provider.SelfChecker); ok && s.resting(ctx, pv) {
			_ = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
				return health.Clear(ctx, q, health.Of{}, health.Provider(pv.Name()))
			})
		}
	}
	// A model of an ACP agent not on this machine is not installed rather than red: its checks before go.
	spaces, _ := s.St.Q.ListWorkspaces(ctx)
	s.sweepPauses(ctx, spaces, now)
	for _, ws := range spaces {
		rows, _ := s.St.Q.ListModels(ctx, ws)
		for _, r := range rows {
			if r.Model.Agent != "" && r.Connection.Api != modelproxy.APICLI && !s.Installed(r.Model.Agent) {
				s.clearCheck(ctx, r.Model.Name)
			}
		}
	}
	for _, pv := range s.checked(ctx) {
		if s.idle(ctx, pv.Name()) {
			s.unstick(ctx, pv.Name())
			continue
		}
		cli := s.onCLI(ctx, pv.Name())
		s.mu.Lock()
		c := s.checksOf(pv.Name())
		first, again := !c.started, !c.retry.IsZero() && !now.Before(c.retry)
		s.mu.Unlock()
		if first && cli && !s.dueAtStart(ctx, pv.Name()) {
			// A CLI spends turns of the subscription: once checked, it is checked on a button, a broken turn and while red.
			continue
		}
		if end, paused := s.pausedTill(ctx, pv.Name()); paused {
			// A model at a limit is checked once, when it ends.
			s.Recheck(pv.Name(), end)
			s.mu.Lock()
			s.checksOf(pv.Name()).started = true
			s.mu.Unlock()
			continue
		}
		due := first || again
		if due {
			s.startCheck(pv.Name(), false)
		}
	}
}

// uninstalled says a provider is a model of an ACP agent not on this machine, and takes away its checks before.
func (s *Service) uninstalled(ctx context.Context, pv provider.Provider) bool {
	a, ok := pv.(interface{ AgentName() string })
	if !ok || s.Installed(a.AgentName()) {
		return false
	}
	s.clearCheck(ctx, pv.Name())
	return true
}

func (s *Service) clearCheck(ctx context.Context, name string) {
	_ = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return health.Clear(ctx, q, health.Of{}, health.Provider(name))
	})
}

// broke checks a provider whose turn failed or lost its login, unless it was checked within selfCheckRetry; a red
// one or one without a login is then checked once that time is over.
func (s *Service) broke(ctx context.Context, name string) {
	h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Provider(name))
	red := err == nil && (h.Status == health.Error || h.Status == health.NeedsLogin)
	s.mu.Lock()
	c := s.checksOf(name)
	recent := !c.last.IsZero() && s.St.Now().Before(c.last.Add(selfCheckRetry))
	switch {
	case red && c.running:
		c.broke = true
	case recent && red && c.retry.IsZero():
		c.retry = c.last.Add(selfCheckRetry)
	}
	s.mu.Unlock()
	if !recent {
		s.startCheck(name, false)
	}
}

// Recheck runs the self-check of a provider at a time, unless one is due sooner.
func (s *Service) Recheck(name string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.checksOf(name); c.retry.IsZero() || at.Before(c.retry) {
		c.retry = at
	}
}

// begun is what a start of a self-check came to.
type begun int

const (
	checkStarted begun = iota
	// checkQueued: one runs, and one the owner asked for follows it.
	checkQueued
	checkRunning
	checkNone
	checkAway
	checkMissing
	checkStopping
)

// startCheck runs a self-check in the background unless one is running; one the owner asked for or of a red
// provider holds its turns until it ends. One cut short by a limit or a login keeps no version, so it reruns.
func (s *Service) startCheck(name string, force bool) begun {
	sc, ok := s.named(s.Ctx, name).(provider.SelfChecker)
	switch {
	case !ok:
		return checkNone
	case s.awayAnywhere(s.Ctx, name):
		return checkAway
	case s.uninstalled(s.Ctx, sc.(provider.Provider)):
		return checkMissing
	}
	s.mu.Lock()
	c := s.checksOf(name)
	if c.running {
		c.again = c.again || force
		s.mu.Unlock()
		if force {
			return checkQueued
		}
		return checkRunning
	}
	c.running, c.started, c.last, c.retry, c.broke = true, true, s.St.Now(), time.Time{}, false
	c.done = make(chan struct{})
	s.mu.Unlock()
	subject := health.Provider(name)
	ws := s.workspaceOf(s.Ctx, name)
	pv := sc.(provider.Provider)
	started := s.Go(func(ctx context.Context) {
		// The models of one connection are checked one at a time: at once they would meet its limit per minute.
		lane := s.laneOf(s.connectionOf(ctx, ws, name))
		select {
		case lane <- struct{}{}:
			defer func() { <-lane }()
		case <-ctx.Done():
			s.mu.Lock()
			c.end()
			s.mu.Unlock()
			return
		}
		h, _ := health.Get(ctx, s.St.Q, health.Of{}, subject)
		if force || h.Status == health.Error || h.Status == health.Checking {
			s.writeCheck(ctx, name, health.Checking, "the self-check is running", "", "", 0)
		}
		ceiling := s.SelfCheckCeiling
		if c, ok := sc.(interface{ CheckCeiling() time.Duration }); ok && c.CheckCeiling() > 0 {
			ceiling = c.CheckCeiling()
		}
		// The ceiling counts from when the agent is ready and again from the first answer of its model; a start
		// slowed by a busy machine has agentStart.
		cctx, cancel := context.WithCancel(ctx)
		timer := time.AfterFunc(max(ceiling, agentStart), cancel)
		var ready, answered sync.Once
		var sessionCost float64
		cctx = provider.WithMarks(cctx, provider.Marks{Ready: func() { ready.Do(func() { timer.Reset(ceiling) }) },
			Answered: func() { answered.Do(func() { timer.Reset(ceiling) }) },
			Used: func(u provider.Usage) {
				// A provider that counts the session tells its whole cost so far: the call costs what it grew by.
				if u.CostUSD == nil && u.SessionCostUSD != nil {
					grew := *u.SessionCostUSD - sessionCost
					if grew < 0 {
						grew = *u.SessionCostUSD
					}
					sessionCost, u.CostUSD = *u.SessionCostUSD, &grew
				}
				process.LogUsage(context.WithoutCancel(ctx), s.St, process.ModelCall{Workspace: ws, Command: SelfCheckCommand, Usage: u}, pv, s.St.Now())
			}})
		var res provider.Check
		unreached := s.Reach(cctx)
		if unreached == nil {
			res = sc.SelfCheck(cctx)
		}
		timer.Stop()
		cancel()
		of := cmp.Or(res.Version, "an unknown version")
		status, text, verdict := health.OK, "", ""
		var until time.Time
		switch {
		case ctx.Err() != nil:
			status, text = health.Checking, "deck stopped during the self-check"
		case unreached != nil:
			status, text, verdict = health.Error, fmt.Sprintf("agents do not reach deck's MCP server, so they would start without deck's tools: %s", unreached), "adapter"
		case res.Held == fault.ModelLimit:
			until = s.checkLimited(ctx, ws, name, res.ResetsAt, errText(res.Err))
			status, text = health.Paused, health.PauseText(until, fmt.Sprintf("the self-check hit the usage limit; %s", errText(res.Err)))
		case res.Held == fault.ModelLogin:
			status, text = health.NeedsLogin, fmt.Sprintf("the self-check found no valid login; %s", errText(res.Err))
		case res.Err != nil && res.Slow:
			status, text, verdict = health.Warning, fmt.Sprintf("the model did not finish the self-check of %s within %s: %s", of, ceiling, res.Err), "model"
		case res.Err != nil && res.ModelFailed:
			status, text, verdict = health.Error, fmt.Sprintf("the model does not manage the self-check of %s: %s; pick a stronger model", of, res.Err), "model"
		case res.Err != nil:
			status, text, verdict = health.Error, fmt.Sprintf("self-check of %s failed: %s", of, res.Err), "adapter"
		}
		if t, ok := sc.(provider.Tested); ok && status == health.OK && provider.Untested(res.Version, t.TestedVersion()) {
			status, text = health.Warning, fmt.Sprintf("deck is tested with version %s of this CLI, here runs %s: it works, but may differ", t.TestedVersion(), res.Version)
		}
		version := res.Version
		if status != health.OK && status != health.Error && status != health.Warning {
			version = ""
		}
		s.mu.Lock()
		again := c.again && ctx.Err() == nil
		stale := c.broke && ctx.Err() == nil && (status == health.OK || status == health.Warning)
		c.again = false
		if again || stale {
			c.end()
			s.mu.Unlock()
			s.startCheck(name, again)
			return
		}
		s.mu.Unlock()
		s.writeCheck(context.WithoutCancel(ctx), name, status, text, version, verdict, res.Speed)
		if status == health.OK || status == health.Warning {
			s.lift(context.WithoutCancel(ctx), name)
		}
		if a, ok := sc.(interface{ AgentName() string }); ok && ctx.Err() == nil {
			s.agentRow(ctx, a.AgentName(), res.Version, versionErr(res))
		}
		s.mu.Lock()
		c.end()
		switch {
		case status == health.Paused && !until.IsZero():
			c.retry = until
		case status != health.OK && status != health.Warning:
			c.retry = s.St.Now().Add(selfCheckRetry)
		}
		s.mu.Unlock()
		if status != health.Error && status != health.Checking {
			s.Wake(context.WithoutCancel(ctx))
		}
	})
	if !started {
		s.mu.Lock()
		c.end()
		s.mu.Unlock()
		return checkStopping
	}
	return checkStarted
}

// agentStart is how long an agent of a self-check may take to start before the ceiling of its model counts.
const agentStart = time.Minute

func (s *Service) writeCheck(ctx context.Context, name, status, text, version, verdict string, speed float64) {
	subject := health.Provider(name)
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := process.ProviderHealth(ctx, q, s.St.Now(), name, status, text); err != nil {
			return err
		}
		if status == health.Checking {
			return nil
		}
		if err := q.SetHealthCheck(ctx, db.SetHealthCheckParams{Verdict: verdict, Speed: speed, Subject: subject}); err != nil {
			return err
		}
		if version == "" {
			return nil
		}
		return q.SetHealthVersion(ctx, db.SetHealthVersionParams{Version: version, Subject: subject})
	})
	if err != nil {
		slog.Error("self-check health", "err", err)
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// idle says a provider is a model no assignment names, which deck does not check by itself.
func (s *Service) idle(ctx context.Context, name string) bool {
	spaces, _ := s.St.Q.ListWorkspaces(ctx)
	for _, ws := range spaces {
		if _, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: ws, Name: name}); err == nil {
			used, err := s.Models.Used(ctx, s.St.Q, ws, name)
			return err == nil && used == ""
		}
	}
	return false
}

// unstick clears the health of a check a stop cut short, which no check of an idle model ends.
func (s *Service) unstick(ctx context.Context, name string) {
	s.mu.Lock()
	running := s.checksOf(name).running
	s.mu.Unlock()
	if h, err := health.Get(ctx, s.St.Q, health.Of{}, health.Provider(name)); err == nil && h.Status == health.Checking && !running {
		s.clearCheck(ctx, name)
	}
}

// onCLI reports whether a provider runs on the subscription of an agent CLI: the CLI itself or a model of it, on a
// node too.
func (s *Service) onCLI(ctx context.Context, name string) bool {
	spaces, _ := s.St.Q.ListWorkspaces(ctx)
	for _, ws := range spaces {
		if s.cliOf(ctx, ws, name) != "" {
			return true
		}
	}
	return false
}

type providerCheckIn struct {
	Provider string `desc:"Provider name"`
}

// providerCheck checks an account: the self-check of a provider, or the list of models of a key's connection; one
// with neither says so in words. spec: MDL-045, DMDL-029
func (s *Service) providerCheck(ctx context.Context, act registry.Actor, in providerCheckIn) (any, error) {
	pv, err := s.Provider(ctx, act.Workspace, in.Provider)
	if c, cerr := s.St.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: act.Workspace, Name: in.Provider}); err != nil && cerr == nil &&
		c.Api != modelproxy.APICLI {
		line, err := s.checkKey(ctx, act.Workspace, c)
		if err != nil {
			return nil, err
		}
		return map[string]any{"checked": in.Provider, "line": line}, nil
	}
	if err != nil {
		return nil, err
	}
	if _, ok := pv.(provider.SelfChecker); !ok {
		line := fmt.Sprintf("%s has no check of its own: its next work shows whether it answers", s.Name(ctx, act.Workspace, in.Provider))
		return map[string]any{"line": manifest.TrText(words.In(registry.Lang(ctx)), line)}, nil
	}
	switch s.startCheck(in.Provider, true) {
	case checkQueued:
		return map[string]any{"checking": in.Provider, "queued": true}, nil
	case checkAway:
		return nil, registry.Refuse("the node of %s is away; deck checks it once the node is back", in.Provider)
	case checkMissing:
		return nil, registry.Refuse("the program of %s is not installed here; install it, and deck checks it", in.Provider)
	case checkStopping:
		return nil, registry.Gone("deck is stopping")
	}
	return map[string]any{"checking": in.Provider}, nil
}

func (s *Service) checkCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("provider_check", "Check provider",
			"Checks an account again: a provider's self-check, or the list of models of a key's connection; health shows it.",
			registry.OwnerOnly, s.providerCheck).Stays(),
	}
}

// Check runs the self-check of a provider again, as the owner asked for it.
func (s *Service) Check(name string) { s.startCheck(name, true) }
