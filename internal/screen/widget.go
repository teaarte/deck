package screen

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

// Widget roles: lead is the field a size shows first, line one more it has room for, button a button it shows, hide
// what it leaves out.
const (
	RoleLead   = "lead"
	RoleLine   = "line"
	RoleButton = "button"
	RoleHide   = "hide"
)

// Widget resolves a widget into one message of deck's protocol: its node with out typed, in, actions signed, sizes and
// roles, and as the root's data the value of each out by name; with Topics, only of the outs that follow one.
func Widget(ctx context.Context, src Sources, req Request, w *manifest.Widget) (Drawn, error) {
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
	pw := &protocol.Widget{Sizes: w.Sizes, Out: make([]protocol.OutField, 0, len(w.Out)), Roles: roles(w, acts)}
	for _, o := range w.Out {
		f := outField(o.Name, o.OutType)
		if o.Title != "" {
			title := r.tr(o.Title)
			f.Title = &title
		}
		pw.Out = append(pw.Out, f)
	}
	if len(w.In) > 0 {
		if err := json.Unmarshal(w.In, &pw.In); err != nil {
			return Drawn{}, fmt.Errorf("widget in: %w", err)
		}
	}
	for _, a := range acts {
		pw.Actions = append(pw.Actions, *a)
	}
	node.Widget = pw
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

// out is a field's value and how many items its source gave: a scalar over rows, len(rows) by default; an array or a
// series over each item, as many as the source's limit; an object the answer whole, a list of it cut to the limit.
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
	switch {
	case o.Series:
		if len(items) > ChartPoints {
			items = items[len(items)-ChartPoints:]
		}
		s := protocol.Series{Label: r.tr(cmp.Or(o.Title, o.Name)), Values: []float64{}}
		for _, it := range items {
			v, err := r.eval(o.Value, it)
			if err != nil {
				return nil, 0, err
			}
			// A value that is no number leaves no point.
			if f, ok := number(v); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
				s.Values = append(s.Values, f)
			}
		}
		return s, len(items), nil
	case o.Type == "array":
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

// outField is a field of out in the protocol's type.
func outField(name string, t manifest.OutType) protocol.OutField {
	f := protocol.OutField{Name: name, Enum: t.Enum}
	if t.Type != "" {
		typ := protocol.OutFieldType(t.Type)
		f.Type = &typ
	}
	if t.Format != "" {
		f.Format = t.Format
	}
	if t.ContentMediaType != "" {
		f.ContentMediaType = &t.ContentMediaType
	}
	if t.Series {
		f.Series = &t.Series
	}
	if t.Items != nil {
		items := outField("", *t.Items)
		f.Items = &items
	}
	return f
}

// roleKey is the key of a role: the kind (out, in or action) and the name of a field or the index of an action.
func roleKey(kind, name string) string { return kind + ":" + name }

// roles place out, in and the actions for every size by the order of out: a size of n cells leads with the first,
// shows the next n-1 and hides the rest; one cell holds no fields of in and no buttons.
func roles(w *manifest.Widget, acts []*manifest.Press) protocol.WidgetRoles {
	out := protocol.WidgetRoles{}
	in := manifest.ObjectOf(w.In).Fields()
	for _, size := range w.Sizes {
		cols, rows, ok := manifest.Size(size)
		if !ok {
			continue
		}
		cells, place := cols*rows, map[string]string{}
		for i, o := range w.Out {
			place[roleKey("out", o.Name)] = RoleHide
			switch {
			case i == 0:
				place[roleKey("out", o.Name)] = RoleLead
			case i < cells:
				place[roleKey("out", o.Name)] = RoleLine
			}
		}
		field, button := RoleLine, RoleButton
		if cells == 1 {
			field, button = RoleHide, RoleHide
		}
		for _, f := range in {
			place[roleKey("in", f)] = field
		}
		for i := range acts {
			place[roleKey("action", strconv.Itoa(i))] = button
		}
		out[size] = place
	}
	return out
}
