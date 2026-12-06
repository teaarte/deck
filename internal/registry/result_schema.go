package registry

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

var rawType = reflect.TypeFor[json.RawMessage]()

// Answers gives a command that is not a read the result schema of Out, so a form draws its answer by it.
func Answers[Out any](c *Command) *Command {
	c.Result, _ = json.Marshal(resultSchema(reflect.TypeFor[Out]()))
	return c
}

// Enumer is a string type of a result field whose values a list kept in Go names, where a tag cannot.
type Enumer interface{ Enum() []string }

func resultSchema(t reflect.Type) map[string]any { return schemaOf(t, map[reflect.Type]bool{}) }

// schemaOf is the schema of t; a struct inside itself, as an undo of a button, is an object.
func schemaOf(t reflect.Type, in map[reflect.Type]bool) map[string]any {
	if t == rawType {
		return map[string]any{}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return schemaOf(t.Elem(), in)
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64, reflect.Int32:
		return map[string]any{"type": "integer"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schemaOf(t.Elem(), in)}
	case reflect.Map:
		return map[string]any{"type": "object"}
	case reflect.Struct:
		if in[t] {
			return map[string]any{"type": "object"}
		}
		in[t] = true
		defer delete(in, t)
		props, required := map[string]any{}, []string{}
		resultFields(t, props, &required, in)
		slices.Sort(required)
		return map[string]any{"type": "object", "properties": props, "required": required}
	}
	return map[string]any{}
}

// resultFields puts the fields of t in props; a field JSON always writes, one without omitempty, is required.
func resultFields(t reflect.Type, props map[string]any, required *[]string, in map[reflect.Type]bool) {
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			resultFields(f.Type, props, required, in)
			continue
		}
		name, ok := fieldName(f)
		if !ok {
			continue
		}
		n, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if n == "" {
			panic("registry: field " + f.Name + " of a result has no json name")
		}
		if !slices.Contains(strings.Split(opts, ","), "omitempty") && !slices.Contains(strings.Split(opts, ","), "omitzero") {
			*required = append(*required, name)
		}
		props[name] = schemaOf(f.Type, in)
		if e := f.Tag.Get("enum"); e != "" && f.Type.Kind() == reflect.String {
			props[name] = map[string]any{"type": "string", "enum": strings.Split(e, "|")}
		}
		if e, ok := reflect.Zero(f.Type).Interface().(Enumer); ok && f.Type.Kind() == reflect.String {
			props[name] = map[string]any{"type": "string", "enum": e.Enum()}
		}
		if m := f.Tag.Get("media"); m != "" && f.Type.Kind() == reflect.String {
			props[name] = map[string]any{"type": "string", "contentMediaType": m, "contentEncoding": "base64"}
		}
	}
}
