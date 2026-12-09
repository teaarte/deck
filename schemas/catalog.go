package schemas

import "encoding/json"

// CatalogParts are the parts of Catalog deck's Go reads; each read is a copy of its own.
type CatalogParts struct {
	FinalStates []string                   `json:"final_states"`
	Topics      []string                   `json:"topics"`
	Components  map[string]Component       `json:"components"`
	Blocks      map[string]Component       `json:"blocks"`
	Defs        map[string]json.RawMessage `json:"$defs"`
}

// Component is a component or a container block of the catalog: its block form and the properties of its node.
type Component struct {
	Description string              `json:"description"`
	DeckOnly    bool                `json:"deck_only"`
	Block       map[string]any      `json:"block"`
	Properties  map[string]Property `json:"properties"`
}

// Property is a property of a component's node.
type Property struct {
	Default any `json:"default"`
}

// ReadCatalog reads Catalog; it panics on a catalog that is no JSON, which embeds with the binary.
func ReadCatalog() CatalogParts {
	var c CatalogParts
	if err := json.Unmarshal(Catalog, &c); err != nil {
		panic("schemas: catalog.json: " + err.Error())
	}
	return c
}

// Def is the part of the catalog's $defs of name read into v; it panics when there is none.
func (c CatalogParts) Def(name string, v any) {
	if err := json.Unmarshal(c.Defs[name], v); err != nil {
		panic("schemas: catalog.json $defs/" + name + ": " + err.Error())
	}
}
