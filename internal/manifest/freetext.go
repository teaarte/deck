package manifest

import "encoding/json"

// FreeText says a value of schema may hold text from outside: a string not of enum or const, no type, a $ref, an object
// open to undeclared fields or names, an array of undeclared items, or a part of them; no schema. spec: GATE-018
func FreeText(schema json.RawMessage) bool {
	var v any
	if len(schema) == 0 || json.Unmarshal(schema, &v) != nil {
		return true
	}
	return free(v)
}

// free is FreeText of a decoded schema.
func free(v any) bool {
	switch s := v.(type) {
	case bool:
		return s
	case map[string]any:
		if _, ok := s["enum"]; ok {
			return false
		}
		if _, ok := s["const"]; ok {
			return false
		}
		if _, ok := s["$ref"]; ok {
			return true
		}
		branched := false
		for _, k := range []string{"anyOf", "oneOf", "allOf"} {
			bs, ok := s[k].([]any)
			if !ok {
				continue
			}
			branched = true
			for _, b := range bs {
				if free(b) {
					return true
				}
			}
		}
		var types []string
		switch t := s["type"].(type) {
		case string:
			types = []string{t}
		case []any:
			for _, x := range t {
				if n, ok := x.(string); ok {
					types = append(types, n)
				}
			}
		case nil:
			return !branched
		default:
			return true
		}
		if len(types) == 0 {
			return true
		}
		for _, t := range types {
			switch t {
			case "number", "integer", "boolean", "null":
			case "object":
				if freeObject(s) {
					return true
				}
			case "array":
				if freeArray(s) {
					return true
				}
			default:
				return true
			}
		}
		return false
	}
	return true
}

// freeObject says an object schema may hold free text in a property, in properties it does not declare, or in the names
// of properties a pattern or additionalProperties admits, unless propertyNames fixes them.
func freeObject(s map[string]any) bool {
	for _, k := range []string{"properties", "patternProperties"} {
		ps, _ := s[k].(map[string]any)
		for _, p := range ps {
			if free(p) {
				return true
			}
		}
	}
	extra, ok := s["additionalProperties"]
	if !ok || free(extra) {
		return true
	}
	patterns, _ := s["patternProperties"].(map[string]any)
	if extra == false && len(patterns) == 0 {
		return false
	}
	names, named := s["propertyNames"]
	return !named || free(names)
}

// freeArray says an array schema may hold free text in its items.
func freeArray(s map[string]any) bool {
	if ps, ok := s["prefixItems"].([]any); ok {
		for _, p := range ps {
			if free(p) {
				return true
			}
		}
	}
	// Items past prefixItems, or of no schema, may be anything unless items closes them.
	items, ok := s["items"]
	return !ok || free(items)
}
