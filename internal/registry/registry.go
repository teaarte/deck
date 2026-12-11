package registry

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"deck2/internal/words"
	"deck2/schemas"
)

// Who may call a command: any caller, which is what a project command declares by default; the owner, the
// master and agents, which builtins and tools take; or the owner side; or the owner alone.
var (
	AnyCaller = []string{Owner, Master, Agent, Trigger}
	Everyone  = []string{Owner, Master, Agent}
	OwnerSide = []string{Owner, Master}
	OwnerOnly = []string{Owner}
)

// Need is a right of deck's catalog a call needs: its name, whom of a network, the subject and its print, which always
// holds to; Asked is met by the owner's answer to its own request (decide), not by always, a press or a work's yes.
type Need struct {
	Right   string `json:"right"`
	Who     string `json:"who,omitempty"`
	Subject string `json:"subject"`
	Print   string `json:"print,omitempty"`
	Asked   bool   `json:"asked,omitempty"`
	// Given says deck answers always to the need when the call is made, so a call explained reads it so.
	Given bool `json:"-"`
}

// Subject is what a call acts on beside its input, as it is now: the print an answer holds to, where it goes or what
// it changes for the owner, a line a place.
type Subject struct {
	Print string `json:"print,omitempty"`
	Where string `json:"where,omitempty"`
	// Document and Revision are the document a call writes and its revision as it is now; zero for a new one.
	Document int64 `json:"-"`
	Revision int64 `json:"-"`
	// Changes are the places the call changes; nil when deck cannot tell, empty when it changes nothing.
	Changes []string `json:"changes,omitempty"`
	// Sets name the places it sets: a later call of the same caller that sets all of them replaces it while it waits.
	Sets []string `json:"-"`
	// InForce says what the call would make is so already.
	InForce bool `json:"-"`
	// Unseen marks a subject deck did not look at, since that reaches out: its print is unknown.
	Unseen bool `json:"-"`
	// Instructs says the call rewrites what deck runs: an instruction of an enabled module or of the workspace.
	Instructs bool `json:"-"`
	// Acting says the gateway decides a call it makes, not one it explains; Needs writes nothing when false.
	Acting bool `json:"-"`
	// Module is the module whose prompt, skill, script or manifest the call rewrites; zero for the workspace's and for
	// a custom block.
	Module int64 `json:"-"`
	// Widens marks a save of a manifest that declares a right, a subject of one or a url the module does not declare now.
	Widens bool `json:"-"`
	// Diff are the lines of the change of a document, Cut when they stop short of its end.
	Diff []string `json:"diff,omitempty"`
	Cut  bool     `json:"-"`
	// Refused is the command's own refusal of the change, seen before the call is made.
	Refused error `json:"-"`
}

// At is where a call's subject is looked at: its workspace and project, and whether deck may reach out to see it.
type At struct {
	Workspace, Project int64
	Look               bool
}

// Builtin is the name prefix of commands implemented in Go.
const Builtin = schemas.Builtin

// Deck is the name of deck's command name: deck.<name>.
func Deck(name string) string { return Builtin + "." + name }

// IsBuiltin says a command name is one of deck's.
func IsBuiltin(name string) bool { return strings.HasPrefix(name, Builtin+".") }

// EmptyInput is the input schema of a command that takes nothing.
var EmptyInput = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)

type Handler func(ctx context.Context, a Actor, in json.RawMessage) (any, error)

type Command struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Input       json.RawMessage `json:"input"`
	Result      json.RawMessage `json:"result,omitempty"`
	Callers     []string        `json:"callers"`
	ProjectID   int64           `json:"-"`
	// Words are the translations of the texts of a command of a module by language, from its manifest.
	Words map[string]map[string]string `json:"-"`
	// Readable marks a builtin command that changes nothing; such a command fills a screen block. Topics are
	// the events after which its result may differ.
	Readable bool     `json:"-"`
	Topics   []string `json:"-"`
	// Gate is how the gateway decides a call that may need a right of deck's catalog.
	Gate Gate `json:"-"`
	// Answer is what the tool of a builtin tells an agent beyond its description: its answer and an example input.
	Answer string `json:"-"`

	Handler Handler `json:"-"`
	// Sender is the handler of a command whose calls act outside deck, set by Sends in place of Handler.
	Sender Sender `json:"-"`
	schema *jsonschema.Schema
	// params are the parameters Def read from the input struct; json the fields of the input that hold a JSON text.
	params []Param
	json   []string
	// brief are the fields of each row a list read gives a process's call that asks for none (Shortly).
	brief []string
	// shape is the rows and fields of a read's result.
	shape shape
	// follows are the reads of deck whose topics this read follows too.
	follows []string
	// foreign marks an input schema from elsewhere, not held to App Intents types; retries one that takes a retry key;
	// untokened one no automation token calls; page one a page reads that is not a read of its own.
	foreign, retries, keyed, untokened, page bool
	// untooled marks a read no agent's turn gets as a tool.
	untooled bool
	// stays marks a command whose calls need no right of the catalog: they stay in deck; secret one whose answer is.
	stays, secret bool
	// fresh says which calls of the command take the owner's fresh passkey; nil none. confirms words such a call.
	fresh    func(ctx context.Context, a Actor, input json.RawMessage) (bool, error)
	confirms func(ctx context.Context, a Actor, input json.RawMessage) string
	// fields are the properties of its input schema, which the identity of a call keeps; nil keeps them all.
	fields []string
	// asked marks a schema the registry gave the field why, owns one with a why of its own.
	asked, owns bool
}

// Loose declares a command not written in Go: of a module, an HTTP tool, an MCP server or the browser, its input
// schema given whole; Prepare checks it.
func Loose(name, title, desc string, callers []string, input json.RawMessage, h Handler) *Command {
	return &Command{Name: name, Title: title, Description: desc, Callers: callers, Input: input, Handler: h}
}

// Reached is how far a call of a command that acts outside deck got.
type Reached int

const (
	// NotReached is a call that did not leave deck.
	NotReached Reached = iota
	// Answered is a call the other side answered, with an error or not.
	Answered
	// Lost is a call that left deck and whose answer did not come: its outcome is unknown.
	Lost
)

// Sent is what the handler of a command that acts outside deck says of a call beside its result: how far it got and
// where it went on the other side, such as an id the other side gave or a page.
type Sent struct {
	Reached Reached
	At      string
}

// Sender is the handler of a command whose calls act outside deck.
type Sender func(ctx context.Context, a Actor, in json.RawMessage) (any, Sent, error)

// Sends makes s the handler of a command whose calls act outside deck: the gateway writes the intent of a call before
// s runs and its outcome by what s says after.
func (c *Command) Sends(s Sender) *Command {
	c.Sender, c.Handler = s, nil
	return c
}

// Unsent is s as the handler of a command of the same kind whose calls stay within what its module holds.
func Unsent(s Sender) Handler {
	return func(ctx context.Context, a Actor, in json.RawMessage) (any, error) {
		out, _, err := s(ctx, a, in)
		return out, err
	}
}

// Stays declares that a call of the command needs no right of deck's catalog: what it does stays in deck.
func (c *Command) Stays() *Command {
	c.stays = true
	return c
}

// Fresh declares the calls of the command that change deck's trust for long and so take the owner's passkey touched
// within FreshKey: those when says, all calls for nil.
func (c *Command) Fresh(when func(ctx context.Context, a Actor, input json.RawMessage) (bool, error)) *Command {
	if when == nil {
		when = func(context.Context, Actor, json.RawMessage) (bool, error) { return true, nil }
	}
	c.fresh = when
	return c
}

// Confirms gives the owner's words of a call that takes the passkey, which the touch confirms; the title without it.
func (c *Command) Confirms(words func(ctx context.Context, a Actor, input json.RawMessage) string) *Command {
	c.confirms = words
	return c
}

// Secret says what a call of the command gives is a secret, as a token, so deck keeps it nowhere to give it twice.
func (c *Command) Secret() bool { return c.secret }

// Secretive declares that what a call of the command gives is a secret.
func (c *Command) Secretive() *Command {
	c.secret = true
	return c
}

type shortKey struct{}

// Shortly marks whether the calls of ctx are a process's own, an agent's or a script's: a list read gives them its
// brief rows unless they ask for fields.
func Shortly(ctx context.Context, on bool) context.Context {
	return context.WithValue(ctx, shortKey{}, on)
}

func short(ctx context.Context) bool { on, _ := ctx.Value(shortKey{}).(bool); return on }

// Gated says a call of the command may need a right of the catalog, so the gateway decides it.
func (c *Command) Gated() bool { return c.Gate.Needs != nil }

// Traits are the command's marks beside its schemas and gate, sorted by name: flags, the fields a read gives by
// default and those the identity of a call keeps.
func (c *Command) Traits() []string {
	var out []string
	for _, t := range []struct {
		on   bool
		name string
	}{{len(c.brief) > 0, "brief:" + strings.Join(c.brief, ",")}, {len(c.fields) > 0, "fields:" + strings.Join(c.fields, ",")},
		{c.foreign, "foreign"}, {c.fresh != nil, "fresh"}, {c.page, "page"}, {c.Readable, "read"}, {c.retries, "retried"},
		{c.stays, "stays"}, {c.untokened, "untokened"}, {c.untooled, "untooled"}} {
		if t.on {
			out = append(out, t.name)
		}
	}
	return out
}

// Foreign marks a command whose input schema comes from elsewhere: it is not held to App Intents types.
func (c *Command) Foreign() *Command {
	c.foreign = true
	return c
}

// NoTokens keeps a command from automation tokens, whatever commands they list.
func (c *Command) NoTokens() *Command {
	c.untokened = true
	return c
}

// Answers gives a builtin the shape of its answer and an example input its tool tells an agent.
func (c *Command) Answers(text string) *Command {
	c.Answer = text
	return c
}

// Page marks a command a page of the client reads that changes nothing, though not a read with topics.
func (c *Command) Page() *Command {
	c.page = true
	return c
}

// Untooled keeps a read of the owner's pages out of the tools of a turn; a screen the master reads still reads it.
func (c *Command) Untooled() *Command {
	c.untooled = true
	return c
}

// Tooled says an agent's turn gets the command as a tool.
func (c *Command) Tooled() bool { return !c.untooled }

// Reads says a caller that changes nothing may call the command.
func (c *Command) Reads() bool { return c.Readable || c.page }

// Retried gives a command of a module the retry key in its input; the registry hands it to the handler as Actor.Key.
func (c *Command) Retried() *Command {
	c.retries = true
	return c
}

// RetryKey is the optional input field of the commands of modules: a call with the key of a running process
// returns it.
const RetryKey = "retry_key"

// Gate is what the gateway asks a command about a call before it decides: what the call acts on, the rights it needs,
// how deck takes it back and how long its question stays open.
type Gate struct {
	// Subject is what a call acts on beside its input, as it is now, so an old yes does not make a changed call.
	Subject func(ctx context.Context, at At, input json.RawMessage) Subject
	// Needs are the rights a call needs, any one of which met lets it run; none when this call stays in deck. An error
	// refuses the call before anyone is asked.
	Needs func(ctx context.Context, a Actor, s Subject, input json.RawMessage) ([]Need, error)
	// Undo is the call that takes a call back, as things stand before it is made; false when deck cannot.
	Undo func(ctx context.Context, workspace int64, input json.RawMessage) (string, json.RawMessage, bool)
	// Term is how long a question about a call stays open; the workspace's term when zero.
	Term time.Duration
	// Brings is where the text a call gives back comes from, which marks the turn that reads it.
	Brings From
	// Keeps is what a save that expired or went stale keeps, given where and on what it was asked; false for nothing.
	Keeps func(ctx context.Context, at At, s Subject, input json.RawMessage) (Keep, bool)
	// Revises says a call writes a revision of a document, which carries its writer's mark: true for an edit of parts.
	Revises func(input json.RawMessage) bool
	// Numbers says a call writes records whose fields hold no free text (manifest.FreeText), as things stand now.
	Numbers func(ctx context.Context, a Actor, input json.RawMessage) bool
}

// Keep is the whole text a save would have written and the revision it was written from; Edits marks that text as the
// revision's own with parts replaced.
type Keep struct {
	Text     string
	Revision int64
	Edits    bool
	// Name, Kind and Project are the document a save would have created: its project zero for the workspace's.
	Name, Kind string
	Project    int64
}

// From is where the text a call gives back to a turn comes from.
type From string

const (
	// FromDeck is text deck or the owner wrote, or the caller's own: it marks no turn.
	FromDeck From = "deck"
	// FromData is the data of the module, process or topic the call reads: untrusted when theirs holds untrusted text.
	FromData From = "data"
	// FromOutside is an answer from outside deck: a page, a tool's, an MCP server's, a browser's.
	FromOutside From = "outside"
)

// Brings declares where the text a call of the command gives back comes from.
func (c *Command) Brings(f From) *Command {
	c.Gate.Brings = f
	return c
}

// About gives the command what a call of it acts on, as the gateway asks it before it decides.
func (c *Command) About(subject func(ctx context.Context, at At, input json.RawMessage) Subject) *Command {
	c.Gate.Subject = subject
	return c
}

// Keeping declares what a call of the command keeps when it expires or goes stale.
func (c *Command) Keeping(keeps func(ctx context.Context, at At, s Subject, input json.RawMessage) (Keep, bool)) *Command {
	c.Gate.Keeps = keeps
	return c
}

// Revising declares that a call of the command writes a revision of a document; parts says it edits parts.
func (c *Command) Revising(parts func(input json.RawMessage) bool) *Command {
	c.Gate.Revises = parts
	return c
}

// Whole is the parts of a command whose calls write a whole text.
func Whole(json.RawMessage) bool { return false }

// Writing declares which calls of the command write records of numbers, booleans and enumerations.
func (c *Command) Writing(numbers func(ctx context.Context, a Actor, input json.RawMessage) bool) *Command {
	c.Gate.Numbers = numbers
	return c
}

type numbersKey struct{}

// OnlyNumbers marks ctx as that of a call the gateway let through as a write of numbers (Gate.Numbers).
func OnlyNumbers(ctx context.Context) context.Context {
	return context.WithValue(ctx, numbersKey{}, true)
}

// Numbered says the call of ctx was let through as a write of numbers: its write refuses free text it finds.
func Numbered(ctx context.Context) bool { b, _ := ctx.Value(numbersKey{}).(bool); return b }

// Turns says an agent's turn or the master may call the command, so it declares what it brings into a turn.
func (c *Command) Turns() bool {
	return slices.Contains(c.Callers, Master) || slices.Contains(c.Callers, Agent)
}

// Modules yields the commands of a workspace not written in Go: those of module manifests, and deck's tools whose
// descriptions come from a running server under Builtin; project "" means all of them.
type Modules func(ctx context.Context, workspace int64, project string) ([]*Command, error)

type Registry struct {
	builtins map[string]*Command
	// reads are deck's builtin reads by name, with the topics of the reads they follow.
	reads   map[string]*Command
	modules Modules
	// key signs the calls a button deck drew allows; it is kept in deck's folder, so a restart keeps it.
	key []byte
	now func() time.Time
}

// New is a registry of the modules' commands beside deck's own; key signs the calls of buttons, now is deck's clock.
func New(modules Modules, key []byte, now func() time.Time) *Registry {
	return &Registry{builtins: map[string]*Command{}, reads: map[string]*Command{}, modules: modules, key: key, now: now}
}

// Add registers a builtin command; it panics on a malformed description.
func (r *Registry) Add(c *Command) {
	if !IsBuiltin(c.Name) || r.builtins[c.Name] != nil {
		panic("registry: bad or duplicate builtin " + c.Name)
	}
	if err := Prepare(c); err != nil {
		panic(err)
	}
	if c.Readable && r.reads[c.Name] == nil {
		panic("registry: read " + c.Name + " is not declared")
	}
	r.builtins[c.Name] = c
}

// Declare makes the reads among deck's commands known before they are added; a read that follows a topic deck does
// not publish panics.
func (r *Registry) Declare(given []*Command, topics []string) {
	// The reads are kept as copies, so the topics they follow join theirs and not those of the commands given.
	cs := make([]*Command, len(given))
	for i, c := range given {
		cp := *c
		cp.Topics = slices.Clone(c.Topics)
		cs[i] = &cp
	}
	for _, c := range cs {
		for _, name := range c.follows {
			i := slices.IndexFunc(cs, func(o *Command) bool { return o.Name == name && o.Readable })
			if i < 0 {
				panic("registry: read " + c.Name + " follows " + name + ", which is no read of deck")
			}
			for _, t := range cs[i].Topics {
				if !slices.Contains(c.Topics, t) {
					c.Topics = append(c.Topics, t)
				}
			}
		}
	}
	for _, c := range cs {
		if !c.Readable {
			continue
		}
		if err := Prepare(c); err != nil {
			panic(err)
		}
		if len(c.Topics) == 0 {
			panic("registry: read " + c.Name + " names no topic it follows")
		}
		for _, t := range c.Topics {
			if t != Static && !slices.Contains(topics, t) {
				panic("registry: read " + c.Name + " follows " + t + ", which deck does not publish")
			}
		}
		r.reads[c.Name] = c
	}
}

// Declared is the builtin read command name; nil when there is none.
func (r *Registry) Declared(name string) *Command { return r.reads[name] }

// Reads are deck's builtin reads, by name.
func (r *Registry) Reads() iter.Seq2[string, *Command] { return maps.All(r.reads) }

// Prepare checks a command description and compiles its input schema.
func Prepare(c *Command) error {
	if c.Title == "" || c.Description == "" {
		return fmt.Errorf("command %q: title and description are required", c.Name)
	}
	if (c.Handler == nil) == (c.Sender == nil) {
		return fmt.Errorf("command %q: give it one handler: Handler, or Sends for one whose calls act outside deck", c.Name)
	}
	if c.stays == c.Gated() && !c.Readable {
		return fmt.Errorf("command %q: declare the rights its calls need (Gate.Needs) or that it stays in deck (Stays)", c.Name)
	}
	if c.Turns() && c.Gate.Brings == "" {
		return fmt.Errorf("command %q: declare where the text its calls give a turn comes from (Brings)", c.Name)
	}
	if len(c.Input) == 0 {
		c.Input = EmptyInput
	}
	if err := schemas.CheckInput(c.Input); err != nil && !c.foreign {
		return fmt.Errorf("command %q input: %w", c.Name, err)
	}
	if c.retries && !c.keyed {
		in, err := withField(c.Input, RetryKey, "While a process of this command with the same key still runs, the call returns it instead of starting another")
		if err != nil {
			return fmt.Errorf("command %q input: %w", c.Name, err)
		}
		c.Input, c.Handler, c.keyed = in, keyed(c.Handler), true
	}
	if !c.asked {
		c.owns = hasField(c.Input, WhyKey)
	}
	if c.Gated() && !c.asked && !c.owns {
		in, err := withField(c.Input, WhyKey, whyField)
		if err != nil {
			return fmt.Errorf("command %q input: %w", c.Name, err)
		}
		c.Input, c.asked = in, true
	}
	s, err := compile(c.Name, c.Input)
	if err != nil {
		return fmt.Errorf("command %q input: %w", c.Name, err)
	}
	c.schema = s
	c.json = jsonFields(c.Input)
	c.fields = propertiesOf(c.Input)
	return nil
}

// propertiesOf are the names of the properties of an input schema that holds no others; nil when it may hold any.
func propertiesOf(in json.RawMessage) []string {
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Additional json.RawMessage            `json:"additionalProperties"`
	}
	if json.Unmarshal(in, &s) != nil || len(s.Properties) == 0 || len(s.Additional) > 0 && string(s.Additional) != "false" {
		return nil
	}
	return slices.Sorted(maps.Keys(s.Properties))
}

// Same is the one identity of a call of the command: the fields of its input its schema names, without the empty and
// null ones and the why it asks, keys sorted and numbers as they came, so calls that make the same compare equal.
func (c *Command) Same(input json.RawMessage) string {
	d := json.NewDecoder(bytes.NewReader(input))
	d.UseNumber()
	var v map[string]any
	if d.Decode(&v) != nil || v == nil {
		return "{}"
	}
	for k, x := range v {
		if x == nil || x == "" || Reserved(k) || k == WhyKey && !c.owns || c.fields != nil && !slices.Contains(c.fields, k) {
			delete(v, k)
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// WhyKey is the field of the input of a call that may wait for the owner's yes: why the caller asks, in its words.
const WhyKey = "why"

const whyField = "Why you call it, one short sentence for the owner in the language deck gives; required when the call waits for the owner's yes"

// hasField says an input schema has a property of the name.
func hasField(in json.RawMessage, name string) bool {
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	return json.Unmarshal(in, &s) == nil && s.Properties[name] != nil
}

// WhyOf is why a call asks, as its input says.
func WhyOf(input json.RawMessage) string {
	var in struct {
		Why json.RawMessage `json:"why"`
	}
	var why string
	if json.Unmarshal(input, &in) == nil && json.Unmarshal(in.Why, &why) != nil {
		why = string(in.Why)
	}
	return strings.TrimSpace(why)
}

// unasked is an input without the why the registry takes, which no command of its own reads.
func (c *Command) unasked(input json.RawMessage) json.RawMessage {
	if c.owns || !bytes.Contains(input, []byte(`"`+WhyKey+`"`)) {
		return input
	}
	var in map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil || in[WhyKey] == nil {
		return input
	}
	delete(in, WhyKey)
	out, _ := json.Marshal(in)
	return out
}

// withField is an input schema with an optional string field among its properties.
func withField(in json.RawMessage, name, desc string) (json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(in))
	d.UseNumber()
	var s map[string]any
	if err := d.Decode(&s); err != nil {
		return nil, err
	}
	props, _ := s["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
	}
	props[name] = map[string]any{"type": "string", "description": desc}
	s["properties"] = props
	return json.Marshal(s)
}

// keyed is a handler that gets the retry key of its input as Actor.Key and the input without it or the calls a press
// allows, which a trial that runs its handler past the gateway's entry may still carry.
func keyed(h Handler) Handler {
	return func(ctx context.Context, a Actor, input json.RawMessage) (any, error) {
		var in map[string]json.RawMessage
		if json.Unmarshal(input, &in) == nil && slices.ContainsFunc(slices.Collect(maps.Keys(in)), Reserved) {
			if in[RetryKey] != nil {
				_ = json.Unmarshal(in[RetryKey], &a.Key)
			}
			maps.DeleteFunc(in, func(k string, _ json.RawMessage) bool { return Reserved(k) })
			input, _ = json.Marshal(in)
		}
		return h(ctx, a, input)
	}
}

// Reserved says a field of an input is the registry's own, not of the command: the retry key, the calls a press
// allows, or the mark and the drawn button of a frame's call.
func Reserved(field string) bool {
	return field == RetryKey || field == AllowsKey || field == FrameKey || field == DrawnKey
}

// Added says a field of the input schema of the command is one the registry added: reserved, or the why it asks.
func (c *Command) Added(field string) bool { return Reserved(field) || field == WhyKey && c.asked }

// jsonFields are the properties of an input schema of format json.
func jsonFields(input json.RawMessage) []string {
	var s struct {
		Properties map[string]struct {
			Format string `json:"format"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(input, &s)
	var out []string
	for name, p := range s.Properties {
		if p.Format == "json" {
			out = append(out, name)
		}
	}
	return out
}

// List returns the commands the actor may call, sorted by name.
func (r *Registry) List(ctx context.Context, a Actor) ([]*Command, error) {
	var out []*Command
	for _, c := range r.builtins {
		if reachable(a, c) == nil {
			out = append(out, c)
		}
	}
	pcs, err := r.modules(ctx, a.Workspace, "")
	if err != nil {
		return nil, err
	}
	for _, c := range pcs {
		if reachable(a, c) == nil {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Titled is the title of the command in the owner's language, deck's one home of it: "" when it has none.
func (c *Command) Titled(lang string) string {
	return c.Tr(words.In(lang), lang, c.Title)
}

// Tr is a text of the command in a language: by the words of its module, else deck's, else as written.
func (c *Command) Tr(deck map[string]string, lang, text string) string {
	if w := c.Words[lang][text]; w != "" {
		return w
	}
	if w := deck[text]; w != "" {
		return w
	}
	return text
}

func (r *Registry) Lookup(ctx context.Context, workspace int64, name string) (*Command, error) {
	if c := r.builtins[name]; c != nil {
		return c, nil
	}
	project, _, ok := strings.Cut(name, ".")
	if ok {
		pcs, err := r.modules(ctx, workspace, project)
		if err != nil {
			return nil, err
		}
		for _, c := range pcs {
			if c.Name == name {
				return c, nil
			}
		}
	}
	if hint := CommandName(name); hint != "" {
		if _, err := r.Lookup(ctx, workspace, hint); err == nil {
			return nil, NotFound("unknown command %q; commands are named by project, as %q", name, hint)
		}
	}
	return nil, NotFound("unknown command %q", name)
}

// CommandName is the command name a tool name stands for, as an agent sees it: records_list, code__run.
func CommandName(tool string) string {
	switch {
	case strings.Contains(tool, "."):
		return ""
	case strings.Contains(tool, "__"):
		return strings.Replace(tool, "__", ".", 1)
	}
	return Deck(tool)
}

// NoCalls are the calls of a button deck drew that names none.
const NoCalls = "[]"

// AllowsKey is the field of an input a press of the owner gives the calls its button allows in; the registry takes it
// out into the actor, so no schema has it.
const AllowsKey = "allows"

// Allows takes the field of the calls a press allows out of the input of a call of name and verifies it: the owner's
// press of a button deck drew for name gives the actor its calls; another caller with the field is refused.
func (r *Registry) Allows(a Actor, name string, input json.RawMessage) (Actor, json.RawMessage, error) {
	signed, input := allows(input)
	frame, block, drawn, input := framed(input)
	switch {
	case frame && signed != "":
		return a, input, Invalid("%s never comes with a call of a custom block's frame", AllowsKey)
	case frame:
		return a, input, r.fits(block, name, drawn, input)
	case drawn != "":
		return a, input, Invalid("%s comes only with a call of a custom block's frame", DrawnKey)
	case signed == "":
	case a.Kind != Owner:
		return a, input, Invalid("%s comes only with a press of the owner", AllowsKey)
	default:
		calls, ok, live := r.verified(name, signed)
		if ok && !live && calls == NoCalls {
			// A button deck drew that named no calls still presses past its end: without the yes of a drawn button.
			return a, input, nil
		}
		if !ok || !live {
			return a, input, Refuse("%s comes only with a button deck drew for %s; press it again", AllowsKey, name)
		}
		a.Allows = calls
	}
	return a, input, nil
}

// Ready is the last check of a call of c the gateway let run: a write of a caller that reads is refused, a call that takes
// the owner's fresh passkey gets it; the actor and ctx are those its handler gets.
func (r *Registry) Ready(ctx context.Context, a Actor, c *Command, input json.RawMessage) (context.Context, Actor, error) {
	if a.ReadOnly && !c.Reads() {
		return ctx, a, Refuse("%s changes deck; this caller only reads", c.Name)
	}
	if err := r.passkey(ctx, a, c, input); err != nil {
		return ctx, a, err
	}
	a.Changes = a.Kind == Token && !c.Reads()
	if c.Reads() {
		ctx = inRead(ctx)
	}
	return ctx, a, nil
}

// passkey refuses a call that takes the owner's fresh passkey to a caller without one.
func (r *Registry) passkey(ctx context.Context, a Actor, c *Command, input json.RawMessage) error {
	if c.fresh == nil {
		return nil
	}
	need, err := c.fresh(ctx, a, input)
	switch {
	case err != nil:
		return err
	case !need || Touched(a, r.now()):
		return nil
	case a.Kind != Owner:
		return Refuse("%s changes what deck trusts for long, which only the owner does, with a passkey", c.Name)
	}
	what := c.Title
	if c.confirms != nil {
		what = cmp.Or(c.confirms(ctx, a, input), what)
	}
	return Unkeyed("%s: confirm it with your passkey, then it goes", what)
}

// allowsKept is how long at most a button deck drew allows its calls; its end is a whole day, so a screen redrawn
// that day gives the same field.
const allowsKept = 7 * 24 * time.Hour

// SignAllows is the field of the calls a button of command allows, as deck draws it, <mac>.<end>.<calls>: a client
// cannot make, move or keep one past its end.
func (r *Registry) SignAllows(command, calls string) string {
	end := strconv.FormatInt(r.now().Add(allowsKept).Truncate(24*time.Hour).Unix(), 10)
	return hex.EncodeToString(r.allowsMAC(command, end, calls)) + "." + end + "." + calls
}

// verified are the calls of a signed field when deck signed them for command (ok), and live while its end has not come.
func (r *Registry) verified(command, signed string) (calls string, ok, live bool) {
	mac, rest, ok1 := strings.Cut(signed, ".")
	end, calls, ok2 := strings.Cut(rest, ".")
	got, err := hex.DecodeString(mac)
	until, err2 := strconv.ParseInt(end, 10, 64)
	ok = ok1 && ok2 && err == nil && err2 == nil && hmac.Equal(got, r.allowsMAC(command, end, calls))
	return calls, ok, ok && r.now().Unix() < until
}

func (r *Registry) allowsMAC(command, end, calls string) []byte {
	m := hmac.New(sha256.New, r.key)
	m.Write([]byte(command + "\x00" + end + "\x00" + calls))
	return m.Sum(nil)
}

// allows takes the field of the calls a press allows out of an input.
func allows(input json.RawMessage) (string, json.RawMessage) {
	var in map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil || in[AllowsKey] == nil {
		return "", input
	}
	var out string
	_ = json.Unmarshal(in[AllowsKey], &out)
	delete(in, AllowsKey)
	b, _ := json.Marshal(in)
	return out, b
}

// FrameKey marks a call of a custom block's frame, with the id of its block; DrawnKey carries the button deck drew for
// that block, signed. The registry takes both out of the input.
const (
	FrameKey = "from_frame"
	DrawnKey = "drawn"
)

// Drawn is a button deck drew for a custom block, signed as SignAllows(DrawnKey, <its JSON>): block, command, fixed
// params, the fields the frame fills, those that name an item and the ids of the items.
type Drawn struct {
	Block   string         `json:"block"`
	Command string         `json:"command"`
	Params  map[string]any `json:"params,omitempty"`
	Fill    []string       `json:"fill,omitempty"`
	Items   []string       `json:"items,omitempty"`
	IDs     []string       `json:"ids,omitempty"`
}

// fits refuses a call of command name from the frame of block unless deck drew the button it carries for that block,
// that button is live, and the input has the button's fixed params, fields the frame fills and items it was given.
func (r *Registry) fits(block, name, drawn string, input json.RawMessage) error {
	if drawn == "" {
		return Refuse("a custom block's frame calls only a button deck drew for it; %s has none", name)
	}
	payload, ok, live := r.verified(DrawnKey, drawn)
	if !ok || !live {
		return Refuse("%s is not a live button deck drew for this custom block; open the screen again", name)
	}
	var d Drawn
	if decode(payload, &d) != nil || d.Block != block {
		return Refuse("%s is a button deck drew for another block", name)
	}
	if d.Command != name {
		return Refuse("the button deck drew for this block calls %s, not %s", d.Command, name)
	}
	var in map[string]any
	if decode(string(input), &in) != nil {
		return Invalid("the input of %s is not an object", name)
	}
	for k, v := range d.Params {
		if !same(in[k], v) {
			return Refuse("%s: the block's button fixes %s", name, k)
		}
	}
	for k, v := range in {
		if Reserved(k) {
			continue
		}
		if _, fixed := d.Params[k]; !fixed && !slices.Contains(d.Fill, k) {
			return Refuse("%s: %s is not a field this block fills", name, k)
		}
		if v != nil && slices.Contains(d.Items, k) && !slices.Contains(d.IDs, fmt.Sprint(v)) {
			return Refuse("%s: %s names an item this block was not given", name, k)
		}
	}
	return nil
}

// decode reads JSON with numbers as they came.
func decode(s string, v any) error {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	return d.Decode(v)
}

// same says two values decoded with numbers as they came are the same JSON.
func same(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// framed takes the mark of a frame's call and the button it carries out of an input.
func framed(input json.RawMessage) (frame bool, block, drawn string, out json.RawMessage) {
	var in map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil || in[FrameKey] == nil && in[DrawnKey] == nil {
		return false, "", "", input
	}
	_, frame = in[FrameKey]
	_ = json.Unmarshal(in[FrameKey], &block)
	_ = json.Unmarshal(in[DrawnKey], &drawn)
	delete(in, FrameKey)
	delete(in, DrawnKey)
	out, _ = json.Marshal(in)
	return frame, block, drawn, out
}

// Resolve checks the caller and the input but not the rights a call needs, which the gateway decides.
func (r *Registry) Resolve(ctx context.Context, a Actor, name string, input json.RawMessage) (*Command, json.RawMessage, error) {
	c, err := r.Lookup(ctx, a.Workspace, name)
	if err != nil {
		return nil, nil, err
	}
	if err := reachable(a, c); err != nil {
		return nil, nil, err
	}
	input, err = c.Validate(input)
	return c, input, err
}

// Validate checks an input against the command schema; an empty or null input is an empty object.
func (c *Command) Validate(input json.RawMessage) (json.RawMessage, error) {
	if t := bytes.TrimSpace(input); len(t) == 0 || string(t) == "null" {
		input = json.RawMessage(`{}`)
	}
	input = c.jsonText(c.unasked(input))
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(input))
	if err != nil {
		return nil, Invalid("input of %s is not JSON: %v", c.Name, err)
	}
	if err := c.schema.Validate(v); err != nil {
		return nil, Invalid("input of %s: %s; deck.command_describe gives its parameters", c.Name, schemaProblems(err))
	}
	return input, nil
}

// schemaProblems is each place an input breaks its schema, as "param: problem".
func schemaProblems(err error) string {
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return err.Error()
	}
	var out []string
	for _, u := range ve.BasicOutput().Errors {
		if u.Error == nil {
			continue
		}
		at := strings.TrimPrefix(u.InstanceLocation, "/")
		if at == "" {
			out = append(out, u.Error.String())
		} else {
			out = append(out, at+": "+u.Error.String())
		}
	}
	if len(out) == 0 {
		return err.Error()
	}
	return strings.Join(slices.Compact(out), "; ")
}

// jsonText turns the value of a json param, or of an input field of format json, that came as an object or a list
// into its JSON text.
func (c *Command) jsonText(input json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if len(c.json) == 0 || json.Unmarshal(input, &m) != nil {
		return input
	}
	changed := false
	for _, name := range c.json {
		if v := bytes.TrimSpace(m[name]); len(v) > 0 && (v[0] == '{' || v[0] == '[') {
			m[name], _ = json.Marshal(string(v))
			changed = true
		}
	}
	if !changed {
		return input
	}
	out, _ := json.Marshal(m)
	return out
}

// reachable reports whether the actor may call the command at all, before the gateway decides the rights it needs.
func reachable(a Actor, c *Command) error {
	if !slices.Contains(c.Callers, a.As()) {
		who := a.Kind
		if a.Run != "" {
			who += " (" + a.Run + ")"
		}
		return Refuse("%s cannot be called by %s; only %s may call it", c.Name, who, strings.Join(c.Callers, ", "))
	}
	if c.untokened && a.Kind == Token {
		return Refuse("%s is not open to automation tokens", c.Name)
	}
	if c.ProjectID != 0 && (a.Kind == Agent || a.Kind == Trigger) && a.ProjectID != c.ProjectID {
		return Refuse("%s belongs to another project", c.Name)
	}
	if !a.MayCall(c.Name) && a.Kind == Token {
		return Refuse("this automation token may not call %s", c.Name)
	}
	if !a.MayCall(c.Name) {
		return Refuse("the command of this agent does not list %s in its calls", c.Name)
	}
	if a.Trial && c.Gated() && c.Gate.Subject == nil {
		return Refuse("trial run: %s may need a right of deck's catalog, so it was declined", c.Name)
	}
	return nil
}

// Permits reports whether a list of command names allows a command; "x.*" allows every command under x.
func Permits(patterns []string, name string) bool {
	for _, p := range patterns {
		if p == name || p == "*" || strings.HasSuffix(p, ".*") && strings.HasPrefix(name, strings.TrimSuffix(p, "*")) {
			return true
		}
	}
	return false
}

// ToolName is the MCP tool name of a command: builtins drop the prefix, dots become "__" and other
// characters providers refuse in tool names become "_".
func ToolName(name string) string {
	if rest, ok := strings.CutPrefix(name, Builtin+"."); ok {
		return rest
	}
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, strings.ReplaceAll(name, ".", "__"))
}

// ToolDescription is what the tool of a command tells an agent: its description, then the answer of a builtin, or the
// result of a module's command and an input of the examples of its parameters.
func (c *Command) ToolDescription() string {
	parts := []string{c.Description, c.Answer}
	if res := resultText(c.Result); !IsBuiltin(c.Name) && res != "" {
		parts = append(parts, "Result of its process: "+res+".")
	}
	if ex := exampleInput(c.Input); ex != "" {
		parts = append(parts, "Example input: "+ex+".")
	}
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), " ")
}

// resultMost is the bytes of a result schema a tool gives whole; a longer one gives its fields and their types.
const resultMost = 500

// resultText is a result schema without its titles and descriptions, or past resultMost its fields and their types.
func resultText(raw json.RawMessage) string {
	var s any
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return ""
	}
	bare(s)
	b, _ := json.Marshal(s)
	if len(b) <= resultMost {
		return string(b)
	}
	var top struct {
		Type       any                        `json:"type"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	_ = json.Unmarshal(raw, &top)
	if len(top.Properties) == 0 {
		return typeText(top.Type)
	}
	var fields []string
	for _, name := range slices.Sorted(maps.Keys(top.Properties)) {
		var p struct {
			Type any `json:"type"`
		}
		_ = json.Unmarshal(top.Properties[name], &p)
		k, _ := json.Marshal(name)
		fields = append(fields, string(k)+": "+typeText(p.Type))
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// bare takes the titles and descriptions out of a schema and the schemas within it, not out of the names of fields.
func bare(s any) {
	m, ok := s.(map[string]any)
	if !ok {
		return
	}
	delete(m, "title")
	delete(m, "description")
	if props, ok := m["properties"].(map[string]any); ok {
		for _, p := range props {
			bare(p)
		}
	}
	for _, k := range []string{"items", "additionalProperties", "not"} {
		bare(m[k])
	}
	for _, k := range []string{"anyOf", "oneOf", "allOf", "prefixItems"} {
		if l, ok := m[k].([]any); ok {
			for _, x := range l {
				bare(x)
			}
		}
	}
}

// typeText is the type of a schema as a word, types joined by |; any when it names none.
func typeText(t any) string {
	switch t := t.(type) {
	case string:
		return t
	case []any:
		var ts []string
		for _, x := range t {
			if s, ok := x.(string); ok {
				ts = append(ts, s)
			}
		}
		if len(ts) > 0 {
			return strings.Join(ts, "|")
		}
	}
	return "any"
}

// exampleInput is an input of the first example of each parameter that gives some; empty when none does or a required
// one gives none, as a partial input copied whole would be refused.
func exampleInput(input json.RawMessage) string {
	var s struct {
		Properties map[string]struct {
			Examples []json.RawMessage `json:"examples"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if json.Unmarshal(input, &s) != nil {
		return ""
	}
	for _, r := range s.Required {
		if len(s.Properties[r].Examples) == 0 {
			return ""
		}
	}
	var fields []string
	for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
		if ex := s.Properties[name].Examples; len(ex) > 0 {
			var b bytes.Buffer
			if json.Compact(&b, ex[0]) == nil {
				k, _ := json.Marshal(name)
				fields = append(fields, string(k)+": "+b.String())
			}
		}
	}
	if len(fields) == 0 {
		return ""
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// Typed adapts a handler that takes a decoded input struct.
func Typed[T any](f func(ctx context.Context, a Actor, in T) (any, error)) Handler {
	return func(ctx context.Context, a Actor, raw json.RawMessage) (any, error) {
		var in T
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, Invalid("%v", err)
		}
		return f(inputLang(ctx, raw), a, in)
	}
}

func compile(name string, raw json.RawMessage) (*jsonschema.Schema, error) {
	return schemas.Compile(raw, "mem://input/"+name+".json")
}

// MaxBody is the largest body of a call.
const MaxBody = 32 << 20

// ReadBody reads the body of a call up to max bytes and answers 413 or 400 itself when it cannot.
func ReadBody(w http.ResponseWriter, r *http.Request, max int64) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		size := fmt.Sprintf("%d KB", max>>10)
		if max%(1<<20) == 0 {
			size = fmt.Sprintf("%d MB", max>>20)
		}
		http.Error(w, "deck: the body of a call is larger than "+size, http.StatusRequestEntityTooLarge)
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
	return body, err
}
