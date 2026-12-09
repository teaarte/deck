package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"deck2/internal/ask"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/nonce"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

const (
	ServerName  = provider.Server
	ApproveTool = "approve"
)

// Session is what the gateway knows about the process behind an MCP token, or about an automation token.
type Session struct {
	// Who is the caller: a process by registry.ProcessOf, with the calls its command lists and, once opened, the limit of
	// a call of its provider, or an automation token.
	Who registry.Actor
	// Submit is set when the process hands in its result with result_submit.
	Submit *Submit
	// Question is the question tool of the provider; the ask tool of the gateway is added for provider.AskTool.
	Question string
	// Approve serves the permission tool, for a provider whose CLI asks it about its own tools (provider.Prompts).
	Approve bool
	// Wait caps how long a call of the session waits for the owner, for a provider whose tool calls time out.
	Wait time.Duration
	// Heard hears each call of a tool of the session, a sign of the model that makes it.
	Heard func()

	// mu guards the result the session handed in and the caller of an automation token.
	mu sync.Mutex
}

// caller is the actor of the session now: an automation token's is that of its latest request.
func (s *Session) caller() registry.Actor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Who
}

// becomes makes act the caller of the session of an automation token.
func (s *Session) becomes(act registry.Actor) {
	s.mu.Lock()
	s.Who = act
	s.mu.Unlock()
}

type Config struct {
	QuestionWait time.Duration
	ConfirmWait  time.Duration
	// ConfirmTTL is deck's own wait of an unanswered confirmation when the owner set none and its tool sets no
	// term; zero keeps it open.
	ConfirmTTL time.Duration
	// Models is deck's proxy of models for a script of an actor.
	Models func(act registry.Actor) http.Handler
	// Progress is how often a long call of a tool tells a client that asked for it that it still runs.
	Progress time.Duration
	// Go runs work beside the calls unless deck stops.
	Go func(func(context.Context)) bool
	// Token is the actor of an automation token now, by its id; a revoked token fails.
	Token func(ctx context.Context, q *db.Queries, id int64) (registry.Actor, error)
	// Used hears each call deck makes for its caller, none made inside another call's run.
	Used func(act registry.Actor, c *registry.Command)
}

// Deps are what the gateway works with.
type Deps struct {
	Store    *store.Store
	Asks     *ask.Broker
	Bus      *events.Bus
	Registry *registry.Registry
}

// Gateway is deck's MCP server of processes and the HTTP entry of scripts. In memory it keeps sessions and what a
// restart may lose, each such field saying what a restart does to it; calls and asks are in the base.
type Gateway struct {
	cfg  Config
	st   *store.Store
	asks *ask.Broker
	reg  *registry.Registry

	mu sync.Mutex
	// sessions are the MCP sessions of live turns and scripts; a restart ends them with their turns.
	sessions map[string]*entry
	// owed counts the calls of each process that wait for the owner, which pause its ceiling; a restart ends the calls,
	// and Recover sets the ceiling of a resumed agent from its last output.
	owed map[int64]int
	// tokens are the MCP servers of automation tokens; a restart makes them again at their next request.
	tokens  map[int64]*automationEntry
	handler http.Handler
	// spend lets one call of a run held to its run_usd go at a time; a restart ends the calls it held apart.
	spend spend
	// rows writes the marks and the ceiling of the row of a process, set once by the runner of processes.
	rows Rows
	// answers are what frozen calls gave, by ask, until their callers are told or end; the journal keeps none, a restart
	// loses them.
	answers map[int64]held
}

// Rows writes the marks and the ceiling of the row of a process, which the runner of processes alone writes: what a
// call brought and that it wrote, in the transaction of the call, and the ceiling paused while calls wait for the owner.
type Rows interface {
	MarkRead(ctx context.Context, q *db.Queries, process int64, text string, from untrusted.From) error
	MarkWrote(ctx context.Context, q *db.Queries, process int64) error
	// Unveil marks a process by the network of its box when that has not marked it yet, as a call of it goes beyond
	// what its schemas cover.
	Unveil(ctx context.Context, process int64) error
	Ceiling(ctx context.Context, process int64, paused bool)
}

// Own makes rows the writer of the marks and the ceiling of the rows of processes.
func (g *Gateway) Own(rows Rows) { g.rows = rows }

type entry struct {
	session *Session
	server  *mcp.Server
	allowed []string
	tools   []string
	// commands are the commands its tools were made of, so a renew that changes nothing leaves them.
	commands string
	// refused are the last calls of a script deck answered with an error.
	refused []Refusal
	// lastOK says the last call of the script was answered without an error.
	lastOK bool
	// tally counts the requests the programs of its box sent through the door, by host.
	tally *tally
}

func New(cfg Config, deps Deps) *Gateway {
	g := &Gateway{cfg: cfg, st: deps.Store, asks: deps.Asks, reg: deps.Registry,
		sessions: map[string]*entry{}, tokens: map[int64]*automationEntry{}, owed: map[int64]int{},
		answers: map[int64]held{}}
	bus := deps.Bus
	g.handler = stateful(g.serverFor)
	bus.Follow(cfg.Go, []string{events.Projects, events.Tools}, func(ctx context.Context, _ int64, _ []string) { g.renew(ctx) })
	return g
}

// stateful serves the MCP servers of serverFor, whose sessions live an hour.
func stateful(serverFor func(*http.Request) *mcp.Server) http.Handler {
	return provider.Stateful(mcp.NewStreamableHTTPHandler(serverFor, &mcp.StreamableHTTPOptions{SessionTimeout: time.Hour}))
}

// renew gives the live sessions with an MCP server the commands it may call now, after a project changed: a new
// command is a tool at once, one taken out is gone; a session of a script has no server.
func (g *Gateway) renew(ctx context.Context) {
	g.mu.Lock()
	es := slices.Collect(maps.Values(g.sessions))
	g.mu.Unlock()
	for _, e := range es {
		if e.server == nil {
			continue
		}
		cmds, err := g.reg.List(ctx, e.session.Who)
		if err != nil || commandsOf(cmds) == e.commands {
			continue
		}
		g.mu.Lock()
		old := e.tools
		g.mu.Unlock()
		allowed, tools, err := g.retool(ctx, e.server, e.session, old)
		if err != nil {
			continue
		}
		g.mu.Lock()
		e.tools, e.allowed, e.commands = tools, allowed, commandsOf(cmds)
		g.mu.Unlock()
	}
}

// retool makes the tools of srv the commands s may call now, after old: a tool that stays is replaced in place, so
// live sessions keep it meanwhile, one taken out is gone; ask and result_submit stay whatever the commands.
func (g *Gateway) retool(ctx context.Context, srv *mcp.Server, s *Session, old []string) (allowed, tools []string, err error) {
	allowed, tools, err = g.addCommands(ctx, srv, s)
	if err != nil {
		return nil, nil, err
	}
	var gone []string
	for _, t := range old {
		switch {
		case t == AskTool || t == SubmitTool:
			tools, allowed = append(tools, t), append(allowed, provider.Qualify(t))
		case !slices.Contains(tools, t):
			gone = append(gone, t)
		}
	}
	srv.RemoveTools(gone...)
	return allowed, tools, nil
}

// Open issues the token of a session: an agent's is part of the MCP URL its provider connects to, a script's opens
// Handler.
func (g *Gateway) Open(ctx context.Context, s *Session) (string, error) {
	tok := nonce.Hex(16)
	if s.Who.Kind != registry.Token {
		s.Who.CallLimit = s.Wait
	}
	if s.Who.Run != "" {
		g.mu.Lock()
		g.sessions[tok] = &entry{session: s, tally: g.tallyOf(s.Who, s.Who.ProjectID, manifest.Programs)}
		g.mu.Unlock()
		return tok, nil
	}
	srv, allowed, tools, err := g.newServer(ctx, tok, s)
	if err != nil {
		return "", err
	}
	cmds, _ := g.reg.List(ctx, s.Who)
	g.mu.Lock()
	g.sessions[tok] = &entry{session: s, server: srv, allowed: allowed, tools: tools, commands: commandsOf(cmds),
		tally: g.tallyOf(s.Who, s.Who.ProjectID, manifest.Agents)}
	g.mu.Unlock()
	return tok, nil
}

// Close ends the session of tok and writes to the journal what its tally of hosts still holds.
func (g *Gateway) Close(tok string) {
	g.mu.Lock()
	e := g.sessions[tok]
	delete(g.sessions, tok)
	g.mu.Unlock()
	if e != nil {
		e.tally.flush()
	}
}

// Went counts a request the programs of the box of the session of tok sent through its door to host.
func (g *Gateway) Went(tok, host string) {
	g.mu.Lock()
	e := g.sessions[tok]
	g.mu.Unlock()
	if e != nil {
		e.tally.reach(host)
	}
}

// AllowedTools lists the gateway tools the provider may call without the approve round-trip, all of them, since the
// gateway decides each call itself.
func (g *Gateway) AllowedTools(tok string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.sessions[tok]; e != nil {
		return append([]string{}, e.allowed...)
	}
	return nil
}

// Tools lists the names of the registry tools the session behind the token exposes.
func (g *Gateway) Tools(tok string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.sessions[tok]; e != nil {
		return append([]string{}, e.tools...)
	}
	return nil
}

func PermissionTool() string { return provider.Qualify(ApproveTool) }

// ServeHTTP expects paths of the form /mcp/<token>; an existing MCP session is served under its own token, and
// another token gets none.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if sid := r.Header.Get("Mcp-Session-Id"); sid != "" && !g.owns(r, sid) {
		http.Error(w, "deck: no such session for this process", http.StatusNotFound)
		return
	}
	g.handler.ServeHTTP(w, r)
}

func (g *Gateway) owns(r *http.Request, sid string) bool {
	srv := g.serverFor(r)
	if srv == nil {
		return false
	}
	for s := range srv.Sessions() {
		if s.ID() == sid {
			return true
		}
	}
	return false
}

func (g *Gateway) serverFor(r *http.Request) *mcp.Server {
	tok := strings.TrimPrefix(r.URL.Path, "/mcp/")
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.sessions[tok]; e != nil {
		return e.server
	}
	return nil
}

// alive reports whether the process behind the token is still running, for calls that arrived before Unregister.
func (g *Gateway) alive(tok string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sessions[tok] != nil
}

var gone = &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "deck: this process has finished"}}}

type servingKey struct{}

// Serving is the base context of a server of deck: a tool call through it ends when stop ends, while other
// requests run on until they finish.
func Serving(stop context.Context) context.Context {
	return context.WithValue(context.Background(), servingKey{}, stop)
}

func (g *Gateway) newServer(ctx context.Context, tok string, s *Session) (*mcp.Server, []string, []string, error) {
	srv := mcp.NewServer(&mcp.Implementation{Name: ServerName, Version: "0"}, nil)
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/call" && !g.alive(tok) {
				return gone, nil
			}
			if method == "tools/call" && s.Heard != nil {
				s.Heard()
			}
			// The SDK hands a call a context that never ends; it ends at deck's stop.
			if base, ok := ctx.Value(servingKey{}).(context.Context); ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
				defer context.AfterFunc(base, cancel)()
			}
			return next(ctx, method, req)
		}
	})
	if s.Approve {
		srv.AddTool(&mcp.Tool{
			Name:        ApproveTool,
			Description: "Permission prompt handler used by deck.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"tool_name": map[string]any{"type": "string"}, "input": map[string]any{"type": "object"},
				"tool_use_id": map[string]any{"type": "string"}}, "required": []string{"tool_name", "input"}},
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return g.approve(ctx, s, req.Params.Arguments)
		})
	}
	allowed, tools, err := g.addCommands(ctx, srv, s)
	if s.Question == provider.AskTool {
		srv.AddTool(askTool(), func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return g.ask(ctx, s, req.Params.Arguments), nil
		})
		allowed, tools = append(allowed, provider.Qualify(AskTool)), append(tools, AskTool)
	}
	if s.Submit != nil {
		srv.AddTool(s.Submit.tool(), func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return s.Submit.handle(ctx, req)
		})
		allowed, tools = append(allowed, provider.Qualify(SubmitTool)), append(tools, SubmitTool)
	}
	return srv, allowed, tools, err
}

// Count is how many tools a session would have: its commands, the approval it serves, and the tools of a question and
// of the result it asks for.
func (g *Gateway) Count(ctx context.Context, s *Session) int {
	cmds, err := g.reg.List(ctx, s.caller())
	if err != nil {
		return 0
	}
	n := 0
	for _, c := range cmds {
		if c.Tooled() {
			n++
		}
	}
	if s.Approve {
		n++
	}
	if s.Question == provider.AskTool {
		n++
	}
	if s.Submit != nil {
		n++
	}
	return n
}

// CountOf is how many of deck's commands a turn of agent command cmd of project p has as tools, with the approval.
func (g *Gateway) CountOf(ctx context.Context, p db.Project, cmd *manifest.Command) int {
	who := registry.ModuleOf(p.WorkspaceID, p.ID)
	who.Commands = cmd.Executor.Calls
	if p.Builtin == 1 {
		who.Kind = registry.Master
	}
	return g.Count(ctx, &Session{Who: who})
}

// addCommands exposes the registry commands the session may call as tools of srv.
func (g *Gateway) addCommands(ctx context.Context, srv *mcp.Server, s *Session) (allowed, tools []string, err error) {
	cmds, err := g.reg.List(ctx, s.caller())
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]string{}
	for _, c := range cmds {
		if !c.Tooled() {
			continue
		}
		name := c.Name
		tool := registry.ToolName(name)
		if other, dup := seen[tool]; dup {
			slog.Error("gateway tool names collide; the second is left out", "tool", tool, "kept", other, "left", name)
			continue
		}
		var schema struct{ Type any }
		if json.Unmarshal(c.Input, &schema) != nil || schema.Type != "object" {
			slog.Error("gateway tool schema is not an object; the tool is left out", "tool", name)
			continue
		}
		seen[tool] = name
		tools = append(tools, tool)
		// No title: a model reads the name and the description, and every turn pays for the list.
		srv.AddTool(&mcp.Tool{Name: tool, Description: c.ToolDescription(), InputSchema: c.Input},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				defer g.progress(ctx, req)()
				return g.invoke(ctx, s, name, req.Params.Arguments), nil
			})
		allowed = append(allowed, provider.Qualify(tool))
	}
	return allowed, tools, nil
}

// progress tells a client that asked for it, each Progress until the call ends, that its call still runs, so a
// client that cuts idle calls waits for a long one; the func it returns stops it.
func (g *Gateway) progress(ctx context.Context, req *mcp.CallToolRequest) func() {
	tok := req.Params.GetProgressToken()
	if tok == nil || g.cfg.Progress <= 0 || req.Session == nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(g.cfg.Progress)
		defer t.Stop()
		for n := 1; ; n++ {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: tok, Progress: float64(n), Message: "still running"})
			}
		}
	}()
	return func() { close(done) }
}

func (g *Gateway) invoke(ctx context.Context, s *Session, name string, args json.RawMessage) *mcp.CallToolResult {
	who := s.caller()
	live := who.Token == 0 && who.Run == "" && who.ProcessID != 0
	out, err := g.Call(registry.WithPictures(ctx), Call{Who: who, Command: name, Input: args, Live: live, short: byProcess(who)})
	if err != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
	}
	b, _ := json.Marshal(out)
	res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}, Meta: effectOf(out)}
	if s, ok := out.Data.(registry.Short); ok {
		res.Content = append(res.Content, &mcp.TextContent{Text: s.Left()})
	}
	if p, ok := out.Data.(registry.Pictured); ok {
		for _, pic := range p.Pictures() {
			res.Content = append(res.Content, &mcp.ImageContent{MIMEType: pic.Type, Data: pic.Data})
		}
	}
	return res
}

// byProcess says the caller is a process, an agent's turn or a script, not an automation token nor a trigger.
func byProcess(who registry.Actor) bool {
	return who.ProcessID != 0 && who.Token == 0 && who.Kind != registry.Trigger
}

// effectOf is the _meta of an answer of a tool: what the call did, the process it started, the ask it waits on.
func effectOf(r registry.Result) mcp.Meta {
	m := mcp.Meta{"effect": string(r.Effect)}
	if r.Process != 0 {
		m["process"] = r.Process
	}
	if r.Ask != 0 {
		m["ask"] = r.Ask
	}
	return m
}

func (g *Gateway) log(ctx context.Context, s *Session, tool string, right registry.Need, outcome, params string) {
	g.journal(ctx, s.Who, s.Who.ProjectID, tool, right, outcome, params, "")
}

// journal writes a line of a call with the right it needs and the subject of that right.
func (g *Gateway) journal(ctx context.Context, act registry.Actor, project int64, tool string, right registry.Need, outcome, params, errText string) {
	err := g.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		_, err := q.LogToolCall(ctx, g.lineOf(act, project, tool, right, outcome, params, errText))
		return err
	})
	if err != nil {
		slog.Error("journal", "tool", tool, "err", err)
	}
}

// lineOf is the line of a call of tool by act in the journal.
func (g *Gateway) lineOf(act registry.Actor, project int64, tool string, right registry.Need, outcome, params, errText string) db.LogToolCallParams {
	return db.LogToolCallParams{CreatedAt: store.Time(g.st.Now()), WorkspaceID: act.Workspace, ProcessID: store.ID(act.ProcessID), ProjectID: store.ID(project), Actor: act.Author(),
		Who: RefOf(act).String(), Tool: tool, Need: right.Right, Subject: right.Subject, Count: 1, Outcome: outcome, Params: params, Error: errText}
}

// Command looks a registry command up for callers that need its declaration.
func (g *Gateway) Command(ctx context.Context, workspace int64, name string) (*registry.Command, error) {
	return g.reg.Lookup(ctx, workspace, name)
}

// commandsOf is what tools a list of commands makes, to compare.
func commandsOf(cmds []*registry.Command) string {
	var b strings.Builder
	for _, c := range cmds {
		fmt.Fprintf(&b, "%s\x00%s\x00%s\n", c.Name, c.ToolDescription(), c.Input)
	}
	return b.String()
}
