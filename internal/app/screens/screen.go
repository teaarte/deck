package screens

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
	"deck2/internal/screen"
	"deck2/internal/store/db"
	"deck2/schemas"
)

type screenGetIn struct {
	Project string             `type:"project" opt:"" desc:"Project name; deck's own screens without one"`
	Screen  string             `desc:"Screen name"`
	Record  int64              `opt:"" desc:"Record id of a record page"`
	Topic   string             `opt:"" desc:"Event topics that changed, separated by spaces: only the blocks they change are read"`
	Changed string             `opt:"" desc:"Project the topics changed in; blocks that read no part of it are left out"`
	Params  string             `type:"json" opt:"" desc:"Parameters of the screen from its address, as a JSON object of names to text: param.<name> in the screen, typed as it declares them"`
	Lang    string             `opt:"" desc:"Language of the texts of the screen, such as ru; as written without one"`
	State   protocol.ReadState `type:"json" opt:"" desc:"What the owner has opened: filters picked, pages shown, collapsed blocks opened, the dialog and the tabs; the blocks of the rest are read when they open"`
	Block   string             `opt:"" desc:"Id of a block: only the data of it and of the blocks inside it"`
	Widget  string             `opt:"" desc:"Size of a tiles card, such as 2x1: a project's largest widget view that fits it, or deck's screen, filling the card"`
}

// stateInput is the input of screen_get with state of the protocol's readState, in place of the JSON text Def makes.
func stateInput(in json.RawMessage) json.RawMessage {
	var cat struct {
		Defs map[string]map[string]any `json:"$defs"`
	}
	var s map[string]any
	if json.Unmarshal(schemas.Catalog, &cat) != nil || cat.Defs["readState"] == nil || json.Unmarshal(in, &s) != nil {
		panic("screens: the readState of the catalog")
	}
	props := s["properties"].(map[string]any)
	state := cat.Defs["readState"]
	state["description"] = props["state"].(map[string]any)["description"]
	props["state"] = state
	out, _ := json.Marshal(s)
	return out
}

// screenGet resolves a screen of a project, or of deck without one, into the messages of deck's protocol.
func (s *Service) screenGet(ctx context.Context, act registry.Actor, in screenGetIn) (any, error) {
	st, text := in.State, func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	req := screen.Request{Deck: s.Deck, Record: in.Record, Topics: strings.Fields(in.Topic), Changed: in.Changed, Brief: act.Kind != registry.Owner && !act.Looks && in.Block == "",
		Dialog: text(st.Dialog), Tab: text(st.Tab), Sub: text(st.Sub), Block: in.Block, Filter: st.Filters, Pages: st.Pages}
	if st.Open != nil {
		req.Open = map[string]bool{}
		for _, id := range st.Open {
			req.Open[id] = true
		}
	}
	if strings.TrimSpace(in.Params) != "" {
		var ps map[string]any
		if err := json.Unmarshal([]byte(in.Params), &ps); err != nil {
			return nil, registry.Invalid("params: a JSON object of names to text: %v", err)
		}
		req.Params = make(map[string]string, len(ps))
		for k, v := range ps {
			req.Params[k] = fmt.Sprint(v)
		}
	}
	w, h, sized := manifest.Size(in.Widget)
	if in.Widget != "" && !sized {
		return nil, registry.Invalid("widget: a size of cells such as 2x1, not %q", in.Widget)
	}
	if sized {
		req.Size = [2]int{w, h}
	}
	if in.Project == "" {
		req.Screen = s.Deck.Screen(in.Screen)
		req.Project.WorkspaceID = act.Workspace
		// A screen of deck in a card says no title: the card says it.
		if sized && req.Screen != nil {
			untitled := *req.Screen
			untitled.Title = ""
			req.Screen = &untitled
		}
	} else {
		p, err := access.Project(ctx, s.St.Q, act, in.Project)
		if err != nil {
			return nil, err
		}
		m, err := docs.Manifest(ctx, s.St.Q, p)
		if err != nil {
			return nil, err
		}
		req.Project, req.Manifest, req.Screen = p, m, m.Screen(in.Screen)
		if sized {
			req.Screen = nil
		}
		if req.Screen == nil && !sized {
			req.Screen = s.projectScreen(in.Screen)
		}
	}
	if req.Screen == nil {
		return nil, registry.NotFound("no screen %q", in.Screen)
	}
	req.Lang = registry.Lang(ctx)
	req.Words = wordsOf(req.Lang, req.Manifest)
	drawn, err := screen.Render(ctx, s.sources(act), req)
	if err != nil {
		return nil, registry.NotFound("%v", err)
	}
	out, err := drawn.Messages()
	if err != nil {
		return nil, err
	}
	if req.Manifest != nil && in.Topic == "" && !sized {
		if sc := req.Manifest.Screen(in.Screen); sc != nil {
			s.Used(act, req.Project.ID, in.Screen, in.Block == "", tabsShown(*sc, in.Block, text(st.Tab), text(st.Sub)))
		}
	}
	// A block that fails is told by a whole read or a read of a block; a read of every block, or one that drew the
	// block health names, says the screen drew.
	switch own := req.Manifest != nil && req.Manifest.Screen(in.Screen) != nil && (drawn.Whole || in.Block != ""); {
	case own && len(drawn.Errors) > 0:
		s.ScreenFailed(ctx, req.Project, req.Manifest.Revision, in.Screen, drawn.Errors)
	case own:
		s.ScreenDrawn(ctx, req.Project, in.Screen, drawn.Good)
	}
	return out, nil
}

// tabsShown are the tabs of a screen a read showed by the owner's pick: those of a whole read, or the one whose panel
// a read of a block opened.
func tabsShown(sc manifest.Screen, block string, picked ...string) []string {
	var out []string
	for prefix, bs := range map[string][]manifest.Block{"b": sc.Blocks, "s": sc.Side} {
		eachTab(bs, prefix, func(panel, title string) {
			if (block == "" || block == panel) && slices.Contains(picked, title) && !slices.Contains(out, title) {
				out = append(out, title)
			}
		})
	}
	return out
}

// eachTab visits the tabs of blocks and of those inside them with the ids of their panels in deck's protocol, as
// screen.Render names them.
func eachTab(bs []manifest.Block, prefix string, f func(panel, title string)) {
	for i, b := range bs {
		id := fmt.Sprintf("%s%d", prefix, i)
		eachTab(b.Blocks, id+"-", f)
		for j, t := range b.Tabs {
			f(fmt.Sprintf("%s-%d", id, j), t.Title)
			eachTab(t.Blocks, fmt.Sprintf("%s-%d-", id, j), f)
		}
	}
}

// CheckScreens resolves each screen of a manifest as act on the data there is now, a record page on the newest
// record, and names the blocks that fail.
func (s *Service) CheckScreens(ctx context.Context, act registry.Actor, p db.Project, m *manifest.Manifest) []string {
	var out []string
	for i := range m.Screens {
		sc := &m.Screens[i]
		req := screen.Request{Deck: s.Deck, Project: p, Manifest: m, Screen: sc}
		switch sc.Record {
		case "":
		case manifest.DocumentRecord:
			continue
		default:
			rec, err := s.St.Q.NewestRecord(ctx, db.NewestRecordParams{ProjectID: p.ID, Collection: sc.Record})
			if err != nil {
				continue
			}
			req.Record = rec.ID
		}
		errs, err := screen.Check(ctx, s.sources(act), req)
		if err != nil {
			errs = []string{err.Error()}
		}
		for _, e := range errs {
			out = append(out, fmt.Sprintf("screen %q: %s", sc.Name, e))
		}
	}
	return out
}

// screenSources read what a screen shows as the one who looks at it.
type screenSources struct {
	svc *Service
	act registry.Actor
}

func (s *Service) sources(act registry.Actor) screenSources {
	return screenSources{svc: s, act: act}
}

// Sign is the field of the calls a button of command allows, as deck signs it.
func (s screenSources) Sign(command, calls string) string {
	return s.svc.Registry.SignAllows(command, calls)
}

// File is a file a media block of the project shows.
func (s screenSources) File(ctx context.Context, p db.Project, ref any) (map[string]any, error) {
	if p.ID == 0 {
		p.WorkspaceID = s.act.Workspace
	}
	return s.svc.File(ctx, p, ref)
}

// Read calls a command that only reads with the project of a project screen and the values picked in filters that
// it takes, as the viewer or, for another project, with the rights of the project of the screen.
func (s screenSources) Read(ctx context.Context, command string, input map[string]any, sc screen.Scope) (any, error) {
	c, err := s.svc.Registry.Lookup(ctx, sc.Workspace, command)
	if err != nil {
		return nil, err
	}
	if !c.Readable {
		return nil, fmt.Errorf("%s is not a command that only reads", command)
	}
	types := manifest.ObjectOf(c.Input).Types()
	in := map[string]any{}
	for k, v := range input {
		if t, ok := v.(string); ok {
			v = manifest.Typed(t, types[k])
		}
		in[k] = v
	}
	if _, ok := types["project"]; ok && sc.Project != "" && in["project"] == nil {
		in["project"] = sc.Project
	}
	// The words of a block's search reach a read that looks for them itself, past the newest of what it gives.
	if _, ok := types["search"]; ok && sc.Filter[manifest.SearchKey] != "" {
		in["search"] = sc.Filter[manifest.SearchKey]
	}
	for k, v := range sc.Filter {
		if types[k] != "" {
			in[k] = manifest.Typed(v, types[k])
		}
	}
	act := s.act
	if sc.By != 0 {
		act = registry.ModuleOf(act.Workspace, sc.By)
	}
	if !slices.Contains(c.Callers, act.As()) && slices.Contains(c.Callers, registry.Owner) {
		return nil, screen.OwnerOnly
	}
	raw, _ := json.Marshal(in)
	out, err := s.svc.Call(ctx, gateway.Call{Who: act, Command: command, Input: raw, Inside: true})
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return manifest.DecodeExact(b)
}

func (s *Service) screenCommands() []*registry.Command {
	get := registry.Def("screen_get", "Screen",
		"A stored screen with its data in deck's protocol: a whole read is one screen message of nodes and data; with topic, a JSON Patch of each block it changes, with block of that block and those inside it; a dialog's blocks get data only while open. Anyone but the owner gets a document's text and a custom block's HTML as a size, whole by a read of that block.",
		registry.OwnerSide, s.screenGet).Brings(registry.FromData).Stays().Page().Foreign()
	get.Input = stateInput(get.Input)
	return []*registry.Command{get}
}
