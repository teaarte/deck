package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"deck2/internal/registry"
)

// ReadCommand is what a screen block needs of a command it reads: the schemas of its input and result and the
// event topics after which the result may differ.
type ReadCommand struct {
	Input, Result json.RawMessage
	Topics        []string
}

// LogSource is the command a log block reads; CommandsSource is the one a form picks its command from.
var (
	LogSource      = registry.Deck("process_chat_get")
	CommandsSource = registry.Deck("commands_list")
	ChatSource     = registry.Deck("chat_get")
)

// ChatParts are the reads a chat block makes beside its source, by the prop that names the path of their data: the
// topics and the turn going on, each read again by its own topics.
var ChatParts = map[string]string{"topics": registry.Deck("chat_topics_list"), "turn": registry.Deck("chat_turn_get")}

// Deck is what deck declares that manifests and screens are checked against: its builtin reads and the screens it
// ships, built once with its commands.
type Deck struct {
	Reads map[string]ReadCommand
	// Screens are deck's own, Menu the names of those in its menu, Project those it adds to every project.
	Screens, Project []Screen
	Menu             []string
	// Widgets are deck's own, such as the island and the strip.
	Widgets []Widget
}

// DeckOf is the deck of the reads given, before its screens are loaded.
func DeckOf(reads iter.Seq2[string, *registry.Command]) Deck {
	d := Deck{Reads: map[string]ReadCommand{}}
	for name, c := range reads {
		d.Reads[name] = ReadCommand{Input: c.Input, Result: c.Result, Topics: c.Topics}
	}
	return d
}

// Read is a command a screen block may read: a builtin read of deck.
func (d *Deck) Read(command string) (ReadCommand, bool) {
	if d == nil {
		return ReadCommand{}, false
	}
	rc, ok := d.Reads[command]
	return rc, ok
}

// Fields are the fields of the items a read gives: those of its list, or of the list rows names in its object.
func (r ReadCommand) Fields(rows string) ([]string, bool) {
	var s Prop
	if json.Unmarshal(r.Result, &s) != nil {
		return nil, false
	}
	if rows != "" {
		list, ok := s.Properties[rows]
		if s.Kind() != "object" || !ok {
			return nil, false
		}
		s = list
	}
	if s.Kind() != "array" || s.Items == nil || s.Items.Kind() != "object" {
		return nil, false
	}
	return slices.Sorted(maps.Keys(s.Items.Properties)), true
}

// LoadScreens parses the screens deck ships, its own and those of every project, and checks them like a
// manifest's against d's reads: they read deck-wide sources and their buttons come from them.
func (d *Deck) LoadScreens(raw []byte) error {
	var all struct {
		Menu    []string          `json:"menu"`
		Screens []json.RawMessage `json:"screens"`
		Project []json.RawMessage `json:"project"`
		Widgets []json.RawMessage `json:"widgets"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return err
	}
	var errs []error
	parse := func(list []json.RawMessage) []Screen {
		var out []Screen
		for _, s := range list {
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(s))
			if err == nil {
				err = screenSchema.Validate(doc)
			}
			var sc Screen
			if err == nil {
				err = json.Unmarshal(s, &sc)
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			out = append(out, sc)
		}
		return out
	}
	screens, project := parse(all.Screens), parse(all.Project)
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	(&Manifest{Screens: screens, Menu: all.Menu, collections: map[string]*Collection{}, commands: map[string]*Command{}}).checkScreenList(d, true, fail)
	(&Manifest{Screens: project, collections: map[string]*Collection{}, commands: map[string]*Command{}}).checkScreenList(d, true, fail)
	for _, name := range all.Menu {
		if !slices.ContainsFunc(screens, func(s Screen) bool { return s.Name == name }) {
			errs = append(errs, fmt.Errorf("menu: unknown screen %q", name))
		}
	}
	widgets := make([]Widget, 0, len(all.Widgets))
	for _, raw := range all.Widgets {
		var w Widget
		if err := json.Unmarshal(raw, &w); err != nil {
			errs = append(errs, err)
			continue
		}
		(&Manifest{Widget: &w, collections: map[string]*Collection{}, commands: map[string]*Command{}}).checkWidget(d, func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("widget %q: "+format, append([]any{w.Name}, a...)...))
		})
		widgets = append(widgets, w)
	}
	d.Menu, d.Screens, d.Project, d.Widgets = all.Menu, screens, project, widgets
	return errors.Join(errs...)
}

// DeckWidget is the widget of deck by its name, nil when deck has none.
func (d *Deck) DeckWidget(name string) *Widget {
	if d == nil {
		return nil
	}
	if i := slices.IndexFunc(d.Widgets, func(w Widget) bool { return w.Name == name }); i >= 0 {
		return &d.Widgets[i]
	}
	return nil
}

// Screen is the screen of deck by its name, nil when deck has none.
func (d *Deck) Screen(name string) *Screen {
	if d == nil {
		return nil
	}
	if i := slices.IndexFunc(d.Screens, func(s Screen) bool { return s.Name == name }); i >= 0 {
		return &d.Screens[i]
	}
	return nil
}

// FormAddress is the address of the form of command in s at, such as #/deck/settings?dialog=secret&tab=Advanced, with
// the parameters its values read; false when s has none.
func FormAddress(at string, s *Screen, command string) (string, []string, bool) {
	f, ok := FormOf(s, command)
	if !ok || s.Record != "" {
		return "", nil, false
	}
	q := url.Values{}
	for i, t := range f.Tabs {
		q.Set([]string{"tab", "sub"}[min(i, 1)], t)
	}
	if f.Dialog != "" {
		q.Set("dialog", f.Dialog)
	}
	at += s.Name
	if len(q) > 0 {
		at += "?" + q.Encode()
	}
	return at, f.Params, true
}

// Form is the address of the form of a command of deck on its screens, settings first, filled with values; "" when
// no screen of deck has it.
func (d *Deck) Form(command string, values map[string]string) string {
	order := slices.Clone(d.Screens)
	slices.SortStableFunc(order, func(a, b Screen) int { return btoi(b.Name == "settings") - btoi(a.Name == "settings") })
	for i := range order {
		at, _, ok := FormAddress("#/deck/", &order[i], command)
		if !ok {
			continue
		}
		path, query, _ := strings.Cut(at, "?")
		q, _ := url.ParseQuery(query)
		for k, v := range values {
			q.Set(k, v)
		}
		if len(q) == 0 {
			return path
		}
		return path + "?" + q.Encode()
	}
	return ""
}
