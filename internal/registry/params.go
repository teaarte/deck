package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Def declares a builtin command, which then says the rights its calls need or that it stays in deck; its input schema is the fields of In in order: json name,
// `desc`, `type` past the Go type, `enum` joined by "|", `min` and `max` of a number, `opt` when optional; embedded structs add theirs.
func Def[In any](name, title, desc string, callers []string, h func(ctx context.Context, a Actor, in In) (any, error)) *Command {
	ps := fields(reflect.TypeFor[In]())
	return &Command{Name: Deck(name), Title: title, Description: desc, Callers: callers,
		Input: Params(ps...), Handler: Typed(h), params: ps}
}

// Static is the topic of a read whose result no event changes.
const Static = "static"

// On names the event topics after which a read gives another result, so a screen reads it again.
func (c *Command) On(topics ...string) *Command {
	c.Topics = topics
	return c
}

// Follows makes a read follow the topics of other reads of deck too, such as those of what it counts.
func (c *Command) Follows(reads ...string) *Command {
	c.follows = reads
	return c
}

// Brief makes a list read give a process's call these fields of each row unless it asks for fields; a.b is field b
// of the list a of an object with more lists. A name the result has not panics.
func (c *Command) Brief(fields ...string) *Command {
	for _, f := range fields {
		if name, _, _ := strings.Cut(f, "."); !slices.Contains(c.shape.names, name) {
			panic(c.Name + ": no field " + name + " to give in brief")
		}
	}
	c.brief = fields
	return c
}

// Enum sets the values of a parameter that a tag cannot name, such as a list kept in Go.
func (c *Command) Enum(param string, values ...string) *Command {
	for i := range c.params {
		if c.params[i].Name == param {
			c.params[i].Type, c.params[i].Enum = "enum", values
		}
	}
	c.Input = Params(c.params...)
	return c
}

// Limit is n within 1..most, or def when it is not given or out of range.
func Limit(n, def, most int64) int64 {
	if n <= 0 || n > most {
		return def
	}
	return n
}

// Read declares a builtin command like Def that changes nothing, so a screen may show its result; the result schema
// is the json fields of Out, and a nil list comes back empty.
func Read[In, Out any](name, title, desc string, callers []string, h func(ctx context.Context, a Actor, in In) (Out, error)) *Command {
	c := Def(name, title, desc, callers, func(ctx context.Context, a Actor, in In) (any, error) {
		out, err := h(ctx, a, in)
		if err != nil {
			return nil, err
		}
		if v := reflect.ValueOf(out); v.Kind() == reflect.Slice && v.IsNil() {
			return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
		}
		return out, nil
	})
	c.Result, _ = json.Marshal(resultSchema(reflect.TypeFor[Out]()))
	c.Readable, c.stays = true, true
	// A read gives the data of deck it reads, unless it declares it gives only deck's words.
	c.Gate.Brings = FromData
	if slices.ContainsFunc(c.params, func(p Param) bool { return p.Name == "fields" }) {
		return c
	}
	c.params = append(c.params, Param{Name: "fields", Type: "string[]", Optional: true,
		Desc: "Only these fields of each row or the result; a.b goes into a, its JSON text or list items"})
	c.Input = Params(c.params...)
	whole := c.Handler
	sh := shapeOf(reflect.TypeFor[Out]())
	c.shape = sh
	c.Handler = func(ctx context.Context, a Actor, in json.RawMessage) (any, error) {
		got, err := whole(ctx, a, in)
		// A result with its own line of the journal keeps it; the fields cut its data.
		res, wrapped := got.(Result)
		out := got
		if wrapped {
			out = res.Data
		}
		give := func(v any) any {
			if !wrapped {
				return v
			}
			res.Data = v
			return res
		}
		var f struct{ Fields []string }
		if err != nil || json.Unmarshal(in, &f) != nil {
			return got, err
		}
		brief := len(f.Fields) == 0
		if brief {
			if len(c.brief) == 0 || !short(ctx) {
				return got, nil
			}
			f.Fields = c.brief
		}
		v, err := plain(out)
		if err != nil {
			return give(nil), err
		}
		if bad, names := sh.unknown(v, f.Fields); len(bad) > 0 {
			return give(nil), Invalid("%s has no field %s; its fields are %s", c.Name, strings.Join(bad, ", "), strings.Join(names, ", "))
		}
		var pics []Picture
		if p, ok := out.(Pictured); ok {
			pics = p.Pictures()
		}
		keep := treeOf(sh.fields(f.Fields))
		if left := keep.left(v, ""); brief && len(left) > 0 {
			return give(briefed{keep.cut(v), pics, fmt.Sprintf("deck: %s gave only %s of each row and left out %s; ask for them by fields.",
				c.Name, strings.Join(c.brief, ", "), strings.Join(left, ", "))}), nil
		}
		if len(pics) > 0 {
			return give(pictured{keep.cut(v), pics}), nil
		}
		return give(keep.cut(v)), nil
	}
	return c
}
