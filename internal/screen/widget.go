package screen

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

// Widget resolves a module's widget as a screen of its blocks, read whole, whose root is the widget node of its sizes.
func Widget(ctx context.Context, src Sources, req Request, w *manifest.Widget) (Drawn, error) {
	req.Screen = &manifest.Screen{Name: w.Name, Blocks: w.Blocks}
	req.Topics, req.Block = nil, ""
	d, err := Render(ctx, src, req)
	if err != nil {
		return Drawn{}, err
	}
	root := d.Screen.Nodes[rootID]
	root.Kind, root.Widget = "widget", &protocol.Widget{Sizes: w.Sizes}
	d.Screen.Nodes[rootID] = root
	// A widget whose every block is empty is empty at its root: its card shows the module's state. spec: SCR-026
	d.Data[rootID] = protocol.Ready()
	if len(root.Children) > 0 && !slices.ContainsFunc(root.Children, func(id string) bool {
		data, ok := d.Data[id]
		return !ok || data["state"] != protocol.StateEmpty
	}) {
		d.Data[rootID]["state"] = protocol.StateEmpty
	}
	return d, nil
}

// OwnWidget resolves a widget of deck into one message of deck's protocol: its buttons signed, as the root's data the
// value of each out by name; with Topics, only of the outs that follow one.
func OwnWidget(ctx context.Context, src Sources, req Request, w *manifest.OwnWidget) (Drawn, error) {
	req.Screen = &manifest.Screen{Name: w.Name}
	r := newRenderer(ctx, src, req, false)
	if req.In != nil {
		r.params = req.In
	}
	values, failed, empty, topics := map[string]any{}, []string{}, true, []string{}
	for _, o := range w.Out {
		follows := sourceTopics(req.Deck, o.Source)
		topics = union(topics, follows)
		if len(req.Topics) > 0 && !slices.ContainsFunc(req.Topics, func(t string) bool { return slices.Contains(follows, t) }) {
			continue
		}
		v, n, err := r.out(o)
		if errors.Is(err, OwnerOnly) {
			continue
		}
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", o.Name, err))
			continue
		}
		values[o.Name], empty = v, empty && n == 0
	}
	acts, err := r.actions(w.Actions, 0, map[string]any{})
	if err != nil {
		return Drawn{}, err
	}
	node := r.node(rootID, "widget", "", "")
	slices.Sort(topics)
	node.Props["topics"] = topics
	node.Widget = &protocol.Widget{Sizes: w.Sizes}
	for _, a := range acts {
		node.Widget.Actions = append(node.Widget.Actions, *a)
	}
	data := protocol.Ready().Value(values)
	switch {
	case len(failed) > 0:
		data["state"], data["error"] = protocol.StateError, strings.Join(failed, "; ")
	case empty && len(values) > 0:
		data["state"] = protocol.StateEmpty
	}
	d := Drawn{Data: map[string]protocol.Data{rootID: data}, Whole: true, Errors: failed}
	d.Screen = protocol.Screen{Root: rootID, Nodes: protocol.ScreenNodes{rootID: *node}}
	return d, nil
}

// out is a field's value and how many items its source gave: a scalar over rows, len(rows) by default; an array over
// each item, as many as the source's limit; an object the answer whole, a list of it cut to the limit.
func (r *renderer) out(o manifest.Out) (any, int, error) {
	if o.Type == "object" {
		input, err := r.input(o.Source.Input)
		if err != nil {
			return nil, 0, err
		}
		v, err := r.src.Read(r.ctx, o.Source.From, input, r.scope)
		if l, ok := v.([]any); ok && o.Source.Limit > 0 && len(l) > o.Source.Limit {
			v = l[:o.Source.Limit]
		}
		return v, 1, err
	}
	items, err := r.items(o.Source, nil)
	if err != nil {
		return nil, 0, err
	}
	items, _ = sortAndCut(items, o.Source)
	if o.Type == "array" {
		out := make([]any, 0, len(items))
		for _, it := range items {
			v, err := r.eval(o.Value, it)
			if err != nil {
				return nil, 0, err
			}
			out = append(out, v)
		}
		return out, len(items), nil
	}
	v, err := r.eval(cmp.Or(o.Value, "len(rows)"), map[string]any{"rows": items})
	return v, len(items), err
}
