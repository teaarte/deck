package screen

import (
	"bytes"
	"encoding/json"

	"deck2/internal/manifest"
)

// tr is a text of the screen in the owner's language, or itself without a translation, with the owner's name of Deki.
func (r *renderer) tr(s string) string {
	t := manifest.Tr(r.req.Words, s)
	if r.req.Named != nil {
		t = r.req.Named(r.req.Words, t)
	}
	return t
}

// translated is a block with its texts in the owner's language.
func (r *renderer) translated(b manifest.Block) manifest.Block {
	if len(r.req.Words) == 0 && r.req.Named == nil {
		return b
	}
	raw, _ := json.Marshal(b)
	// In English only a text naming Deki may change.
	if len(r.req.Words) == 0 && !bytes.Contains(raw, []byte("Deki")) {
		return b
	}
	var v any
	_ = json.Unmarshal(raw, &v)
	raw, _ = json.Marshal(manifest.Translate(v, r.tr))
	var out manifest.Block
	if json.Unmarshal(raw, &out) != nil {
		return b
	}
	return out
}
