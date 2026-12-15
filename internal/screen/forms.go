package screen

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
	"deck2/master"
)

// form gives a form the commands it can call with their schemas and the action of each; on a record page the edit
// of the record takes the schema of its collection, its values and the fields that do not change.
func (r *renderer) form(b manifest.Block) (protocol.Data, error) {
	v := &protocol.Form{Project: r.req.Project.Name}
	cmds := []map[string]any{}
	fixed := b.Fixed
	switch {
	case b.Command == manifest.RecordUpdate:
		c, err := r.src.Command(r.ctx, r.scope.Workspace, manifest.RecordUpdate)
		if err != nil {
			return nil, err
		}
		col := r.req.Manifest.Collection(r.req.Screen.Record)
		var schema map[string]any
		if err := json.Unmarshal(col.Schema, &schema); err != nil {
			return nil, err
		}
		c["input"], c["order"] = schema, manifest.PropertyOrder(col.Schema)
		cmds = []map[string]any{c}
		v.Values, v.Record = plain(r.record), r.req.Record
		// The edit sends the fields of the form as the JSON of one field.
		v.Send = manifest.Answer("", manifest.RecordUpdate, "data", map[string]any{"record": r.req.Record})
		ro := append([]string{}, col.Immutable...)
		if slices.Contains(manifest.PropertyOrder(col.Schema), col.Key) && !slices.Contains(ro, col.Key) {
			ro = append(ro, col.Key)
		}
		v.Readonly = ro
	case b.Command != "":
		name := b.Command
		if !r.deck() && !registry.IsBuiltin(name) {
			name = r.req.Project.Name + "." + name
		}
		c, err := r.src.Command(r.ctx, r.scope.Workspace, name)
		if err != nil {
			return nil, err
		}
		cmds = []map[string]any{c}
		// A deck command on a screen of a project works on that project, which the form sends unseen.
		if in, _ := c["input"].(map[string]any); !r.deck() && registry.IsBuiltin(name) && in != nil {
			if props, _ := in["properties"].(map[string]any); props["project"] != nil {
				v.Values = map[string]any{}
				v.Values["project"] = r.req.Project.Name
				fixed = append(slices.Clone(fixed), "project")
			}
		}
	default:
		items, _, _, err := r.filtered(*b.Source, nil, nil, nil)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			c, err := r.src.Command(r.ctx, r.scope.Workspace, fmt.Sprint(it["name"]))
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, c)
		}
	}
	for _, c := range cmds {
		r.trCommand(c)
		// The form presses its command by this action, its fields as the input, on a button of its verb.
		c["action"] = &manifest.Press{Command: fmt.Sprint(c["name"]), Verb: formVerb(fmt.Sprint(c["name"]))}
	}
	v.Commands = cmds
	if len(cmds) == 1 {
		if len(b.Values) > 0 {
			if err := r.formValues(v, b, cmds[0]); err != nil {
				return nil, err
			}
		}
		fix(v, fixed, cmds[0])
	}
	if len(cmds) == 1 && b.Source == nil {
		choices, err := r.choices(b, cmds[0])
		if err != nil {
			return nil, err
		}
		if len(choices) > 0 {
			v.Choices = choices
		}
	}
	v.KeepOpen = b.KeepOpen
	out := protocol.Value(v)
	if len(cmds) == 0 {
		out.Empty("", "")
	}
	return out, nil
}

// trCommand puts the texts of a command a form shows in the owner's language: its title, its description, and
// the title and description of each field, the field named by a translation of its name where it has no title.
func (r *renderer) trCommand(c map[string]any) {
	for _, k := range []string{"title", "description"} {
		if s, ok := c[k].(string); ok {
			c[k] = r.tr(s)
		}
	}
	in, _ := c["input"].(map[string]any)
	props, _ := in["properties"].(map[string]any)
	for name, p := range props {
		s, ok := p.(map[string]any)
		if !ok {
			continue
		}
		if t, ok := s["title"].(string); ok {
			s["title"] = r.tr(t)
		} else if t := r.tr(name); t != name {
			s["title"] = t
		} else {
			s["title"] = r.tr(manifest.KeyWord(name))
		}
		if d, ok := s["description"].(string); ok {
			s["description"] = r.tr(d)
		}
	}
}

// formVerbs are the verbs of a form's button by the last word of its command's name, beside the verbs themselves.
var formVerbs = map[string]string{"set": "save", "update": "save", "create": "add", "add": "add", "import": "add",
	"link": "add", "approve": "allow", "finish": "continue"}

// formVerb is the verb of the button of a form of a command, such as save for deck.model_set; empty for none.
func formVerb(command string) string {
	word := command[strings.LastIndexAny(command, "._")+1:]
	if v, ok := formVerbs[word]; ok {
		return v
	}
	if manifest.IsVerb(word) {
		return word
	}
	return ""
}

// formValues fill fields of a form, resolved over the record of the page or the first item of its fill and the params;
// a value that resolves to nothing leaves its field to the owner, one that fails is an error.
func (r *renderer) formValues(v *protocol.Form, b manifest.Block, cmd map[string]any) error {
	got := v.Values
	if got == nil {
		got = map[string]any{}
	}
	in, _ := json.Marshal(cmd["input"])
	types := manifest.ObjectOf(in).Types()
	env := r.withParam(r.record)
	if b.Fill != nil {
		items, err := r.items(*b.Fill, nil)
		if err != nil {
			return fmt.Errorf("fill: %w", err)
		}
		env = r.withParam(map[string]any{})
		if len(items) > 0 {
			env = r.withParam(items[0])
		}
	}
	for field, raw := range b.Values {
		val, err := manifest.Resolve(raw, types[field], env)
		if err != nil {
			return fmt.Errorf("values %s: %w", field, err)
		}
		if val != nil {
			got[field] = val
		}
	}
	if len(got) > 0 {
		v.Values = got
	}
	return nil
}

// fix moves the values of the fixed fields of a form apart and drops those fields from the input it shows, so the
// owner neither sees nor changes them; the form sends them, but an empty text or none, with what the owner fills in.
func fix(v *protocol.Form, fixed []string, cmd map[string]any) {
	got := v.Values
	if len(fixed) == 0 {
		return
	}
	in, _ := cmd["input"].(map[string]any)
	if raw, ok := cmd["input"].(json.RawMessage); ok {
		_ = json.Unmarshal(raw, &in)
	}
	props, _ := in["properties"].(map[string]any)
	out := map[string]any{}
	for _, name := range fixed {
		if val, ok := got[name]; ok && val != "" {
			out[name] = val
		}
		delete(got, name)
		delete(props, name)
		if req, ok := in["required"].([]any); ok {
			in["required"] = slices.DeleteFunc(req, func(x any) bool { return x == name })
		}
	}
	if order, ok := cmd["order"].([]string); ok {
		cmd["order"] = slices.DeleteFunc(order, func(k string) bool { return slices.Contains(fixed, k) })
	}
	if in != nil {
		cmd["input"] = in
	}
	if len(out) > 0 {
		v.Fixed = out
	}
	if len(got) == 0 {
		v.Values = nil
	}
}

// choices are the values a form offers by field: those its block reads from a source, the projects of the
// workspace for a field that names a project, and the values of an enum the owner's language translates.
func (r *renderer) choices(b manifest.Block, cmd map[string]any) (map[string][]protocol.Option, error) {
	out := map[string][]protocol.Option{}
	in, _ := cmd["input"].(map[string]any)
	if raw, ok := cmd["input"].(json.RawMessage); ok {
		_ = json.Unmarshal(raw, &in)
	}
	props, _ := in["properties"].(map[string]any)
	for field, p := range props {
		if opts := r.enum(p); opts != nil {
			out[field] = opts
		}
		if s, _ := p.(map[string]any); s["format"] == "project" {
			if _, set := b.Choices[field]; !set {
				b.Choices = maps.Clone(b.Choices)
				if b.Choices == nil {
					b.Choices = map[string]manifest.Choice{}
				}
				b.Choices[field] = manifest.Choice{Source: manifest.Source{From: registry.Deck("projects_list"), Input: map[string]any{"project": ""}, Sort: "name"}, Value: "name", Icon: "icon ?? nil"}
			}
		}
	}
	for field, ch := range b.Choices {
		items, _, _, err := r.filtered(ch.Source, nil, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("choices %q: %w", field, err)
		}
		opts := make([]protocol.Option, 0, len(items))
		for _, it := range items {
			v, err := r.eval(ch.Value, it)
			if err != nil {
				return nil, fmt.Errorf("choices %q value: %w", field, err)
			}
			label := fmt.Sprint(v)
			if ch.Label != "" {
				l, err := r.eval(ch.Label, it)
				if err != nil {
					return nil, fmt.Errorf("choices %q label: %w", field, err)
				}
				label = fmt.Sprint(l)
			}
			opt := protocol.Option{Value: v, Label: label}
			said := map[string]*string{"note": &opt.Note, "logo": &opt.Logo, "icon": &opt.Icon, "group": &opt.Group}
			for key, e := range map[string]string{"note": ch.Note, "logo": ch.Logo, "icon": ch.Icon, "group": ch.Group} {
				if e == "" {
					continue
				}
				x, err := r.eval(e, it)
				if err != nil {
					return nil, fmt.Errorf("choices %q %s: %w", field, key, err)
				}
				if x != nil && x != "" {
					*said[key] = fmt.Sprint(x)
				}
			}
			opts = append(opts, opt)
		}
		// A source that offers nothing leaves its field typed.
		if len(opts) > 0 {
			out[field] = opts
		}
	}
	return out, nil
}

// enum are the values of an enum field, or of the items of a list field, with their translations, but for the empty
// one, which is no choice; none when no value has one.
func (r *renderer) enum(p any) []protocol.Option {
	s, _ := p.(map[string]any)
	values, _ := s["enum"].([]any)
	if items, _ := s["items"].(map[string]any); values == nil && items != nil {
		values, _ = items["enum"].([]any)
	}
	var out []protocol.Option
	said := false
	for _, v := range values {
		if v == "" {
			continue
		}
		label := r.tr(fmt.Sprint(v))
		if label == fmt.Sprint(v) {
			label = r.tr(manifest.KeyWord(label))
		}
		said = said || label != fmt.Sprint(v)
		out = append(out, protocol.Option{Value: v, Label: label})
	}
	if !said {
		return nil
	}
	return out
}

// custom gives a custom block its HTML, the items of its source, the record of the page, its params, the buttons
// it may press and the project whose files it reads; the client passes them through the MCP Apps bridge and nothing else.
func (r *renderer) custom(id string, b manifest.Block) (protocol.Data, error) {
	from := r.req.Project.Name
	if r.deck() {
		// A custom block of a screen of deck is a document the master ships.
		from = master.Name
	}
	got, err := r.src.Read(r.ctx, documentRead, map[string]any{"project": from, "name": b.Document}, r.scope)
	if err != nil && fault.Status(err) != http.StatusNotFound {
		return nil, err
	}
	d, _ := got.(map[string]any)
	html, _ := d["text"].(string)
	if d["kind"] != docs.KindCustom || html == "" {
		return nil, fmt.Errorf("no custom document %q", b.Document)
	}
	v := &protocol.Custom{HTML: html, Project: r.req.Project.Name}
	if r.req.Brief {
		v.Name = b.Document
	}
	if b.Source != nil {
		items, _, _, err := r.filtered(*b.Source, nil, nil, nil)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(items))
		for _, it := range items {
			it = plain(it)
			if len(b.Source.Fields) > 0 {
				it = only(it, b.Source.Fields)
			}
			out = append(out, it)
		}
		v.Items = out
	}
	var head []*manifest.Press
	if len(b.Head) > 0 {
		if head, err = r.actions(b.Head, 0, map[string]any{"rows": v.Items}); err != nil {
			return nil, fmt.Errorf("head: %w", err)
		}
	}
	if r.record != nil {
		v.Record = plain(r.record)
	}
	if len(b.Params) > 0 {
		params := map[string]any{}
		env := r.withParam(r.record)
		for _, name := range slices.Sorted(maps.Keys(b.Params)) {
			val, err := manifest.Resolve(b.Params[name], "any", env)
			if err != nil {
				return nil, fmt.Errorf("params %s: %w", name, err)
			}
			params[name] = val
		}
		v.Params = params
	}
	if v.Actions, err = r.customActions(id, b, v); err != nil {
		return nil, err
	}
	out := protocol.Value(v)
	if len(head) > 0 {
		out.Head(head)
	}
	return out, nil
}

// only is an item cut to the fields a custom block takes, with its id.
func only(it map[string]any, fields []string) map[string]any {
	out := map[string]any{}
	for _, k := range append([]string{"_id"}, fields...) {
		if v, ok := it[k]; ok {
			out[k] = v
		}
	}
	return out
}

// plain is an item without what deck adds for its own blocks, keeping its id.
func plain(it map[string]any) map[string]any {
	out := map[string]any{}
	for k, x := range it {
		if !strings.HasPrefix(k, "_") || k == "_id" {
			out[k] = x
		}
	}
	return out
}
