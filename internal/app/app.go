package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"deck2/internal/app/asks"
	"deck2/internal/app/chat"
	"deck2/internal/app/documents"
	"deck2/internal/app/feed"
	appfiles "deck2/internal/app/files"
	"deck2/internal/app/folders"
	apphealth "deck2/internal/app/health"
	"deck2/internal/app/journal"
	appmodels "deck2/internal/app/models"
	appmodules "deck2/internal/app/modules"
	"deck2/internal/app/owners"
	"deck2/internal/app/processes"
	"deck2/internal/app/project"
	"deck2/internal/app/providers"
	"deck2/internal/app/records"
	"deck2/internal/app/rights"
	"deck2/internal/app/screens"
	"deck2/internal/app/secrets"
	"deck2/internal/app/settings"
	"deck2/internal/app/shots"
	"deck2/internal/app/signins"
	"deck2/internal/app/snapshots"
	"deck2/internal/app/themes"
	"deck2/internal/app/triggers"
	"deck2/internal/app/updates"
	"deck2/internal/app/web"
	"deck2/internal/ask"
	"deck2/internal/auth"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/gateway"
	"deck2/internal/health"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/mcphost"
	"deck2/internal/node"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/script"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/tools"
	"deck2/internal/trigger"
	"deck2/internal/upgrade"
)

type App struct {
	Cfg Config
	// Home is the layout of the folder of deck.
	Home      home.Layout
	Store     *store.Store
	Bus       *events.Bus
	Asks      *ask.Broker
	Registry  *registry.Registry
	Gateway   *gateway.Gateway
	Runner    *process.Runner
	Scheduler *trigger.Scheduler
	Providers providers.Service
	Models    appmodels.Service
	Web       web.Service
	Feed      feed.Service
	Chats     chat.Service
	// Auth signs the owner's devices in; Owners keeps the devices, their pushes and the tokens.
	Auth   *auth.Auth
	Owners owners.Service
	// Nodes holds the connections of the nodes that serve deck the models of their machines.
	Nodes     *node.Hub
	Secrets   secrets.Service
	Settings  settings.Service
	Themes    themes.Service
	Folders   folders.Service
	Files     appfiles.Service
	Journal   journal.Service
	Snapshots snapshots.Service
	Triggers  triggers.Service
	Documents documents.Service
	// Answers are what waits for the owner and their answers; Asks is the broker processes wait on.
	Answers   asks.Service
	Signins   signins.Service
	Projects  project.Service
	Rights    rights.Service
	Modules   appmodules.Service
	Records   records.Service
	Health    apphealth.Service
	Processes processes.Service
	Screens   screens.Service
	Scripts   *script.Exec
	Tools     *tools.HTTP
	MCP       *tools.MCP
	Browser   *tools.Browser
	Shots     shots.Service
	Updates   updates.Service
	Host      *mcphost.Host

	ctx      context.Context
	cancel   context.CancelFunc
	bg       background
	stopOnce sync.Once
	// slowRunning is set while the loop pushes; dailyRunning, while it takes the daily snapshot.
	slowRunning, dailyRunning atomic.Bool
	mods                      modules
}

// SecretsKey is the key of secrets in the file at path, outside deck's folder dir; the start refuses without it.
func SecretsKey(path, dir string) (*secrets.Key, error) { return secrets.KeyAt(path, dir) }

// NewSecretsKey is the text of a new key of secrets.
func NewSecretsKey() string { return secrets.NewKey() }

// New starts deck with its built-in providers, the main one first; those of providers.Build when none: Wire, then
// Upgrade, then what deck says of itself; Start is the first tick.
func New(cfg Config, builtin ...provider.Provider) (*App, error) {
	a, err := wire(cfg, builtin...)
	if err != nil {
		return nil, err
	}
	if err := a.upgrade(a.ctx); err != nil {
		return nil, err
	}
	if err := a.settle(a.ctx); err != nil {
		return nil, err
	}
	return a, nil
}

// wire opens deck's folder and base, migrating it, and builds every service from the functions of the others.
func wire(cfg Config, builtin ...provider.Provider) (*App, error) {
	h, err := home.Open(cfg.Home)
	if err != nil {
		return nil, err
	}
	cfg.defaults()
	if f := cfg.SecretsKey.File(); f != "" {
		cfg.Sandbox.Hidden = append(cfg.Sandbox.Hidden, f)
	}
	if len(builtin) == 0 {
		builtin = providers.Build(cfg.Home, cfg.Sandbox)
	}
	cfg.Sandbox.Reap()
	st, err := store.Open(h.DB(), cfg.Now, upgrade.Migrations, cfg.Sync, upgrade.Floored, snapshots.BeforeUpdate(h, cfg.Now))
	if err != nil {
		return nil, err
	}
	// Every service is a field of a, so each is built whole with the functions of the others.
	a := &App{}
	a.Cfg, a.Home, a.Store, a.Bus, a.Scripts = cfg, h, st, events.NewBus(), script.New(cfg.Sandbox, h)
	a.Scripts.Image, a.Scripts.Now = cfg.Image, st.Now
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.bg.ctx = a.ctx
	st.Changed = a.Bus.Emit
	a.Asks = ask.NewBroker(st, a.bg.Go)
	a.mods.a = a
	key, err := home.Key(h.PressKey())
	if err != nil {
		return nil, err
	}
	a.Registry = registry.New(a.mods.commands, key, st.Now)
	a.Gateway = gateway.New(gateway.Config{QuestionWait: cfg.QuestionWait, ConfirmWait: cfg.ConfirmWait, ConfirmTTL: cfg.ConfirmTTL, Token: owners.TokenOf,
		Models: func(act registry.Actor) http.Handler { return a.Models.Proxy(act, a.Gateway.Permit) }, Progress: cfg.Progress, Go: a.bg.Go},
		gateway.Deps{Store: st, Asks: a.Asks, Bus: a.Bus, Registry: a.Registry})
	oauth := &tools.OAuth{Secrets: a.Secrets.Read, Swap: a.Secrets.Swap}
	a.Tools = &tools.HTTP{Secrets: a.Secrets.Read, Home: h, OAuth: oauth, Health: a.Signins.ToolHealth, SignIn: a.Signins.ToolSignIn,
		Resolve: func(ctx context.Context, project, process int64, ref string) (files.Ref, error) {
			return files.Resolve(ctx, h, a.Store.Q, project, process, ref)
		}}
	a.Host = mcphost.New(mcphost.Config{Now: st.Now}, mcphost.Deps{Status: a.Signins.ServerStatus, Sandbox: cfg.Sandbox})
	a.MCP = &tools.MCP{GW: a.Gateway, Host: a.Host, Store: st, Secrets: a.Secrets.Read, Home: h}
	a.Browser = &tools.Browser{Host: a.Host, Store: st, Home: h, Argv: cfg.Browser}
	a.Runner = process.New(
		process.Config{Home: h, MCPBase: cfg.MCPBase, Hold: a.Files.Hold},
		process.Deps{Store: st, Gateway: a.Gateway, Bus: a.Bus, Scripts: a.Scripts, Asks: a.Asks,
			Hooks:  []process.Hook{a.Chats.Hook(), a.Processes.Hook(), a.Triggers.Hook(), a.Answers.Hook()},
			Router: router{&a.Models, &a.Providers}, Brief: brief{&a.Documents, &a.Chats}, Places: places{&a.Folders, &a.Signins, &a.Documents}})
	a.Scheduler = trigger.New(st, a.Triggers.Fire)

	a.Secrets = secrets.Service{St: st, Emit: a.Bus.Emit, Home: h, Sealer: cfg.SecretsKey}
	a.Files = appfiles.Service{St: st, Home: h, Held: a.Records.Held, Go: a.bg.Go, Call: a.Gateway.Call}
	a.Journal = journal.Service{St: st, Groups: a.Models.Groups, Explain: a.Gateway.Explain}
	a.Settings = settings.Service{St: st, DefaultTTL: cfg.ConfirmTTL, Wake: a.Runner.Wake, Rezone: a.Scheduler.Rezone}
	a.Themes = themes.Service{St: st, Home: h, Files: &a.Files}
	a.Triggers = triggers.Service{St: st, Scheduler: a.Scheduler, Gateway: a.Gateway, Works: a.Models.Works, Failures: &a.Processes}
	a.Documents = documents.Service{St: st, Sandbox: cfg.Sandbox, Missing: a.missingPrograms, Go: a.bg.Go,
		SaveManifest: a.Projects.Save, Noted: a.Feed.Noted, Home: h, Fits: a.Models.Fits, Runner: a.Runner}
	a.Snapshots = snapshots.Service{St: st, Emit: a.Bus.Emit, Home: h, Budget: cfg.SnapshotBudget, Still: a.Files.Still,
		Expire: a.Records.Expire}
	a.Nodes = node.NewHub(st.Now, func(device int64, online bool) {
		a.Owners.NodeChanged(device, online)
		if online {
			a.bg.long(a.Runner.Wake)
		}
	})
	a.Nodes.Denied = func(device int64) { a.Owners.NodeChanged(device, true) }
	a.Folders = folders.Service{St: st, Home: h, Providers: &a.Providers, Probe: a.Nodes.Probe,
		Online: func(device int64) bool { return a.Nodes.State(device).Online }}
	a.Providers = providers.Service{St: st, Home: h, Sandbox: cfg.Sandbox, ACPBinaries: cfg.ACPBinaries,
		Nodes: a.Nodes, NodeWait: cfg.NodeWait, NodeDenied: a.Nodes.Denied, Low: func(ctx context.Context, text string) {
			if err := health.Write(ctx, st, health.Of{}, health.Disk, health.Warning, text); err != nil {
				slog.Error("write health", "err", err)
			}
		},
		ACPCallLimit: cfg.ACPCallLimit, SelfCheckCeiling: cfg.SelfCheckCeiling, WriteKey: a.Secrets.WriteKey, Wake: a.Runner.Wake,
		Reach:   func(ctx context.Context) error { return a.Gateway.Reach(ctx, cfg.MCPBase) },
		Builtin: builtin, Ctx: a.ctx, Go: a.bg.Go, TurnModel: a.Models.TurnModel, Catalog: a.Models.Catalog, CheckFiles: a.Models.CheckFiles,
		KeepBig: a.Models.KeepBig, View: a.Models.ModelView, Unassign: a.Models.Unassign}
	a.Models = appmodels.Service{St: st, Home: h, Hold: a.Files.Hold, VideoPoll: cfg.VideoPoll, VideoCeiling: cfg.VideoCeiling,
		Key: a.Secrets.Key, Resolve: a.Tools.Resolve, Builtin: builtin, Provider: a.Providers.Provider,
		All: a.Providers.All, Off: a.Providers.Off, Up: a.Providers.Up, Health: a.Providers.Health, Exists: a.Providers.Exists, Limited: a.Providers.Limited, Answered: a.Providers.Answered, Free: a.Providers.Free, Spare: a.Providers.Spare,
		Installed: a.Providers.Installed, Agents: a.Providers.ACPAgents, Node: a.nodeTransport,
		Online: func(device int64) bool { return a.Nodes.State(device).Online }, FolderNodes: a.Folders.Nodes, Go: a.bg.Go,
		Spend: func(ctx context.Context, act registry.Actor, period string) ([]appmodels.Spent, error) {
			rows, err := a.Journal.Spend(ctx, act, period)
			out := make([]appmodels.Spent, 0, len(rows))
			for _, r := range rows {
				out = append(out, appmodels.Spent{Model: r.Provider, Calls: r.Calls, Unpriced: r.Unpriced,
					Tokens: r.InputTokens + r.OutputTokens, CostUSD: r.CostUSD})
			}
			return out, err
		},
		Tools: func(ctx context.Context, p db.Project, cmd *manifest.Command) int {
			who := registry.ModuleOf(p.WorkspaceID, p.ID)
			who.Commands = cmd.Executor.Calls
			if p.Builtin == 1 {
				who.Kind = registry.Master
			}
			return a.Gateway.Count(ctx, &gateway.Session{Who: who})
		}}
	a.Web = web.Service{St: st, Route: a.Models.Route}
	a.Answers = asks.Service{St: st, Broker: a.Asks, Registry: a.Registry, Gateway: a.Gateway, Runner: a.Runner, Await: a.Bus.Await,
		Go: a.bg.Go, Lang: a.Chats.LangOf,
		Shown: func(ctx context.Context, act registry.Actor, q db.Ask, answer string) (any, bool, error) {
			return a.Chats.AnswerShown(ctx, act, q, answer)
		}}
	a.Signins = signins.Service{St: st, Ctx: a.ctx, Broker: a.Asks, OAuth: oauth, Browser: a.Browser, MCP: a.MCP,
		Agents: &a.Providers, Emit: a.Bus.Emit, Go: a.bg.Go}
	a.Chats = chat.Service{St: st, Emit: a.Bus.Emit, Asks: a.Asks, Runner: a.Runner, For: a.Models.For, Sign: a.Registry.SignAllows,
		Named: a.Providers.Named, Fits: a.Models.Fits, Able: a.Models.Able, Facts: a.Models.Facts, Go: a.bg.Go, Lookup: a.Registry.Lookup,
		Decisions: func(ctx context.Context, act registry.Actor, ps []int64, lang string) (any, error) {
			return a.Answers.Of(ctx, act, ps, lang)
		}, ConfirmTTL: cfg.ConfirmTTL}
	a.Feed = feed.Service{St: st,
		Home: h, Call: a.Gateway.Call, Waiting: a.Answers.Waiting, Langs: &a.Chats, Origins: cfg.Origins.List,
		FailedRuns: a.Processes.FailedRuns, FailingChecks: a.Health.FailingChecks}
	a.Processes = processes.Service{St: st, Home: h, Runner: a.Runner, Named: a.Providers.Named, Gateway: a.Gateway, Lookup: a.Registry.Lookup, Await: a.Bus.Await,
		Works: a.Models.Works, Sign: a.Registry.SignAllows}
	a.Health = apphealth.Service{St: st, Image: cfg.Image != "", Providers: a.Providers.All, Secret: a.Secrets.Has, Unassigned: a.Models.Unassigned, NoSearch: a.Models.NoSearch, Missing: a.Models.Missing,
		Works: a.Models.Works, Places: a.Models.Places, Go: a.bg.Go}
	a.Screens = screens.Service{St: st, Registry: a.Registry, Call: a.Gateway.Call, Waiting: a.Answers.Waiting, Open: a.Processes.Open,
		Failing: a.Health.Failing, Failed: a.Processes.Failed, Unread: a.Feed.Unread, Works: a.Models.Works, AgentWorks: a.Models.AgentWorks,
		ScreenFailed: a.Processes.Screen, ScreenDrawn: a.Processes.ScreenDrawn, File: a.Files.File,
		Theme: a.Themes.Current, Need: a.Projects.Need}
	a.Records = records.Service{St: st, Stop: a.Runner.Cancel}
	a.Auth = auth.New(auth.Config{Home: h, Origins: cfg.Origins}, auth.Deps{Store: st})
	a.Owners = owners.Service{St: st, MCPBase: cfg.MCPBase, Auth: a.Auth,
		Origins: cfg.Origins.List, PushNew: a.Feed.PushNew, Hub: a.Nodes, Go: a.bg.Go}
	a.Shots = shots.Service{St: st, Host: a.Host, Argv: cfg.Browser, Home: h, Base: cfg.MCPBase, Owners: &a.Owners,
		Themed: a.Themes.Exists}
	a.Updates = updates.Service{St: st, Source: cfg.Releases, Version: cfg.Version, Commit: cfg.Commit, Variant: cfg.Variant, Image: cfg.Image,
		Exe: cfg.Exe, Restart: cfg.Restart, Pending: h.Update(), Go: a.bg.Go,
		Snapshot: func(ctx context.Context) error { _, err := a.Snapshots.Snapshot(ctx); return err }}
	a.Projects = project.Service{St: st, Emit: a.Bus.Emit, Home: h, Registry: a.Registry,
		Gateway: a.Gateway, Scheduler: a.Scheduler, Scripts: a.Scripts, Runner: a.Runner, StopServer: a.Host.Stop, Snapshot: a.Snapshots.BeforeDelete,
		PrepareLater: a.Documents.PrepareLater, Noted: a.Feed.Noted, CheckScreens: a.Screens.CheckScreens,
		Unassigned: a.Models.Unassigned, Missing: a.missingPrograms, Secrets: &a.Secrets,
		Where: a.Providers.Where, ScriptsAt: a.Folders.ScriptsAt,
		Theme:     a.Themes.Current,
		Ungranted: a.Rights.Ungranted, GrantDeclared: a.Rights.GrantDeclared, Grant: a.Rights.Grant, TellRights: a.Rights.TellRights,
		Starter: appmodules.Starter, Uploads: &a.Modules, ReadFolder: appmodules.ReadFolder}
	a.Rights = rights.Service{St: st, Registry: a.Registry, StopServer: a.Host.Stop}
	a.Modules = appmodules.Service{St: st, Home: h, Gateway: a.Gateway, Snapshot: a.Snapshots.BeforeDelete, Keep: a.Files.Keep,
		Lacks: a.Projects.Lacks}
	a.addBuiltins()
	a.Browser.Load()
	a.Asks.OnLateAnswer(a.Answers.LateAnswer)
	return a, nil
}

// settle makes deck follow its bus and writes what it says of itself at the start: derived health, the update it
// took, the box and the scripts.
func (a *App) settle(ctx context.Context) error {
	a.Models.Follow(a.Bus)
	a.Health.Follow(a.Bus)
	a.Answers.Follow(a.Bus)
	a.Answers.FollowClosed(a.Bus)
	a.Files.Follow(a.Bus)
	a.Owners.FollowNodes(a.Bus)
	a.Health.Derive(ctx, 0, nil)
	if err := a.Updates.Mark(ctx); err != nil {
		return err
	}
	if err := a.Store.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return health.Clear(ctx, q, health.Of{}, health.HTTPS) }); err != nil {
		return err
	}
	box, boxText := a.Documents.Box()
	status, text := script.Health()
	if box == health.Error {
		status, text = health.Error, fmt.Sprintf("%s No script runs while deck cannot build the box of foreign programs: see the row sandbox.", text)
	}
	if err := health.Write(ctx, a.Store, health.Of{}, health.Scripts, status, text); err != nil {
		return err
	}
	return health.Write(ctx, a.Store, health.Of{}, health.Sandbox, box, boxText)
}

// Close interrupts running providers; their processes stay running and resume on the next start.
func (a *App) Close() error {
	a.Stop()
	a.Host.Close()
	return a.Store.Close()
}

// Stop ends the turns of the runner, then the loop and the background work; deck still answers, so a stop
// takes it before the server goes.
func (a *App) Stop() {
	a.stopOnce.Do(func() {
		a.Nodes.Close()
		a.Runner.Shutdown()
		a.cancel()
		a.bg.stop()
	})
}

// background is the work deck runs beside the calls, in the life of deck; once deck stops, none starts.
type background struct {
	ctx     context.Context
	mu      sync.Mutex
	wg      sync.WaitGroup
	running atomic.Int64
	stopped bool
}

// Go runs f beside the calls unless deck stops, counted in running until it returns, and reports whether it runs.
func (b *background) Go(f func(ctx context.Context)) bool {
	return b.start(f, true)
}

// long runs f for as long as deck runs, apart from the count of Go.
func (b *background) long(f func(ctx context.Context)) bool {
	return b.start(f, false)
}

func (b *background) start(f func(ctx context.Context), counted bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return false
	}
	if counted {
		b.running.Add(1)
	}
	b.wg.Go(func() {
		if counted {
			defer b.running.Add(-1)
		}
		f(b.ctx)
	})
	return true
}

// Idle says no work that Go started runs; the loop, the nodes' connections and the wake of turns are not counted.
func (a *App) Idle() bool { return a.bg.running.Load() == 0 }

func (b *background) stop() {
	b.mu.Lock()
	b.stopped = true
	b.mu.Unlock()
	b.wg.Wait()
}

// Start does what deck does as it starts, before its loop: the schedule of the saved triggers, what only a stop
// leaves (process.Runner.Recover), then what the tick redoes. The harness of the tests starts deck by it too.
func (a *App) Start(ctx context.Context) {
	if err := a.Projects.Reconcile(ctx); err != nil {
		slog.Error("reconcile triggers", "err", err)
	}
	if err := a.Runner.Recover(ctx); err != nil {
		slog.Error("recover", "err", err)
	}
	a.redo(ctx, a.Store.Now())
}

// redo is what the tick does again until it holds: the consequences of closed processes, the answers that reached
// parked ones, the held turns and the deadlines of processes, then the replies to the owner's messages none took.
func (a *App) redo(ctx context.Context, now time.Time) {
	a.Runner.Due(ctx, now)
	a.Chats.PumpChats(ctx, now)
}

// Run starts deck, then its loop every interval and the connections of its nodes until Stop; the self-checks of the
// loop go first, so a resumed turn finds its provider checked.
func (a *App) Run(ctx context.Context, every time.Duration) {
	a.Providers.Checks(ctx, a.Store.Now())
	a.Start(ctx)
	a.bg.long(func(ctx context.Context) { a.Loop(ctx, every) })
	a.bg.long(a.Owners.Nodes)
}

// missingPrograms are the scripts of a project whose programs deck does not find, by script name; scripts that run on
// a node are not judged by deck's machine: the node refuses a run without its program.
func (a *App) missingPrograms(ctx context.Context, projectID int64, m *manifest.Manifest) map[string]error {
	if p, err := a.Folders.ScriptsAt(ctx, projectID); err != nil || p.On != nil {
		return map[string]error{}
	}
	return a.Scripts.Check(m)
}

// nodeTransport carries the calls of a connection over the connection of its node, named in a failure by its name.
func (a *App) nodeTransport(device int64) http.RoundTripper {
	name := fmt.Sprint(device)
	if d, err := a.Store.Q.NodeByID(context.Background(), device); err == nil {
		name = d.Name
	}
	return a.Nodes.Transport(device, name)
}

// deadlines are what is due by now: confirmations, what the tick redoes, results handed in by processes that still
// run, files whose rows are gone, the disk.
func (a *App) deadlines(ctx context.Context, now time.Time) {
	a.Answers.ExpireAsks(ctx, now)
	a.Answers.Settle(ctx)
	a.Answers.Heard(ctx)
	a.redo(ctx, now)
	a.Processes.Due(ctx, now)
	a.Files.Drain(ctx)
	a.Snapshots.CheckDisk(ctx, now)
}

// slow is the work of the loop that waits on the network or the disk: pushes, within pushTimeout, and the light
// copies of pictures.
func (a *App) slow(ctx context.Context, now time.Time) {
	pctx, cancel := context.WithTimeout(ctx, pushTimeout)
	if spaces, err := a.Store.Q.ListWorkspaces(pctx); err == nil {
		for _, ws := range spaces {
			a.Feed.PushNew(pctx, ws)
		}
	}
	cancel()
	a.Themes.Thumbs(ctx)
	a.Files.Thumbs(ctx)
	a.Answers.Consent(ctx, now)
}

// daily is the work of the loop that may take minutes once a day: the cleanup and snapshot, and the look for an
// update; it runs beside slow, so a push does not wait for a snapshot.
func (a *App) daily(ctx context.Context, now time.Time) {
	a.Snapshots.Daily(ctx, now)
	if err := a.Snapshots.Plain(ctx); err != nil {
		slog.Error("the snapshots of plain secrets", "err", err)
	}
	a.Updates.Daily(ctx, now)
}

const pushTimeout = 2 * time.Minute

// Tick is one turn of deck's loop at now, the self-checks aside, its slow and daily work done before it returns: the
// turn a test steps.
func (a *App) Tick(ctx context.Context, now time.Time) {
	a.tick(ctx, func() time.Time { return now }, func(_ *atomic.Bool, _ time.Time, work func(context.Context, time.Time)) { work(ctx, now) })
}

// tick runs the scheduler, then the deadlines at now and the slow and daily work by run.
func (a *App) tick(ctx context.Context, at func() time.Time, run func(*atomic.Bool, time.Time, func(context.Context, time.Time))) time.Time {
	a.Scheduler.Tick(ctx)
	now := at()
	a.deadlines(ctx, now)
	run(&a.slowRunning, now, a.slow)
	run(&a.dailyRunning, now, a.daily)
	return now
}

// Loop ticks by the deck clock until ctx ends, the slow and daily work beside it, then the self-checks; after a sleep
// of the machine the first tick finds every deadline that passed.
func (a *App) Loop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		now := a.tick(ctx, a.Store.Now, func(running *atomic.Bool, now time.Time, work func(context.Context, time.Time)) {
			a.aside(ctx, running, now, work)
		})
		a.Providers.Checks(ctx, now)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// aside runs work in the background unless the last run of it still goes; running says it does.
func (a *App) aside(ctx context.Context, running *atomic.Bool, now time.Time, work func(context.Context, time.Time)) {
	if !running.CompareAndSwap(false, true) {
		return
	}
	if !a.bg.Go(func(context.Context) {
		defer running.Store(false)
		work(ctx, now)
	}) {
		running.Store(false)
	}
}

// Plain records that the owner reached deck at an address it does not sign in at, such as plain http from another
// machine: a passkey needs https, so the health row says how to put https in front of deck.
func (a *App) Plain(address string, port int) {
	text := fmt.Sprintf("deck is opened at %s, an address it does not sign the owner in at: a passkey needs https; on this machine run tailscale serve --bg %d and tailscale serve --bg --https=8443 %d, or put deck behind a domain with Caddy, then start deck with -public and that https address", address, port, port+1)
	if err := health.Write(context.Background(), a.Store, health.Of{}, health.HTTPS, health.Warning, text); err != nil {
		slog.Error("write health", "err", err)
	}
}

// Proxied says in health whether -proxy names the gateway of deck's network, as the compose of before did: deck takes
// no X-Forwarded-For from it.
func (a *App) Proxied(gateway bool) {
	err := a.Store.Tx(context.Background(), func(ctx context.Context, q *db.Queries) error {
		if !gateway {
			return health.Clear(ctx, q, health.Of{}, health.Proxy)
		}
		_, err := health.Set(ctx, q, a.Store.Now(), health.Of{}, health.Proxy, health.Warning, "DECK_PROXY names gateway, and deck takes X-Forwarded-For from it no more: any container of the host comes from it; drop gateway from DECK_PROXY in .env or take compose.yaml of this release, and the clients of the host's tailscale serve count as one address")
		return err
	})
	if err != nil {
		slog.Error("write health", "err", err)
	}
}

// Tailnet says at the start whether deck joins the tailnet itself: on it, the log and a warning of health say that
// the built-in Tailscale goes away and how to move to the host's; off it, the rows of the tailnet go.
func (a *App) Tailnet(name string, port int) {
	ctx := context.Background()
	if name == "" {
		err := a.Store.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			return errors.Join(health.Clear(ctx, q, health.Of{}, health.Tailscale), health.Clear(ctx, q, health.Of{}, health.BuiltinTailscale))
		})
		if err != nil {
			slog.Error("clear health", "err", err)
		}
		return
	}
	text := fmt.Sprintf("the built-in Tailscale goes away in the next releases: install Tailscale on the host and run tailscale serve --bg %d and tailscale serve --bg --https=8443 %d, start deck with -public and that https address (DECK_DOMAIN in .env of deck's compose), then pair the phone again at the new address", port, port+1)
	slog.Warn(text)
	if err := health.Write(ctx, a.Store, health.Of{}, health.BuiltinTailscale, health.Warning, text); err != nil {
		slog.Error("write health", "err", err)
	}
}

// TailnetHealth records the state of deck on the owner's tailnet: the sign-in link while it waits for one, its https
// address once it is on it.
func (a *App) TailnetHealth(status, text, address string) {
	a.Feed.OnTailnet(address)
	if _, known := a.Auth.Origins().Named(address); address != "" && !known {
		a.Auth.Origins().Add(address, address+":8443")
		// The tailnet's https address is often the first a browser pairs at.
		if links, err := a.Owners.Welcome(context.Background(), a.Auth.Signed(context.Background())); err == nil {
			for _, l := range links {
				slog.Info("pair the first device", "link", l)
			}
		}
	}
	if err := health.Write(context.Background(), a.Store, health.Of{}, health.Tailscale, status, text); err != nil {
		slog.Error("write health", "err", err)
	}
}
