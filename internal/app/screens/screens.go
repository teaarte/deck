package screens

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/gateway"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
	"deck2/internal/screen"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Service draws deck's screens and forms: it reads as the viewer through the registry.
type Service struct {
	St       *store.Store
	Registry *registry.Registry
	// Deck is what deck declares: the reads its blocks make and the screens it ships.
	Deck *manifest.Deck
	// Call makes a call through the gateway, as a block reads its source.
	Call func(ctx context.Context, call gateway.Call) (registry.Result, error)
	// ScreenFailed and ScreenDrawn tell how a screen of a project drew, ScreenDrawn with the blocks that drew when it
	// read not all of them; File is a file a media block shows.
	ScreenFailed func(ctx context.Context, p db.Project, revision int64, name string, errs []string)
	ScreenDrawn  func(ctx context.Context, p db.Project, name string, good []string)
	File         func(ctx context.Context, p db.Project, ref any) (map[string]any, error)
	// Skin is the skin of a module's widget in the theme deck wears, nil for the theme's plain one, with its warnings.
	Skin func(ctx context.Context, p db.Project, w *manifest.Widget) (*protocol.Skin, []string)
	// Used hears a read of a module's screen, whole or not, with the tabs it showed.
	Used func(act registry.Actor, project int64, screen string, whole bool, tabs []string)
}

// Commands are the commands of screens.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.screenCommands(), s.widgetCommands())
}

type widgetGetIn struct {
	Project string `type:"project" opt:"" desc:"Project name; deck's own widgets without one"`
	Widget  string `opt:"" desc:"Widget name; a module's one widget without one"`
	Lang    string `opt:"" desc:"Language of the texts of the widget, such as ru; as written without one"`
	In      string `type:"json" opt:"" desc:"What deck's own widget is read with, a JSON object of the fields of its in, such as {\"topic\": 2} of deck's chat"`
	Topic   string `opt:"" desc:"Event topics that changed, separated by spaces: deck's own widget reads and gives only the out fields they change"`
}

// widgetGet resolves a widget of a module, or of deck without a project, into one message of deck's protocol.
func (s *Service) widgetGet(ctx context.Context, act registry.Actor, in widgetGetIn) (any, error) {
	req := screen.Request{Deck: s.Deck, Lang: registry.Lang(ctx), Named: settings.Named(ctx, s.St.Q, act.Workspace)}
	if in.Project == "" {
		req.Project.WorkspaceID = act.Workspace
		w := s.Deck.DeckWidget(in.Widget)
		if w == nil {
			return nil, registry.NotFound("no widget %q", in.Widget)
		}
		if err := readWith(&req, w, in.In); err != nil {
			return nil, err
		}
		req.Topics = strings.Fields(in.Topic)
		req.Words = wordsOf(req.Lang, nil)
		return message(screen.OwnWidget(ctx, s.sources(act), req, w))
	}
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return nil, err
	}
	w := m.Widget
	if w == nil || in.Widget != "" && in.Widget != w.Name {
		return nil, registry.NotFound("no widget %q", in.Widget)
	}
	if in.In != "" {
		return nil, registry.Invalid("widget %q takes no in", w.Name)
	}
	req.Project, req.Manifest = p, m
	req.Words = wordsOf(req.Lang, m)
	drawn, err := screen.Widget(ctx, s.sources(act), req, w)
	if err != nil {
		return nil, registry.NotFound("%v", err)
	}
	// A skin saved or a theme put on reads the widget again; a skin never changes its blocks.
	root := drawn.Screen.Nodes[drawn.Screen.Root]
	var warnings []string
	root.Widget.Skin, warnings = s.Skin(ctx, req.Project, w)
	if len(warnings) > 0 {
		root.Props["warnings"] = warnings
	}
	topics, _ := root.Props["topics"].([]string)
	topics = append(slices.Clone(topics), events.Documents, events.Settings)
	slices.Sort(topics)
	root.Props["topics"] = slices.Compact(topics)
	return message(drawn, nil)
}

// message is a widget's read as its one message of deck's protocol.
func message(drawn screen.Drawn, err error) (any, error) {
	if err != nil {
		return nil, registry.NotFound("%v", err)
	}
	out, err := drawn.Messages()
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

// readWith puts into req what deck's widget is read with, refused unless it fits the widget's in.
func readWith(req *screen.Request, w *manifest.OwnWidget, raw string) error {
	req.In = map[string]any{}
	if raw == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &req.In); err != nil || req.In == nil {
		return registry.Invalid("in is a JSON object of the fields of the widget's in")
	}
	if len(w.In) == 0 {
		return registry.Invalid("widget %q takes no in", w.Name)
	}
	if err := manifest.CheckValue(w.In, req.In); err != nil {
		return registry.Invalid("in does not fit the widget's in: %v", err)
	}
	return nil
}

func (s *Service) widgetCommands() []*registry.Command {
	return []*registry.Command{registry.Def("widget_get", "Widget",
		"A widget in deck's protocol: a screen message whose root is the widget node, a module's with its blocks as children and its skin in the theme deck wears, deck's own with the value of each out by name as the root's data.",
		registry.OwnerSide, s.widgetGet).Brings(registry.FromData).Stays().Page()}
}
