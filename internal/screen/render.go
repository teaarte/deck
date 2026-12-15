package screen

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/store/db"
	"deck2/schemas"
)

// OwnerOnly is the error of a read only the owner may make, read by another; its block says so and is no failure.
var OwnerOnly = errors.New("only the owner sees this")

// hints say what broke and what to do by the type of a block's failure, refused by deck's status of a refusal.
var hints = map[string]string{
	fault.RightsDenied:     "The module may not read what this block shows: give it the right in Rights",
	fault.InputInvalid:     "The screen asks for its data in a wrong way: ask Deki to fix the screen",
	fault.Network:          "The internet did not answer: open the screen again later",
	fault.Timeout:          "The read took too long: open the screen again later, or ask Deki to look",
	fault.ModelLogin:       "The sign-in of the model ended: sign in again in Models",
	fault.ModelLimit:       "The model hit its limit: open the screen again later, or change the model",
	fault.ModelUnavailable: "The model did not answer: open the screen again later, or change the model",
	fault.ScriptFailed:     "The command behind this block failed: ask Deki to look",
	fault.ResultInvalid:    "The command behind this block failed: ask Deki to look",
	fault.TaskFailed:       "The command behind this block failed: ask Deki to look",
	fault.ToolStatus:       "The command behind this block failed: ask Deki to look",
	fault.ProgramMissing:   "A program this block needs is missing: ask Deki to set it up",
}

var refused = map[int]string{
	http.StatusForbidden:           hints[fault.RightsDenied],
	http.StatusNotFound:            "What this block reads is gone: ask Deki to fix the screen",
	http.StatusUnprocessableEntity: hints[fault.InputInvalid],
}

// broken is the data of a block that failed: the raw error, and what broke and what to do by its type; a failure
// with none is the screen's own mistake, such as an expression.
func (r *renderer) broken(err error) protocol.Data {
	hint := "The screen has a mistake: ask Deki to fix it"
	if f := fault.Failure(err); f != nil {
		hint = cmp.Or(hints[f.Type], deckFailed)
	} else if fault.Refusal(err) != nil {
		hint = cmp.Or(refused[fault.Status(err)], deckFailed)
	}
	d := protocol.Error(err.Error())
	d["hint"] = r.tr(hint)
	return d
}

// deckFailed is the hint of a failure no other says.
const deckFailed = "deck could not read this block: open the screen again later"

// Sources reads what a screen shows: records, the commands its blocks read and commands of forms; the screen itself
// touches no store.
type Sources interface {
	// Read calls a command that only reads, as the one who looks at the screen, decoded with integers as int64;
	// the scope adds the project, the language and the values picked in filters that the command takes.
	Read(ctx context.Context, command string, input map[string]any, scope Scope) (any, error)
	// Command is what a form needs of a command: name, title, project, input and result schemas.
	Command(ctx context.Context, workspace int64, name string) (map[string]any, error)
	// File is a file a media block shows: a stored file of the project by id or a path in its data folder, as
	// name, type, size and the url the client reads it at.
	File(ctx context.Context, project db.Project, ref any) (map[string]any, error)
	// Sign is the field of the calls a button of command allows, signed by deck (registry.AllowsKey).
	Sign(command, calls string) string
}

// Scope is whose items a command gives: a project, or with none every project of the workspace.
type Scope struct {
	Workspace int64
	Project   string
	// Filter holds the values the owner picked, for a command that narrows by them.
	Filter map[string]string
	// By is the project whose rights read another project, for a block of its screen.
	By int64
}

// Request is a screen to resolve. Project is zero for a screen deck ships.
type Request struct {
	// Deck is what deck declares: the reads blocks make and the topics they follow.
	Deck     *manifest.Deck
	Project  db.Project
	Manifest *manifest.Manifest
	Screen   *manifest.Screen
	Record   int64
	// Topics, when set, resolve only the blocks one of them changes and return their data; with Changed, only those
	// that read that project.
	Topics  []string
	Changed string
	// Filter holds the values the owner picked, by block id and field.
	Filter map[string]map[string]string
	// Params are the parameters of the screen from its address, read as param.<name> when the screen declares them.
	Params map[string]string
	// Words translate the texts of the screen into Lang, the owner's language.
	Words map[string]string
	Lang  string
	// Named puts the owner's name of Deki in a text of the screen; nil leaves it. spec: SCR-038
	Named func(words map[string]string, text string) string
	// Brief gives the HTML of custom blocks and the text of documents by name and size, with the block that gives it whole.
	Brief bool
	// Dialog is the dialog open on the screen: the blocks of any other dialog are read only when it opens.
	Dialog string
	// Tab and Sub are the keys of the tabs shown, of the screen and inside a tab; the first without one. The blocks
	// of another tab are read when it is shown, by a read of its block.
	Tab, Sub string
	// Block, when set, resolves only the data of the block of this id and of the blocks inside it.
	Block string
	// Pages are how many times its limit a block shows, by block id; the owner asks for more a page at a time.
	Pages map[string]int
	// Open are the collapsed blocks the owner opened, by id: the others are read when opened, by a read of their block.
	Open map[string]bool
	// In is what a widget is read with, checked against its in; its sources read it as param.<name>.
	In map[string]any
}

// Topics are the event topics after which a client reads blocks again; any other topic means the whole screen.
var Topics = func() []string {
	ts := schemas.ReadCatalog().Topics
	if len(ts) == 0 {
		panic("catalog topics: none")
	}
	return ts
}()

// Drawn is a resolved screen: its nodes, the data of the blocks read by block id, whether the read drew the screen
// whole, the blocks that failed, and those that drew, nil when the read drew every block.
type Drawn struct {
	Screen protocol.Screen
	Data   map[string]protocol.Data
	Whole  bool
	Errors []string
	Good   []string
}

// Messages are the read in deck's protocol: a whole read is one screen, any other a patch of each block it read.
func (d Drawn) Messages() ([]json.RawMessage, error) {
	if d.Whole {
		sc := d.Screen
		sc.Data = make(protocol.ScreenData, len(d.Data))
		for id, v := range d.Data {
			sc.Data[id] = v
		}
		b, err := protocol.Encode(sc)
		return []json.RawMessage{b}, err
	}
	out := []json.RawMessage{}
	for _, id := range slices.Sorted(maps.Keys(d.Data)) {
		b, err := protocol.Encode(protocol.Patch{Block: id, Ops: protocol.JsonPatch{{Op: protocol.PatchOpOpAdd, Path: "", Value: d.Data[id]}}})
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// Render resolves a stored screen into its nodes and the data of the blocks the request reads; clients only draw
// them and send actions back.
func Render(ctx context.Context, src Sources, req Request) (Drawn, error) {
	// A topic deck does not know, or one that changes which blocks the screen shows, reads it whole.
	if slices.ContainsFunc(req.Topics, func(t string) bool {
		return !slices.Contains(Topics, t) || changesWhen(req.Deck, req.Screen.All(), req.Screen.Record, req.Project.ID == 0, req.Project.Name, req.Changed, t) ||
			t == events.Projects && req.Project.ID != 0 && (req.Changed == "" || req.Changed == req.Project.Name)
	}) {
		req.Topics = nil
	}
	// A read of the window of a dialog, its id with -in, is a read of the dialog.
	req.Block = strings.TrimSuffix(req.Block, "-in")
	if req.Block != "" && whenUnder(req.Screen, req.Block) {
		req.Block = ""
	}
	r, err := resolve(ctx, src, req, false)
	if err != nil {
		return Drawn{}, err
	}
	root := r.nodes[rootID]
	if r.recordTitle != "" {
		title := r.tr(req.Screen.Title) + ": " + r.recordTitle
		root.Title = &title
	}
	d := Drawn{Data: r.data, Whole: len(req.Topics) == 0 && req.Block == "", Errors: r.errs, Good: r.good}
	if d.Whole {
		d.Screen = protocol.Screen{Root: rootID, Nodes: make(protocol.ScreenNodes, len(r.nodes))}
		for id, n := range r.nodes {
			d.Screen.Nodes[id] = *n
		}
	}
	if d.Whole && !r.skipped {
		d.Good = nil
	} else if d.Good == nil {
		d.Good = []string{}
	}
	return d, nil
}

// Check resolves a screen on the data there is now and names each block that failed.
func Check(ctx context.Context, src Sources, req Request) ([]string, error) {
	req.Topics, req.Block = nil, ""
	r, err := resolve(ctx, src, req, true)
	if err != nil {
		return nil, err
	}
	return r.errs, nil
}

// newRenderer is the one renderer of a request, of a screen or of an inline block.
func newRenderer(ctx context.Context, src Sources, req Request, every bool) *renderer {
	r := &renderer{ctx: ctx, src: src, req: req, data: map[string]protocol.Data{}, nodes: map[string]*protocol.Node{}, read: map[string]readOf{}, fetched: map[string]fetchOf{}, spans: map[string]any{}}
	r.every = every
	r.scope = Scope{Workspace: req.Project.WorkspaceID, Project: req.Project.Name}
	r.params = map[string]any{}
	return r
}

func resolve(ctx context.Context, src Sources, req Request, every bool) (*renderer, error) {
	r := newRenderer(ctx, src, req, every)
	// A param the address names empty is the owner's pick of all, not its default.
	for name, p := range req.Screen.Params {
		v, named := req.Params[name]
		if !named && p.Default != nil {
			v = fmt.Sprint(p.Default)
		}
		if v != "" {
			r.params[name] = manifest.Typed(v, p.Type)
		}
	}
	if req.Screen.Record != "" {
		if err := r.loadRecord(); err != nil {
			return nil, err
		}
	}
	root := r.node(rootID, "screen", r.tr(req.Screen.Title), "")
	root.Props["topics"] = screenTopics(req.Deck, req.Screen.All(), req.Screen.Record, r.deck())
	if req.Screen.Icon != "" {
		root.Props["icon"] = req.Screen.Icon
	}
	r.grid(root, r.blocks(mainPrefix, req.Screen.Blocks))
	if len(req.Screen.Side) > 0 {
		root.Props["side"] = r.blocks(sidePrefix, req.Screen.Side)
	}
	return r, nil
}

type renderer struct {
	// names are the labels of the steps of folders the reads of a file manager named.
	names map[string]string
	ctx   context.Context
	src   Sources
	req   Request
	scope Scope
	// nodes are the screen's nodes by id; data the data of each block read, by its id or its id and a part.
	nodes       map[string]*protocol.Node
	data        map[string]protocol.Data
	record      map[string]any
	recordTitle string
	// types are the input types of the commands buttons call, read once per screen.
	types map[string]map[string]string
	// texts are the fields of format text of each command of deck a button calls.
	texts map[string][]string
	// inCustom is set while the buttons of a custom block resolve: its frame presses them, not the owner.
	inCustom bool
	// results are the result schemas of the commands of deck the blocks read, by name.
	results map[string]json.RawMessage
	read    map[string]readOf
	// fetched are the items of each source read for this screen.
	fetched map[string]fetchOf
	// params are the parameters the screen declares, from its address in their types.
	params map[string]any
	// inRow counts the columns a block is inside; spans are those of standard blocks narrower than the screen.
	inRow int
	spans map[string]any
	// dialogs are the names of the dialogs a block is inside, the innermost last; every reads them all as open.
	dialogs []string
	// tabs counts the tabs a block is inside, hidden those of them not shown.
	tabs, hidden int
	every        bool
	// skipped is set once a block of a closed dialog was left unread; good names the blocks that drew.
	skipped bool
	good    []string
	// errs name the blocks that failed to resolve.
	errs []string
	// tags are the fields the blocks of the place now drawn show as tags.
	tags map[string]bool
}

// rootID is the id of the node of the screen itself.
const rootID = "root"

// node adds a node of kind under id, with its title and description when it has them.
func (r *renderer) node(id, kind, title, description string) *protocol.Node {
	n := &protocol.Node{ID: id, Kind: kind, Props: protocol.NodeProps{}}
	if title != "" {
		n.Title = &title
	}
	if description != "" {
		n.Description = &description
	}
	r.nodes[id] = n
	return n
}

func (r *renderer) deck() bool { return r.req.Project.ID == 0 }

// shipped says the screen is deck's own, drawn for deck or for a module that has no screen of its name.
func (r *renderer) shipped() bool {
	return r.deck() || r.req.Manifest == nil || r.req.Manifest.Screen(r.req.Screen.Name) == nil
}

// ownScreen says the screen drawn is one deck ships, not a module's screen or widget nor an inline block.
func (r *renderer) ownScreen() bool {
	if d := r.req.Deck; d != nil {
		for _, list := range [][]manifest.Screen{d.Screens, d.Project} {
			for i := range list {
				if &list[i] == r.req.Screen {
					return true
				}
			}
		}
	}
	return false
}

// withParam is an expression environment with the parameters of the screen, or a widget's in, as param.
func (r *renderer) withParam(env map[string]any) map[string]any {
	if len(r.req.Screen.Params) == 0 && r.req.In == nil {
		return env
	}
	out := make(map[string]any, len(env)+1)
	maps.Copy(out, env)
	out["param"] = r.params
	return out
}

// eval is an expression over env and the parameters of the screen.
func (r *renderer) eval(e string, env map[string]any) (any, error) {
	return manifest.Eval(e, r.withParam(env))
}

func (r *renderer) loadRecord() error {
	if r.req.Record <= 0 {
		return fmt.Errorf("screen %q shows one record; open it with the record id", r.req.Screen.Name)
	}
	if r.deck() {
		got, err := r.src.Read(r.ctx, processRead, map[string]any{"process": r.req.Record}, Scope{Workspace: r.scope.Workspace})
		rec, _ := got.(map[string]any)
		if err != nil || rec == nil {
			return fmt.Errorf("no process %d", r.req.Record)
		}
		rec["_id"] = r.req.Record
		// The page of a run is named by the title of its command; its number is among its details.
		r.record, r.recordTitle = rec, fmt.Sprint(cmp.Or(rec["title"], rec["command"]))
		return nil
	}
	if r.req.Screen.Record == manifest.DocumentRecord {
		got, err := r.src.Read(r.ctx, documentRead, map[string]any{"document": r.req.Record}, r.scope)
		rec, _ := got.(map[string]any)
		if err != nil || rec == nil || rec["project"] != r.req.Project.Name {
			return fmt.Errorf("no document %d in %s", r.req.Record, r.req.Project.Name)
		}
		rec["_id"] = r.req.Record
		r.record, r.recordTitle = rec, fmt.Sprint(rec["name"])
		return nil
	}
	got, err := r.src.Read(r.ctx, recordRead, map[string]any{"record": r.req.Record}, r.scope)
	rec, _ := got.(map[string]any)
	env, _ := rec["data"].(map[string]any)
	if err != nil || env == nil || rec["project"] != r.req.Project.Name || rec["collection"] != r.req.Screen.Record {
		return fmt.Errorf("no %s record %d", r.req.Screen.Record, r.req.Record)
	}
	env["_id"], env["_updated"] = rec["id"], rec["updated_at"]
	r.record = env
	if c := r.req.Manifest.Collection(r.req.Screen.Record); c != nil {
		r.recordTitle = c.RecordTitle(env)
	}
	return nil
}
