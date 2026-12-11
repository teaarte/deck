package screen

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
)

// parts is the read a confirm lists before the yes: only one of deck's on a screen deck ships, since the client
// calls it as the owner before any yes.
func (r *renderer) parts(a manifest.Action) string {
	if _, ok := r.req.Deck.Read(a.Parts); !ok || !a.Confirm || !r.ownScreen() {
		return ""
	}
	return a.Parts
}

// rowActions are the buttons of a block that hold for a row; one whose expression fails on the data of the row,
// such as a field the row lacks, is not on that row.
func (r *renderer) rowActions(b manifest.Block, it map[string]any) []*manifest.Press {
	id, _ := it["_id"].(int64)
	out := make([]*manifest.Press, 0, len(b.Actions))
	env := r.withParam(it)
	for _, a := range b.Actions {
		if act, err := r.action(a, id, env); err == nil && act != nil {
			for _, c := range b.Columns {
				if c.Pick != "" && (c.Pick == a.Verb || c.Pick == a.Label) && act.Input != "" && act.Options != nil {
					act.Pick = c.Pick
					labeled(act, func(o string) string { return fmt.Sprint(r.word(r.worded(b.Source, c.Bind, b.Filter), o)) })
				}
			}
			out = append(out, act)
		}
	}
	return out
}

// actions are the buttons that hold for an item, with what they take from it; an expression of a button that
// fails is an error of its block.
func (r *renderer) actions(as []manifest.Action, id int64, env map[string]any) ([]*manifest.Press, error) {
	out := make([]*manifest.Press, 0, len(as))
	env = r.withParam(env)
	for _, a := range as {
		act, err := r.action(a, id, env)
		if err != nil {
			return nil, fmt.Errorf("button %s: %w", cmp.Or(a.Label, a.Verb, a.Command, a.Screen), err)
		}
		if act != nil {
			out = append(out, act)
		}
	}
	return out, nil
}

// action is one button for an item, nil when its when does not hold.
func (r *renderer) action(a manifest.Action, id int64, env map[string]any) (*manifest.Press, error) {
	if a.When != "" {
		ok, err := manifest.Where(a.When, env)
		if err == nil && !ok {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("when: %w", err)
		}
	}
	var failed error
	value := func(v string) any {
		out, err := manifest.Resolve(v, "", env)
		failed = cmp.Or(failed, err)
		return out
	}
	// params leave out a value an expression leaves empty, such as the project of a row of the machine; a phrase given
	// to a field of format text of a command of deck is said in the owner's language.
	params := func(types map[string]string, texts []string) map[string]any {
		out := map[string]any{}
		for k, v := range a.Params {
			if !strings.HasPrefix(v, "=") && strings.Contains(v, " ") && slices.Contains(texts, k) {
				v = r.tr(v)
			}
			p, err := manifest.Resolve(v, types[k], env)
			failed = cmp.Or(failed, err)
			if p != nil {
				out[k] = p
			}
		}
		return out
	}
	// address are the params of a move to a screen, as the text of its address.
	address := func() map[string]any {
		ps := map[string]any{}
		for k, v := range params(nil, nil) {
			ps[k] = fmt.Sprint(v)
		}
		return ps
	}
	act := &manifest.Press{Label: a.Label, Verb: a.Verb, Icon: a.Icon, Input: a.Input, Primary: a.Primary, Confirm: a.Confirm,
		Parts: r.parts(a), Hold: a.Hold, Chat: a.Chat, Download: a.Download}
	// A label of an expression says what the button does for this item, such as what it allows from now on.
	if strings.HasPrefix(a.Label, "=") {
		if l, err := manifest.Resolve(a.Label, "", env); err == nil && l != nil {
			act.Label = fmt.Sprint(l)
		}
	}
	if v := value(a.Options); v != nil {
		act.Options = values(v)
		named := paired(v)
		if named != nil {
			act.Options = named[0]
		}
		if a.Command != "" && a.Input != "" {
			name := a.Command
			if !r.deck() && !registry.IsBuiltin(name) {
				name = r.req.Project.Name + "." + a.Command
			}
			values := r.inputEnum(name, a.Input)
			labeled(act, func(o string) string { return fmt.Sprint(r.word(among(values), o)) })
		}
		for j, each := range []*[]string{&act.Groups, &act.Notes, &act.Logos} {
			if g, ok := value([]string{a.Groups, a.Notes, a.Logos}[j]).([]any); ok && len(g) == len(act.Options) {
				*each = make([]string, len(g))
				for i, x := range g {
					(*each)[i] = fmt.Sprint(x)
				}
			}
		}
		if named != nil {
			act.Labels = named[1]
		}
	}
	act.Until = text(value(a.Until))
	switch {
	case a.URL != "":
		// An address an expression gives that is not of http or https leaves the item without the button.
		if act.URL = text(value(a.URL)); manifest.Outside(act.URL) != nil {
			return nil, failed
		}
	case a.Command == "" && a.Chat:
		// spec: SCR-007
		if r.ownScreen() || !strings.HasPrefix(a.Draft, "=") {
			act.Draft = text(value(a.Draft))
		}
	case strings.HasPrefix(a.Screen, "deck/") && !r.deck():
		act.Screen = strings.TrimPrefix(a.Screen, "deck/")
		if len(a.Params) > 0 {
			act.Params = address()
		}
	case a.Screen != "":
		act.Screen = text(value(a.Screen))
		if p := value(a.Project); p != nil {
			act.Project = text(p)
		} else if !r.deck() {
			act.Project = r.req.Project.Name
		}
		if v := value(a.Record); v != nil {
			act.Record, _ = strconv.ParseInt(text(v), 10, 64)
		} else if !r.deck() {
			if t := r.req.Manifest.Screen(a.Screen); t != nil && t.Record != "" {
				act.Record = id
			}
		}
		if len(a.Params) > 0 {
			act.Params = address()
		}
	default:
		name := a.Command
		if !r.deck() && !registry.IsBuiltin(name) {
			name = r.req.Project.Name + "." + a.Command
		}
		types := r.inputTypes(name)
		ps := params(types, r.inputTexts(name))
		// A command of deck on a screen of a project acts on that project unless the button names another.
		if _, ok := types["project"]; ok && registry.IsBuiltin(name) && ps["project"] == nil && !r.deck() {
			ps["project"] = r.req.Project.Name
		}
		if name == manifest.RecordDelete {
			ps["record"], act.Confirm, act.Parts = id, true, manifest.RecordParts
		}
		delete(ps, registry.AllowsKey)
		calls := ""
		if len(a.Allows) > 0 && !r.deck() && !r.inCustom {
			calls = r.allows(a.Allows, env, &failed)
		}
		// A press of a button of a module again while its run goes is that run, said to be running already.
		if _, ok := ps[registry.RetryKey]; !ok && a.Input == "" && len(a.FromBlock) == 0 && a.Verb != "undo" && !registry.IsBuiltin(name) {
			key := maps.Clone(ps)
			if calls != "" {
				key[registry.AllowsKey] = calls
			}
			b, _ := json.Marshal(key)
			ps[registry.RetryKey] = "press:" + string(b)
		}
		switch {
		case calls != "":
			ps[registry.AllowsKey] = r.src.Sign(name, calls)
		case !registry.IsBuiltin(name) && !r.inCustom && a.Verb != "undo":
			// The owner's press of a button deck drew starts a work with the yes to its module; a frame's does not.
			ps[registry.AllowsKey] = r.src.Sign(name, registry.NoCalls)
		}
		act.Command, act.Params = name, ps
		if fromBlock := slices.DeleteFunc(slices.Clone(a.FromBlock), registry.Reserved); len(fromBlock) > 0 {
			act.FromBlock = fromBlock
			// A screen of deck has no manifest of its own, so no record of a module to name.
			if c := r.moduleCommand(a.Command); c != nil {
				for _, f := range manifest.FieldsOf(c.InputSchema(), "record") {
					if slices.Contains(fromBlock, f) {
						act.FromItems = append(act.FromItems, f)
					}
				}
			}
		}
	}
	return act, failed
}

// customActions are the buttons the frame of the custom block of id may press, and the read of its module's files;
// each carries the button deck drew for this block, signed, which the registry checks a frame's call against.
func (r *renderer) customActions(id string, b manifest.Block, v *protocol.Custom) ([]*manifest.Press, error) {
	r.inCustom = true
	acts, err := r.actions(b.Actions, r.req.Record, r.record)
	r.inCustom = false
	if err != nil {
		return nil, err
	}
	if !r.deck() {
		acts = append(acts, &manifest.Press{Command: registry.Deck("file_read"), Params: map[string]any{"project": r.req.Project.Name},
			FromBlock: []string{"uri"}, Stays: true})
	}
	var ids []string
	for _, it := range append(slices.Clone(v.Items), v.Record) {
		if x, ok := it["_id"]; ok {
			ids = append(ids, fmt.Sprint(x))
		}
	}
	for _, act := range acts {
		if act.Command == "" {
			continue
		}
		if local := strings.TrimPrefix(act.Command, r.req.Project.Name+"."); !r.deck() && r.req.Manifest.Command(local) != nil {
			if _, ok := r.req.Manifest.CommandNeed(local); !ok {
				act.Stays = true
			}
		}
		d := registry.Drawn{Block: id, Command: act.Command, Params: maps.Clone(act.Params), Fill: act.FromBlock}
		maps.DeleteFunc(d.Params, func(k string, _ any) bool { return registry.Reserved(k) })
		if len(act.FromItems) > 0 {
			d.Items, d.IDs = act.FromItems, ids
		}
		payload, _ := json.Marshal(d)
		if act.Params == nil {
			act.Params = map[string]any{}
		}
		act.Params[registry.DrawnKey] = r.src.Sign(registry.DrawnKey, string(payload))
	}
	return acts, nil
}

// allows are the calls a press of a button stands for the owner's yes to, with the values of its item; the press
// gives them to the run it starts.
func (r *renderer) allows(as []manifest.Allowed, env map[string]any, failed *error) string {
	out := make([]map[string]any, 0, len(as))
	for _, w := range as {
		name := w.Command
		if !registry.IsBuiltin(name) {
			name = r.req.Project.Name + "." + name
		}
		types, ps := r.inputTypes(name), map[string]any{}
		for k, v := range w.Params {
			p, err := manifest.Resolve(v, types[k], env)
			*failed = cmp.Or(*failed, err)
			if p != nil {
				ps[k] = p
			}
		}
		call := map[string]any{"command": name, "params": ps}
		if !w.Literal() {
			call["row"] = true
		}
		out = append(out, call)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// paired are the values and labels of options given as items {value, label}; nil when they are plain values.
func paired(v any) *[2][]string {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil
	}
	var out [2][]string
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			return nil
		}
		value := text(m["value"])
		if value == "" {
			continue
		}
		out[0], out[1] = append(out[0], value), append(out[1], cmp.Or(text(m["label"]), value))
	}
	return &out
}

// inputTypes are the JSON types of the input fields of a command a button calls.
// labeled gives the options of a button the labels the owner reads, when one differs from its value.
func labeled(act *manifest.Press, label func(string) string) {
	opts := act.Options
	labels, named := make([]string, len(opts)), false
	for i, o := range opts {
		labels[i] = label(o)
		named = named || labels[i] != o
	}
	if named {
		act.Labels = labels
	}
}

// inputTexts are the fields of format text of the input of a command of deck a button calls.
func (r *renderer) inputTexts(name string) []string {
	if !registry.IsBuiltin(name) {
		return nil
	}
	if t, ok := r.texts[name]; ok {
		return t
	}
	c, _ := r.src.Command(r.ctx, r.scope.Workspace, name)
	in, _ := json.Marshal(c["input"])
	if r.texts == nil {
		r.texts = map[string][]string{}
	}
	r.texts[name] = manifest.ObjectOf(in).Format("text")
	return r.texts[name]
}

// inputEnum are the values a field of the input of a command takes, when its schema lists them.
func (r *renderer) inputEnum(name, field string) []string {
	if r.deck() || registry.IsBuiltin(name) {
		c, _ := r.src.Command(r.ctx, r.scope.Workspace, name)
		in, _ := json.Marshal(c["input"])
		return manifest.ObjectOf(in).Enum(field)
	}
	if c := r.req.Manifest.Command(strings.TrimPrefix(name, r.req.Project.Name+".")); c != nil {
		return manifest.ObjectOf(c.InputSchema()).Enum(field)
	}
	return nil
}

func (r *renderer) inputTypes(name string) map[string]string {
	if t, ok := r.types[name]; ok {
		return t
	}
	var out map[string]string
	if r.deck() || registry.IsBuiltin(name) {
		c, _ := r.src.Command(r.ctx, r.scope.Workspace, name)
		in, _ := json.Marshal(c["input"])
		out = manifest.ObjectOf(in).Types()
	} else if c := r.req.Manifest.Command(strings.TrimPrefix(name, r.req.Project.Name+".")); c != nil {
		out = manifest.ObjectOf(c.InputSchema()).Types()
	}
	if r.types == nil {
		r.types = map[string]map[string]string{}
	}
	r.types[name] = out
	return out
}

// moduleCommand is a command of the screen's module by its name; none on a screen of deck.
func (r *renderer) moduleCommand(name string) *manifest.Command {
	if r.deck() {
		return nil
	}
	return r.req.Manifest.Command(name)
}
