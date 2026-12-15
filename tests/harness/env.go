package harness

import (
	"cmp"
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/api"
	"deck2/internal/app"
	"deck2/internal/app/owners"
	"deck2/internal/auth"
	"deck2/internal/gateway"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/sandbox"
	"deck2/internal/store"
	"deck2/internal/upgrade"
)

// template is a base every migration ran on, made once by Main; a test's fresh home starts on a copy of it.
var template []byte

// migrateTemplate migrates a base in a folder of its own and keeps a copy of it as the template.
func migrateTemplate() error {
	dir, err := os.MkdirTemp("", "deck-template-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	st, err := store.Open(filepath.Join(dir, "deck.db"), nil, upgrade.Migrations, store.SyncOff)
	if err != nil {
		return err
	}
	to := filepath.Join(dir, "template.db")
	if err := cmp.Or(st.Backup(context.Background(), to), st.Close()); err != nil {
		return err
	}
	template, err = os.ReadFile(to)
	return err
}

// WithTTL keeps a confirmation of the owner a day, for tests of what waits that long.
func WithTTL(c *app.Config) { c.ConfirmTTL = 24 * time.Hour }

// Env is a deck of a test: its app, its API and second origin on local ports, the fake agent and clock it runs on.
type Env struct {
	T    *testing.T
	App  *app.App
	Fake *Fake
	URL  string
	// Side is the second origin: the frames of custom blocks.
	Side  string
	Clock *Clock
	// Home is the folder deck keeps its state in; a restart starts on it again.
	Home string
	// Browser is the folder of the fake browser server: its log of what it did.
	Browser string
	Names   map[int64]string
	// Probes counts the reads of deck.probe_list, a read every test deck has.
	Probes *atomic.Int64
	// Local is the address of deck by localhost, where no browser signs in; Here is deck.localhost, where a browser
	// of this machine pairs and signs in.
	Local, Here string
	// HereCookie is the cookie of the owner's browser at deck.localhost, which the owner's calls carry, of the passkey
	// local; Owner and cookie are those of the owner's browser at the https address of the test, paired on first use.
	HereCookie string
	local      *Passkey
	Owner      *Passkey
	cookie     string
	devices    map[string]string
	secure     *secure
	// checks are the catalog checks of the screens read through the harness, by project and screen.
	checks sync.Map
	opts   []Option
	wait   time.Duration
	stop   func(wait bool)
}

type probeIn struct {
	Days int64 `opt:"" desc:"Days"`
}

type ProbeRow struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// probe is deck.probe_list: two rows, and a count of its reads.
func probe(n *atomic.Int64) *registry.Command {
	return registry.Read("probe_list", "Probe", "Gives two rows and counts its reads.", registry.OwnerSide,
		func(context.Context, registry.Actor, probeIn) ([]ProbeRow, error) {
			n.Add(1)
			return []ProbeRow{{1, "a"}, {2, "b"}}, nil
		}).On("collection")
}

// Option sets up the deck of a test.
type Option func(*setup)

type setup struct {
	t         *testing.T
	home      string
	providers []func(home string) provider.Provider
	fake      *Fake
	bare      bool
	clock     *Clock
	cfg       []func(*app.Config)
	after     []func(*Env)
	before    []func(*Env)
	wait      time.Duration
	every     bool
	proxies   []string
	session   string
	local     *Passkey
	owner     *Passkey
	cookie    string
	nodes     []func(owners.Nodes) owners.Nodes
	client    string
}

// WithAgent runs the turns of agents on the fake agent script; without a provider deck runs on one that says ok.
func WithAgent(script Script) Option {
	f := &Fake{Script: script}
	return func(s *setup) {
		s.providers = append(s.providers, func(string) provider.Provider { return f })
		if s.fake == nil {
			s.fake = f
		}
	}
}

// WithNoAgents starts deck with none of the harness's own agents, as a machine with no CLI installed.
func WithNoAgents() Option {
	return func(s *setup) { s.bare = true }
}

// WithProvider adds built-in providers, the main one first.
func WithProvider(ps ...provider.Provider) Option {
	return func(s *setup) {
		for _, p := range ps {
			s.providers = append(s.providers, func(string) provider.Provider { return p })
			if f, ok := p.(*Fake); ok && s.fake == nil {
				s.fake = f
			}
		}
	}
}

// WithClock runs deck on a test clock: the one given, or a new one that reads t0.
func WithClock(c ...*Clock) Option {
	clock := &Clock{At: T0}
	if len(c) > 0 {
		clock = c[0]
	}
	return func(s *setup) {
		s.clock = clock
		s.cfg = append(s.cfg, func(cfg *app.Config) { cfg.Now = clock.Now })
	}
}

// BeforeStart does f on deck's home before deck starts: what a deck that stopped left there, such as a row it wrote
// as it died; deck then resumes it as it starts.
func BeforeStart(f func(e *Env)) Option {
	return func(s *setup) { s.before = append(s.before, f) }
}

// WithHome starts deck on a home folder of the test's choice, such as one a deck before left.
func WithHome(home string) Option {
	return func(s *setup) { s.home = home }
}

// WithConfig changes the config of deck before it starts.
func WithConfig(fs ...func(*app.Config)) Option {
	return func(s *setup) { s.cfg = append(s.cfg, fs...) }
}

// WithNodes wraps what deck's owners' side reads of its nodes, such as to hold a probe's answer.
func WithNodes(f func(owners.Nodes) owners.Nodes) Option {
	return func(s *setup) { s.nodes = append(s.nodes, f) }
}

// WithWait sets how long a wait of the test lasts, for real programs that take minutes.
func WithWait(d time.Duration) Option {
	return func(s *setup) { s.wait = d }
}

// OnEveryAddress serves deck on every address of the machine, as -addr 0.0.0.0:7700 does; Env.URL stays loopback.
func OnEveryAddress(s *setup) { s.every = true }

// WithProxies names the proxies before deck whose X-Forwarded-For it takes, as -proxy does.
func WithProxies(list ...string) Option {
	return func(s *setup) { s.proxies = list }
}

// LAN is an IPv4 address of this machine on its network, empty when it has none.
func LAN() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			return n.IP.String()
		}
	}
	return ""
}

// New starts deck for a test: its API on a local port, the master paused and on a quiet provider of its own.
func New(t *testing.T, opts ...Option) *Env {
	t.Helper()
	s := &setup{t: t}
	for _, o := range opts {
		o(s)
	}
	if s.home == "" {
		s.home = t.TempDir()
		if template != nil {
			l, err := deckhome.Open(s.home)
			if err == nil {
				err = deckhome.WriteFile(l.DB(), template)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(s.providers) == 0 && !s.bare {
		WithAgent(nil)(s)
	}
	ts, side := httptest.NewUnstartedServer(nil), httptest.NewUnstartedServer(nil)
	if s.every {
		listenEvery(t, ts, side)
	}
	port, sidePort := strconv.Itoa(ts.Listener.Addr().(*net.TCPAddr).Port), strconv.Itoa(side.Listener.Addr().(*net.TCPAddr).Port)
	base := "http://" + net.JoinHostPort("127.0.0.1", port)
	local := "http://" + net.JoinHostPort("localhost", port)
	here := "http://" + net.JoinHostPort(auth.HereName, port)
	browser := t.TempDir()
	self := Fakes
	c := app.Config{Home: s.home, MCPBase: base, QuestionWait: 5 * time.Second, ConfirmWait: 5 * time.Second, Sync: store.SyncOff,
		Browser: []string{"env", "DECK_FAKE_MCP=browser", "DECK_FAKE_DIR=" + browser, self}}
	probes := &atomic.Int64{}
	c.Commands = []*registry.Command{probe(probes)}
	c.Origins = auth.NewOrigins(auth.Origin{Main: base, Side: "http://" + net.JoinHostPort("127.0.0.1", sidePort)},
		auth.Origin{Main: local, Side: "http://" + net.JoinHostPort("localhost", sidePort)},
		auth.Origin{Main: here, Side: "http://" + net.JoinHostPort(auth.HereName, sidePort)})
	c.Sandbox = sandbox.New(deckhome.Layout(s.home))
	key, err := app.SecretsKey(KeyFile, s.home)
	if err != nil {
		t.Fatal(err)
	}
	c.SecretsKey = key
	c.Sandbox.Also.Read, c.Sandbox.Also.Write = []string{self}, []string{browser}
	for _, f := range s.cfg {
		f(&c)
	}
	var ps []provider.Provider
	for _, p := range s.providers {
		ps = append(ps, p(s.home))
	}
	if !s.bare {
		ps = append(ps, &Fake{ProviderName: "quiet", Script: func(context.Context, *Call) provider.Result { return provider.Result{Text: "ok"} }})
	}
	a, err := app.New(c, ps...)
	if err != nil {
		t.Fatal(err)
	}
	a.Asks.Poll = 20 * time.Millisecond
	for _, f := range s.nodes {
		a.Owners.Hub = f(a.Owners.Hub)
	}
	srv := api.New(a, clientFS(cmp.Or(s.client, ClientDir)), s.proxies)
	// A tool call still waiting when deck stops ends at the stop.
	calls, endCalls := context.WithCancel(context.Background())
	for _, h := range []*httptest.Server{ts, side} {
		h.Config.BaseContext = func(net.Listener) context.Context { return gateway.Serving(calls) }
	}
	side.Config.Handler = srv.Sandbox()
	side.Start()
	ts.Config.Handler = srv.Handler()
	ts.Start()
	e := &Env{T: t, App: a, URL: base, Side: "http://" + net.JoinHostPort("127.0.0.1", sidePort), Local: local, Here: here, Home: s.home, Fake: s.fake, Clock: s.clock, Names: map[int64]string{},
		Browser: browser, Probes: probes, HereCookie: s.session, local: s.local, Owner: s.owner, cookie: s.cookie, devices: map[string]string{}, opts: opts, wait: s.wait}
	var once sync.Once
	e.stop = func(wait bool) {
		once.Do(func() {
			for _, p := range ps {
				if f, ok := p.(*Fake); ok {
					f.mu.Lock()
					if len(f.broken) > 0 {
						t.Errorf("a call of the harness failed in a turn: %v", f.broken)
					}
					f.mu.Unlock()
				}
			}
			// The calls end once deck can no longer write, as after a crash.
			_ = a.Close()
			endCalls()
			e.secure.close()
			ts.CloseClientConnections()
			// A restart does not wait for the calls deck still served, as a crash would not.
			if !wait {
				_ = ts.Config.Close()
				_ = side.Config.Close()
				return
			}
			closeBounded(t, ts)
			closeBounded(t, side)
		})
	}
	t.Cleanup(func() { e.stop(true) })
	if e.HereCookie == "" {
		e.pairOwner()
	}
	// The master looks into failed processes on a provider of its own, so tests of failures see only their calls.
	if !s.bare {
		e.UseModels("master.on_error", "quiet")
	}
	// Its schedule stays out of the clocks of tests; a test of the master's own triggers resumes them.
	e.Must("deck.project_pause", map[string]any{"project": "master", "paused": true}, nil)
	for _, f := range s.after {
		f(e)
	}
	for _, f := range s.before {
		f(e)
	}
	a.Start(context.Background())
	return e
}

// Restart stops deck and starts it again on its home with its options and more; a provider in more takes the
// place of the old ones. Turns the old deck held stay running, as after a crash, and resume as it starts.
func (e *Env) Restart(more ...Option) *Env {
	e.T.Helper()
	e.stop(false)
	opts := append([]Option{}, e.opts...)
	if s := (&setup{t: e.T}); len(more) > 0 {
		for _, o := range more {
			o(s)
		}
		if len(s.providers) > 0 {
			opts = append(opts, func(s *setup) { s.providers, s.fake = nil, nil })
		}
	}
	owner := func(s *setup) { s.session, s.local, s.owner, s.cookie = e.HereCookie, e.local, e.Owner, e.cookie }
	e2 := New(e.T, append(append(opts, more...), WithHome(e.Home), owner)...)
	for id, n := range e.Names {
		e2.Names[id] = n
	}
	return e2
}

// Stop stops deck as an owner does, leaving its home to the test.
func (e *Env) Stop() { e.stop(true) }

// Project creates a project of a manifest and returns its id.
func (e *Env) Project(name, manifest string) int64 {
	e.T.Helper()
	var p struct{ ID int64 }
	e.Must("deck.project_create", map[string]any{"name": name, "manifest": manifest}, &p)
	e.Names[p.ID] = name
	e.GiveAtUse(name)
	return p.ID
}

// GiveAtUse answers always to the rights of a module whose always takes the owner's passkey but sending, as an owner
// who said so before: a test whose subject is not the question at first use starts from it.
func (e *Env) GiveAtUse(project string) {
	e.T.Helper()
	var rows []struct {
		Right, Who, Subject, Answer string
		Subjects                    []string
		Declared                    bool
		Key                         bool
	}
	e.Must("deck.rights_list", map[string]any{"project": project}, &rows)
	for _, r := range rows {
		if r.Declared && r.Key && r.Right != "send" && r.Answer == "" {
			in := map[string]any{"project": project, "right": r.Right, "who": r.Who, "subject": r.Subject, "answer": "always"}
			if len(r.Subjects) > 0 {
				in["subjects"] = r.Subjects
			}
			e.Must("deck.right_set", in, nil)
		}
	}
}

// Run runs a command of a project without input and returns its process.
func (e *Env) Run(project int64, command string) int64 {
	e.T.Helper()
	return e.Start(e.Names[project], command, nil)
}

// Start runs a command of a project with input and returns its process.
func (e *Env) Start(project, command string, input map[string]any) int64 {
	e.T.Helper()
	if input == nil {
		input = map[string]any{}
	}
	var r struct{ Process int64 }
	e.Must(project+"."+command, input, &r)
	return r.Process
}

func (e *Env) ProjectID(name string) int64 {
	for id, n := range e.Names {
		if n == name {
			return id
		}
	}
	e.T.Fatalf("no project %s", name)
	return 0
}

func ProcessInput(t *testing.T, e *Env, id int64) map[string]any {
	t.Helper()
	p, err := e.App.Store.Q.GetProcess(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	in := map[string]any{}
	_ = json.Unmarshal([]byte(p.Input), &in)
	return in
}

// DeckSecretPath is a file of a secret of deck in its state, which no foreign process may read.
func DeckSecretPath(home string) string {
	return filepath.Join(deckhome.Layout(home).State(), "secret")
}

// listenEvery moves both servers onto every address, on ports of the system.
func listenEvery(t *testing.T, servers ...*httptest.Server) {
	for _, ts := range servers {
		ln, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		_ = ts.Listener.Close()
		ts.Listener = ln
	}
}

// closeBounded closes a server of a test, cutting the connections a page opens again meanwhile, such as its live
// channel, and gives up after a while so a failed test does not hold its package.
func closeBounded(t *testing.T, ts *httptest.Server) {
	done := make(chan struct{})
	go func() {
		ts.Close()
		close(done)
	}()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	end := time.After(30 * time.Second)
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			ts.CloseClientConnections()
		case <-end:
			t.Logf("the server of the test at %s did not close in 30 s; left open", ts.URL)
			return
		}
	}
}

// pairOwner pairs the owner's browser at deck.localhost by a code deck pair writes, with a passkey of its own.
func (e *Env) pairOwner() {
	e.T.Helper()
	code, _, err := e.App.Auth.Code(0, auth.Browser, "Mac")
	if err != nil {
		e.T.Fatal(err)
	}
	e.local = NewPasskey()
	if e.HereCookie, err = e.local.Pair(e.URL, e.Here, code, "Mac"); err != nil {
		e.T.Fatal(err)
	}
}

// signIn signs the owner in again once the session of a call ran out, with the passkey, as the client does; a
// browser revoked since pairs again.
func (e *Env) signIn() {
	e.T.Helper()
	if s, err := e.local.Login(e.URL, e.Here); err == nil {
		e.HereCookie = s
		return
	}
	e.pairOwner()
}

// Grant answers always, as the owner, to a right of a module on each subject.
func (e *Env) Grant(project, right string, subjects ...string) {
	e.T.Helper()
	for _, s := range subjects {
		e.Must("deck.right_set", map[string]any{"project": project, "right": right, "subject": s, "answer": "always"}, nil)
	}
}
