package schemas

import (
	"bytes"
	"maps"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Compile compiles a JSON Schema that stands at url; a fragment of url compiles that part of it.
func Compile(raw []byte, url string) (*jsonschema.Schema, error) {
	return CompileWith(raw, url, nil)
}

// CompileWith is Compile of a schema that refers to others, each of also standing at its url.
func CompileWith(raw []byte, url string, also map[string][]byte) (*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	at, _, _ := strings.Cut(url, "#")
	all := maps.Clone(also)
	if all == nil {
		all = map[string][]byte{}
	}
	all[at] = raw
	for u, r := range all {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(r))
		if err != nil {
			return nil, err
		}
		if err := c.AddResource(u, doc); err != nil {
			return nil, err
		}
	}
	return c.Compile(url)
}
