package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/expr-lang/expr/vm"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const FormatVersion = 19

type Manifest struct {
	Version     int          `json:"version"`
	Collections []Collection `json:"collections,omitempty"`
	Commands    []Command    `json:"commands,omitempty"`
	Scripts     []Script     `json:"scripts,omitempty"`
	Triggers    []Trigger    `json:"triggers,omitempty"`
	Tools       Tools        `json:"tools,omitzero"`
	Screens     []Screen     `json:"screens,omitempty"`
	// Widget is the card of the project on the tiles; nil leaves the card the cover of the module.
	Widget *Widget  `json:"widget,omitempty"`
	Menu   []string `json:"menu,omitempty"`
	Icon   string   `json:"icon,omitempty"`
	Title  string   `json:"title,omitempty"`
	// I18n translates the texts the owner sees, by language and then by the text as the manifest writes it.
	I18n map[string]map[string]string `json:"i18n,omitempty"`
	// Rights are what the module may ask the owner for, each with why; a declaration grants nothing.
	Rights []Declared `json:"rights,omitempty"`
	// Writes are the documents of the project its agents and scripts write besides artifacts and memory: a name, or a
	// folder ending in "/" for all under it.
	Writes []string `json:"writes,omitempty"`

	// Revision is the stored revision the manifest was read from; 0 when it was not read from the base.
	Revision int64 `json:"-"`

	collections map[string]*Collection
	commands    map[string]*Command
	scripts     map[string]*Script
	// text is the manifest as Parse read it.
	text []byte
	// warnings are problems a read lets pass and a save refuses.
	warnings []string
}

type Collection struct {
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Schema        json.RawMessage `json:"schema"`
	Key           string          `json:"key"`
	Display       string          `json:"display,omitempty"`
	Immutable     []string        `json:"immutable,omitempty"`
	RetentionDays int             `json:"retention_days,omitempty"`
	Migration     string          `json:"migration,omitempty"`
	// Folder is the folder of a record in the data folder, an expression such as 'videos/' + slug; it goes with
	// the record. Parent names the collection a record belongs to and the key of its record there.
	Folder string  `json:"folder,omitempty"`
	Parent *Parent `json:"parent,omitempty"`

	fields      []string
	keyFields   []string
	keyProg     *vm.Program
	displayProg *vm.Program
	folderProg  *vm.Program
	parentProg  *vm.Program
	schema      *jsonschema.Schema
}

// Parent is the collection the records of a collection belong to, and the expression of the key of the record
// of each there; a record goes with its parent.
type Parent struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

// FreeProvider as the provider of a command puts the free models of the workspace first.
const FreeProvider = "free"

type Command struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Undo is the command or tool of the module that takes a call of this one back; it gives no right.
	Undo           string          `json:"undo,omitempty"`
	Input          json.RawMessage `json:"input,omitempty"`
	Result         json.RawMessage `json:"result,omitempty"`
	Callers        []string        `json:"callers,omitempty"`
	Requires       []string        `json:"requires,omitempty"`
	Provider       string          `json:"provider,omitempty"`
	TimeoutMinutes int             `json:"timeout_minutes,omitempty"`
	// Runs is RunsOne, the default, for a command whose next call waits until the run before it has ended, RunsMany
	// for one whose runs go side by side.
	Runs     string   `json:"runs,omitempty"`
	Executor Executor `json:"executor"`

	input  *jsonschema.Schema
	result *jsonschema.Schema
}

// RunsOne is a command that runs one at a time, RunsMany one whose runs go side by side.
const (
	RunsOne  = "one"
	RunsMany = "many"
)

type Executor struct {
	Type       string   `json:"type"`
	Prompt     string   `json:"prompt,omitempty"`
	PromptFile string   `json:"prompt_file,omitempty"`
	Skills     []string `json:"skills,omitempty"`
	// Calls, when set, are the registry commands an agent may call, as names or prefixes such as deck.*.
	Calls  []string `json:"calls,omitempty"`
	Script string   `json:"script,omitempty"`
	Tool   string   `json:"tool,omitempty"`
	Folder Folder   `json:"folder,omitzero"`
	// Kind is what a model executor makes; Model an @role or a model of the owner, the kind's assignment when empty;
	// Options are fields deck adds to its request as they are.
	Kind    string         `json:"kind,omitempty"`
	Model   string         `json:"model,omitempty"`
	Options map[string]any `json:"options,omitempty"`
}

// Folder names the project folder an agent works in; Only is the one folder of a project with a single folder.
type Folder struct {
	Only bool
	Name string
}

func (f Folder) IsZero() bool { return !f.Only && f.Name == "" }

func (f Folder) MarshalJSON() ([]byte, error) {
	if f.Name != "" {
		return json.Marshal(f.Name)
	}
	return json.Marshal(f.Only)
}

func (f *Folder) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case bool:
		*f = Folder{Only: v}
	case string:
		*f = Folder{Name: v}
	default:
		return fmt.Errorf("folder is true or the name of a project folder")
	}
	return nil
}

type Script struct {
	Name           string    `json:"name"`
	File           string    `json:"file"`
	Runtime        string    `json:"runtime"`
	Programs       []Program `json:"programs,omitempty"`
	TimeoutMinutes int       `json:"timeout_minutes,omitempty"`
}

// Program is a program a script needs on the machine; Install says how the owner installs it.
type Program struct {
	Name    string `json:"name"`
	Install string `json:"install,omitempty"`
}

func (p *Program) UnmarshalJSON(b []byte) error {
	if json.Unmarshal(b, &p.Name) == nil {
		return nil
	}
	type plain Program
	return json.Unmarshal(b, (*plain)(p))
}

type Trigger struct {
	Command string `json:"command"`
	Cron    string `json:"cron,omitempty"`
	After   string `json:"after,omitempty"`
	// On is an event of deck: OnMessage, OnFailure or OnTheme only the built-in project answers, OnAsk any.
	On         string         `json:"on,omitempty"`
	Params     map[string]any `json:"params,omitempty"`
	SkipMissed bool           `json:"skip_missed,omitempty"`
}

// Events of deck a trigger answers: of the built-in project a chat message, a failure of any kind of another project,
// a revision of the worn theme for a widget with a skin; of any, a confirmation a process asked for closed.
const (
	OnMessage = "message"
	OnFailure = "failure"
	OnTheme   = "theme"
	OnAsk     = "ask"
)

// OnIncident is gone into OnFailure: a stored trigger on it warns, a save refuses it.
const OnIncident = "incident"

// The answers a trigger on ask passes.
const (
	AskYes     = "yes"
	AskNo      = "no"
	AskExpired = "expired"
)

type Tools struct {
	HTTP []HTTPTool `json:"http,omitempty"`
	MCP  struct {
		Servers map[string]MCPServer `json:"servers,omitempty"`
	} `json:"mcp,omitzero"`
}

type HTTPTool struct {
	Name        string            `json:"name"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description"`
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	Hosts       []string          `json:"hosts,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        json.RawMessage   `json:"body,omitempty"`
	Input       json.RawMessage   `json:"input,omitempty"`
	Result      json.RawMessage   `json:"result,omitempty"`
	// Right is the right the author names when deck's reading by method and key is wrong: network, data or send.
	Right             string          `json:"right,omitempty"`
	Undo              string          `json:"undo,omitempty"`
	Auth              json.RawMessage `json:"auth,omitempty"`
	ConfirmTTLMinutes int             `json:"confirm_ttl_minutes,omitempty"`
}

type MCPServer struct {
	Command    string            `json:"command,omitempty"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	URL        string            `json:"url,omitempty"`
	ToolFilter []string          `json:"toolFilter,omitempty"`
	// Right is the right of each tool by name, send for one it does not list.
	Right map[string]string `json:"right,omitempty"`
}

type Screen struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"`
	// Record is the collection whose record the screen shows; the client opens it with the record id.
	Record string `json:"record,omitempty"`
	// Params are the parameters of its address by name, param.<name> in its expressions.
	Params map[string]Param `json:"params,omitempty"`
	Blocks []Block          `json:"blocks"`
	// Side are the blocks of the panel beside the screen: buttons and small blocks.
	Side []Block `json:"side,omitempty"`
}

// Param is a parameter of the address of a screen: its JSON type, written alone as text, and the value it has while
// the address does not name it.
type Param struct {
	Type    string
	Default any
}

func (p *Param) UnmarshalJSON(b []byte) error {
	if json.Unmarshal(b, &p.Type) == nil {
		return nil
	}
	var v struct {
		Type    string `json:"type"`
		Default any    `json:"default"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return err
	}
	p.Type, p.Default = v.Type, v.Default
	return nil
}

func (p Param) MarshalJSON() ([]byte, error) {
	if p.Default == nil {
		return json.Marshal(p.Type)
	}
	return json.Marshal(map[string]any{"type": p.Type, "default": p.Default})
}

// ClientParams are the params of an address only the client reads: tabs, a dialog, the chat, placing.
var ClientParams = []string{"tab", "sub", "dialog", "chat", "edit"}

// SideBlocks are the types of blocks the side panel of a screen holds.
var SideBlocks = []string{"actions", "stat", "list"}

// All are the blocks of the screen and of its side panel.
func (s Screen) All() []Block {
	return append(slices.Clone(s.Blocks), s.Side...)
}

// Compare is the previous period of a stat: Previous an expression over rows, Label the words of the period.
type Compare struct {
	Previous string `json:"previous"`
	Label    string `json:"label,omitempty"`
}

type Block struct {
	Type  string `json:"type"`
	Title string `json:"title,omitempty"`
	Icon  string `json:"icon,omitempty"`
	// Description is a line under the title of the block.
	Description string `json:"description,omitempty"`
	// When is an expression over the record of the page and rows; where it does not hold the block is left out.
	When string `json:"when,omitempty"`
	// Collapsed folds the block under its title until the owner opens it.
	Collapsed bool     `json:"collapsed,omitempty"`
	Source    *Source  `json:"source,omitempty"`
	Columns   []Column `json:"columns,omitempty"`
	Fields    []Column `json:"fields,omitempty"`
	Item      *Item    `json:"item,omitempty"`
	// Kind, X and Series draw a chart: x and each y are expressions over an item; Details the text a point shows
	// beside its values.
	Kind    string   `json:"kind,omitempty"`
	X       string   `json:"x,omitempty"`
	Series  []Series `json:"series,omitempty"`
	Details string   `json:"details,omitempty"`
	// Value is the expression of a stat block over rows, the items of its source.
	Value string `json:"value,omitempty"`
	// Format and Currency say how the client shows the value of a stat block.
	Format   string `json:"format,omitempty"`
	Currency string `json:"currency,omitempty"`
	// Empty is the text a block with a source shows when it has no items.
	Empty string `json:"empty,omitempty"`
	// Tone is the expression of a stat block over rows: ok, warn, error or muted.
	Tone string `json:"tone,omitempty"`
	// Compare sets beside the value of a stat its change from the previous period.
	Compare *Compare `json:"compare,omitempty"`
	Actions []Action `json:"actions,omitempty"`
	Blocks  []Block  `json:"blocks,omitempty"`
	Tabs    []Tab    `json:"tabs,omitempty"`
	// Span is how many cells of the grid of the screen the block takes: 1, 2 or "full".
	Span Span `json:"span,omitzero"`
	// Name opens a dialog from the address of its screen; Primary paints its button in the accent; Compact makes its
	// button its icon alone and its window wide; Button false draws no button, the address alone opens it.
	Name    string `json:"name,omitempty"`
	Primary bool   `json:"primary,omitempty"`
	Compact bool   `json:"compact,omitempty"`
	Button  *bool  `json:"button,omitempty"`
	// Filter names the fields of a table or list the owner narrows it by.
	Filter []string `json:"filter,omitempty"`
	// Search names the fields the words the owner types are looked for in.
	Search []string `json:"search,omitempty"`
	// Board is the enum field of a list whose values are the lanes its items stand in.
	Board string `json:"board,omitempty"`
	// Cards lays the items of a list side by side as cards; Focus shows them one at a time, the next ones behind.
	Cards bool `json:"cards,omitempty"`
	Focus bool `json:"focus,omitempty"`
	// Entity draws each item of a list as the card of an entity the owner keeps. spec: SCR-045, DSCR-040
	Entity bool `json:"entity,omitempty"`
	// Head are the buttons in the head of a list, a table or a custom block, their when and label over its rows.
	Head []Action `json:"head,omitempty"`
	// Command is the command of a form.
	Command string `json:"command,omitempty"`
	// Choices offer the values of fields of a form from a source.
	Choices map[string]Choice `json:"choices,omitempty"`
	// Values fill fields of a form before the owner types: fixed text or =<expression> over the record of the page.
	Values map[string]string `json:"values,omitempty"`
	// Fill is a read whose first item the values of a form read, as they read the record of a page.
	Fill *Source `json:"fill,omitempty"`
	// Fixed are the fields of a form whose values are not shown and go with the call as they are.
	Fixed []string `json:"fixed,omitempty"`
	// KeepOpen keeps the dialog of a form open after its call, to show the result.
	KeepOpen bool `json:"keep_open,omitempty"`
	// Document is the custom/ document with the HTML of a custom block, or the document a document block shows.
	Document string `json:"document,omitempty"`
	// Params are what a custom block is given beside its items: fixed text or =<expression> over the record of the page.
	Params map[string]string `json:"params,omitempty"`
	// Path is the folder a media block that is a file manager shows, an expression over the params of the screen.
	Path string `json:"path,omitempty"`
	// Param is the param of the screen a filter sets; its options are the values of Field in its source, or Options.
	// Label is the field of the source whose value names an option, such as a title for a name.
	Param   string   `json:"param,omitempty"`
	Field   string   `json:"field,omitempty"`
	Label   string   `json:"label,omitempty"`
	Options []string `json:"options,omitempty"`
	// More folds the filter under More beside the row.
	More bool `json:"more,omitempty"`
}

// Span is the cells of the grid a block takes: N of them, or the whole width.
type Span struct {
	N    int
	Full bool
}

func (s Span) IsZero() bool { return s.N == 0 && !s.Full }

func (s Span) MarshalJSON() ([]byte, error) {
	if s.Full {
		return json.Marshal("full")
	}
	return json.Marshal(s.N)
}

func (s *Span) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case float64:
		*s = Span{N: int(v)}
	case string:
		if v != "full" {
			return fmt.Errorf("span is 1, 2 or \"full\"")
		}
		*s = Span{Full: true}
	default:
		return fmt.Errorf("span is 1, 2 or \"full\"")
	}
	return nil
}

// Series is a line of a chart: its label and the expression of its value over an item.
type Series struct {
	Label string `json:"label"`
	Y     string `json:"y"`
}

// Choice is where a field of a form takes its values: Value and Label are expressions over each item.
type Choice struct {
	Source Source `json:"source"`
	Value  string `json:"value"`
	Label  string `json:"label,omitempty"`
	// Note is a short note of each value; Logo the words naming its model or provider, for its mark; Icon the name
	// of a Tabler icon of it, such as a module's; Group the heading it stands under, such as a model's provider.
	Note  string `json:"note,omitempty"`
	Logo  string `json:"logo,omitempty"`
	Icon  string `json:"icon,omitempty"`
	Group string `json:"group,omitempty"`
}

// Item binds the lines of a list block.
type Item struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Meta  string `json:"meta,omitempty"`
	// Since is an expression giving the time a line counts from, shown as how long ago.
	Since string `json:"since,omitempty"`
	// Icon is an expression giving the icon of a line.
	Icon string `json:"icon,omitempty"`
	// Details is text shown in full on demand; Questions are questions the owner answers in a picker.
	Details   string `json:"details,omitempty"`
	Questions string `json:"questions,omitempty"`
	// Tone is an expression over the line: ok, warn, error or muted.
	Tone string `json:"tone,omitempty"`
	// Kind is an expression giving what a line is, said in the head of its card in a focus list.
	Kind string `json:"kind,omitempty"`
	// Group is an expression giving the heading a line stands under; the lines of a group come together.
	Group string `json:"group,omitempty"`
	// Logo is an expression giving words that name a model, its maker or provider, whose mark the client draws.
	Logo string `json:"logo,omitempty"`
	// Logos is an expression giving a list of such words, drawn as a row of marks under the line.
	Logos string `json:"logos,omitempty"`
	// File is the file of a line of a media block: a stored file id or a path in the data folder.
	File string `json:"file,omitempty"`
	// Cover is a picture shown on a card or a folder tile: a stored file id, a path in the data folder or a cover
	// as deck's reads give one.
	Cover string `json:"cover,omitempty"`
	// Actions are the buttons a read of deck gives an item, after those of the block; only on deck's screens.
	Actions string `json:"actions,omitempty"`
	// Marks are small labels beside the title, each a text with an icon or the words of a logo; only on deck's screens.
	Marks string `json:"marks,omitempty"`
	// Parts is gone: read only to warn, so a save refuses it.
	Parts string `json:"parts,omitempty"`
	// Links is an expression giving the ids of the nodes a node of a diagram leads to; Cron its schedules in cron syntax.
	Links string `json:"links,omitempty"`
	Cron  string `json:"cron,omitempty"`
}

type Tab struct {
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"`
	// Count names a count of deck the tab shows beside its title; only on deck's screens.
	Count string `json:"count,omitempty" enum:"failures"`
	// When is an expression over param and project (name, builtin); where it does not hold the tab is not shown.
	When   string  `json:"when,omitempty"`
	Blocks []Block `json:"blocks"`
}

type Source struct {
	// From is what the block reads: a collection (the default) or a command that only reads.
	From string `json:"from,omitempty"`
	// Input is the input of the command; a text "=<expression>" is read over the record of the page.
	Input map[string]any `json:"input,omitempty"`
	// Rows names the list in the result of a command that gives an object.
	Rows       string `json:"rows,omitempty"`
	Collection string `json:"collection,omitempty"`
	Where      string `json:"where,omitempty"`
	Sort       string `json:"sort,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	// Fields are the only fields of each item a custom block gets, with _id; where and sort read them all.
	Fields []string `json:"fields,omitempty"`
}

type Column struct {
	Label string `json:"label"`
	Bind  string `json:"bind"`
	// Markdown says the value of a card field is markdown.
	Markdown bool `json:"markdown,omitempty"`
	// Format says how the client shows the value; Currency is the ISO 4217 code of money.
	Format   string `json:"format,omitempty"`
	Currency string `json:"currency,omitempty"`
	// Tone is an expression over the item: ok, warn, error or muted.
	Tone string `json:"tone,omitempty"`
	// Details is an expression over the item giving text the cell shows in full on demand, its value in one line.
	Details string `json:"details,omitempty"`
	// Pick is the verb of the button of a table row whose input the cell picks from the button's options.
	Pick string `json:"pick,omitempty"`
	// Icon is an expression over the item giving the Tabler icon a table cell wears before its value; Logo words naming
	// a model or provider whose mark it wears.
	Icon string `json:"icon,omitempty"`
	Logo string `json:"logo,omitempty"`
}

// Action is a button. Params, Screen, Record, Project and Until take a fixed value or "=<expression>" over
// the item the button is on.
type Action struct {
	// Label is the text of the button; Verb names a built-in label the client translates.
	Label   string            `json:"label,omitempty"`
	Verb    string            `json:"verb,omitempty"`
	Icon    string            `json:"icon,omitempty"`
	Command string            `json:"command,omitempty"`
	Screen  string            `json:"screen,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	// URL is a site the client opens in a new tab: fixed or =<expression>, of http or https on any host.
	URL string `json:"url,omitempty"`
	// FromBlock are the fields of the command a custom block fills itself; the call takes no other but Params.
	FromBlock []string `json:"from_block,omitempty"`
	// Record is the record a move to a screen opens, the item by default; Project the project of that screen.
	Record  string `json:"record,omitempty"`
	Project string `json:"project,omitempty"`
	// When shows the button only on the items it holds for; Until is the time after which it is gone.
	When  string `json:"when,omitempty"`
	Until string `json:"until,omitempty"`
	// Input is the param the owner types before the call, or picks from Options; Confirm asks the owner first.
	Input   string `json:"input,omitempty"`
	Options string `json:"options,omitempty"`
	// Groups give the heading each option stands under, in the order of Options; Notes a short note of each, Logos
	// the words naming the model or provider of each, for its mark.
	Groups string `json:"groups,omitempty"`
	Notes  string `json:"notes,omitempty"`
	Logos  string `json:"logos,omitempty"`
	// Chat opens the chat topic the result of the call names; alone, a new topic, with Draft waiting in its input.
	Chat  bool   `json:"chat,omitempty"`
	Draft string `json:"draft,omitempty"`
	// Download downloads the stored file the result of the call names.
	Download bool `json:"download,omitempty"`
	// Browser is the step of the browser around the call, such as push_on, which subscribes it to pushes.
	Browser string `json:"browser,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
	// Parts is the read of deck that lists, before a Confirm's yes, what the call takes, with the same params.
	Parts   string `json:"parts,omitempty"`
	Primary bool   `json:"primary,omitempty"`
	// Hold steps the part of the screen the button stands in aside once its call went through.
	Hold bool `json:"hold,omitempty"`
	// Undo is gone: read only to warn, so a save refuses it.
	Undo *Action `json:"undo,omitempty"`
	// Allows are the calls the press stands for the owner's yes to in the run the button's command starts: the run
	// itself makes such a call with the same params without asking.
	Allows []Allowed `json:"allows,omitempty"`
}

// Allowed is a call a button names, a command of deck or of the module with params taken from the item.
type Allowed struct {
	Command string            `json:"command"`
	Params  map[string]string `json:"params,omitempty"`
}

// Widget is the card of a module: a small screen of the catalog's blocks for the sizes it fits.
type Widget struct {
	Name   string   `json:"name"`
	Sizes  []string `json:"sizes"`
	Blocks []Block  `json:"blocks"`
}

// OwnWidget is a widget of deck, such as the island and the chat: the outs a client reads whole, its in and buttons.
type OwnWidget struct {
	Name    string          `json:"name"`
	Sizes   []string        `json:"sizes"`
	Out     []Out           `json:"out"`
	In      json.RawMessage `json:"in,omitempty"`
	Actions []Action        `json:"actions,omitempty"`
}

// Out is a field deck gives its own widget, read by its source; Value is an expression over rows, the items of the source,
// or of an array or a series over each item.
type Out struct {
	OutType
	Name   string `json:"name"`
	Title  string `json:"title,omitempty"`
	Source Source `json:"source"`
	Value  string `json:"value,omitempty"`
}

// OutType is the type of a field of deck's own widget, deck's subset of JSON Schema.
type OutType struct {
	Type             string   `json:"type,omitempty"`
	Items            *OutType `json:"items,omitempty"`
	Format           string   `json:"format,omitempty"`
	Enum             []any    `json:"enum,omitempty"`
	ContentMediaType string   `json:"contentMediaType,omitempty"`
}
