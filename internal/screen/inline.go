package screen

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"deck2/internal/manifest"
	"deck2/internal/store/db"
)

// inlineRows is the source of an inline block: the rows it was given.
const inlineRows = "inline"

// Inline is a block whose data is literal, resolved by the renderer of screens: Rows stand for the items of its
// source, the first of them for the values of a form, and Command is the command of a form whole.
type Inline struct {
	Project string
	Block   manifest.Block
	Rows    []map[string]any
	Command map[string]any
}

// Render gives what the block's component takes beside its data, and its data.
func (in Inline) Render(ctx context.Context) (props, data map[string]any) {
	b := in.Block
	req := Request{Project: db.Project{Name: in.Project}, Screen: &manifest.Screen{Name: inlineRows, Blocks: []manifest.Block{b}}}
	r := newRenderer(ctx, literal{rows: in.Rows, command: in.Command}, req, false)
	if b.Type == "form" {
		// The values of a form are the first row, each read by a name of its own.
		b.Command, b.Values, r.record = fmt.Sprint(in.Command["name"]), map[string]string{}, map[string]any{}
		if len(in.Rows) > 0 {
			for i, k := range slices.Sorted(maps.Keys(in.Rows[0])) {
				name := fmt.Sprintf("v%d", i)
				b.Values[k], r.record[name] = "="+name, in.Rows[0][k]
			}
		}
	} else {
		b.Source = &manifest.Source{From: inlineRows}
	}
	r.block("b0", b)
	props = map[string]any{}
	for k, v := range r.comps[len(r.comps)-1] {
		if !slices.Contains([]string{"id", "component", "span", "data", "title", "description"}, k) {
			props[k] = v
		}
	}
	data, _ = r.data["b0"].(map[string]any)
	return props, data
}

// literal are the sources of an inline block: its rows and the command of its form, nothing else.
type literal struct {
	rows    []map[string]any
	command map[string]any
}

func (l literal) Read(_ context.Context, command string, _ map[string]any, _ Scope) (any, error) {
	if command != inlineRows {
		return nil, fmt.Errorf("an inline block reads only its own rows, not %s", command)
	}
	out := make([]any, 0, len(l.rows))
	for _, row := range l.rows {
		out = append(out, maps.Clone(row))
	}
	return out, nil
}

func (l literal) Command(_ context.Context, _ int64, name string) (map[string]any, error) {
	if l.command == nil || l.command["name"] != name {
		return nil, fmt.Errorf("an inline block has no command %s", name)
	}
	return maps.Clone(l.command), nil
}

func (literal) File(context.Context, db.Project, any) (map[string]any, error) {
	return nil, fmt.Errorf("an inline block shows no files")
}

func (literal) Sign(string, string) string { return "" }
