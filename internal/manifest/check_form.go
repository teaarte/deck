package manifest

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/registry"
)

// form checks a form: one command the owner may call, or a choice of them from the commands source.
func (c *screenCheck) form(where string, b Block) {
	switch {
	case b.Source != nil && b.Source.From != CommandsSource:
		c.fail("%s: a form picks its command from %s", where, CommandsSource)
	case b.Source != nil && b.Fill != nil:
		c.fail("%s: a form that picks its command has no fill", where)
	case b.Source != nil:
		c.source(where, b.Type, *b.Source)
	case b.Command == RecordUpdate:
		if c.screen.Record == "" {
			c.fail("%s: %s edits the record of its page; the screen needs record", where, RecordUpdate)
		}
	case c.deck:
		if !registry.IsBuiltin(b.Command) {
			c.fail("%s: a form of a deck screen calls a deck command", where)
		}
	default:
		cmd := c.m.commands[b.Command]
		switch {
		case cmd == nil:
			c.fail("%s: unknown command %q", where, b.Command)
		case !slices.Contains(cmd.Callable(), registry.Owner):
			c.fail("%s: command %q cannot be called by the owner", where, b.Command)
		}
	}
	c.choices(where, b)
	c.values(where, b)
}

// values checks the values of a form: fields of its input, filled from fields of the record of the page or its fill.
func (c *screenCheck) values(where string, b Block) {
	var input json.RawMessage
	switch cmd := c.m.commands[b.Command]; {
	case b.Command == RecordUpdate:
		if col := c.m.collections[c.screen.Record]; col != nil {
			input = col.Schema
		}
	case cmd != nil:
		input = cmd.InputSchema()
	}
	props := PropertyOrder(input)
	fields := c.pageFields()
	if b.Fill != nil {
		got, ok := c.fill(where, *b.Fill)
		if !ok {
			return
		}
		fields = c.withParam(got)
	}
	for _, field := range slices.Sorted(maps.Keys(b.Values)) {
		at := fmt.Sprintf("%s values %q", where, field)
		if input != nil && !slices.Contains(props, field) {
			c.fail("%s: the input has no field %q", at, field)
		}
		if e, ok := strings.CutPrefix(b.Values[field], "="); ok {
			if _, err := compileField(e, fields); err != nil {
				c.fail("%s: %v", at, err)
			}
			continue
		}
		if f, ok := strings.CutPrefix(b.Values[field], "$record."); ok {
			c.fail("%s: %v", at, gone(f))
		}
	}
	for _, field := range b.Fixed {
		if _, ok := b.Values[field]; !ok {
			c.warn("%s fixed %q: a fixed field takes its value from values", where, field)
		}
	}
}

// fill checks the read a form's values read: the fields of its one object, or of an item of its list.
func (c *screenCheck) fill(where string, src Source) ([]string, bool) {
	if c.catalog != nil && src.Rows == "" {
		if rc, ok := c.catalog.Read(src.From); ok {
			if fields, ok := rc.Object(); ok {
				return fields, true
			}
		}
	}
	return c.source(where+" fill", "form", src)
}

// choices checks the choices of a form: fields of its input, read from a source, with expressions over its items.
func (c *screenCheck) choices(where string, b Block) {
	var input json.RawMessage
	switch cmd := c.m.commands[b.Command]; {
	case len(b.Choices) == 0:
		return
	case b.Source != nil:
		c.fail("%s choices: a form that picks its command has no choices", where)
		return
	case b.Command == RecordUpdate:
		if col := c.m.collections[c.screen.Record]; col != nil {
			input = col.Schema
		}
	case cmd != nil:
		input = cmd.InputSchema()
	}
	props := PropertyOrder(input)
	for _, field := range slices.Sorted(maps.Keys(b.Choices)) {
		ch := b.Choices[field]
		at := fmt.Sprintf("%s choices %q", where, field)
		if input != nil && !slices.Contains(props, field) {
			c.fail("%s: the input has no field %q", at, field)
			continue
		}
		fields, ok := c.source(at, "choices", ch.Source)
		if !ok {
			continue
		}
		for _, e := range []string{ch.Value, ch.Label, ch.Note, ch.Logo, ch.Icon, ch.Group} {
			if _, err := compileField(e, fields); e != "" && err != nil {
				c.fail("%s: %v", at, err)
			}
		}
	}
}
