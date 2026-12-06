package harness

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func MustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func Jsonl(recs ...map[string]any) string {
	var b strings.Builder
	for _, r := range recs {
		line, _ := json.Marshal(r)
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// JsonLines decodes a JSON value per line.
func JsonLines[T any](text string) []T {
	var out []T
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		if l == "" {
			continue
		}
		var v T
		_ = json.Unmarshal([]byte(l), &v)
		out = append(out, v)
	}
	return out
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func roundTrip(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func BlockData[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return v
}

func Merge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func Keys(m map[string]map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// SameJSON says whether got and want hold the same JSON by their fields, whatever the order of keys; a []byte,
// json.RawMessage or string is read as JSON text, any other value as what it marshals to.
func SameJSON(got, want any) bool {
	return reflect.DeepEqual(asJSON(got), asJSON(want))
}

func asJSON(v any) any {
	var text []byte
	switch x := v.(type) {
	case json.RawMessage:
		text = x
	case []byte:
		text = x
	case string:
		text = []byte(x)
	default:
		text = MustJSON(v)
	}
	var out any
	if err := json.Unmarshal(text, &out); err != nil {
		return struct{ notJSON string }{string(text)}
	}
	return out
}
