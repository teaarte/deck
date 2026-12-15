package screen

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

// filter is a pick of a param of the screen in the form of a filter of a block: the values of its field in its
// source, or its options, in the owner's words, and the param now.
func (r *renderer) filter(b manifest.Block) (protocol.Data, error) {
	options, known, names := b.Options, func(string) bool { return true }, map[string]string{}
	if b.Source != nil {
		src := *b.Source
		src.Limit = 0
		items, err := r.items(src, nil)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, it := range items {
			for _, v := range values(it[b.Field]) {
				seen[v] = true
				if l := text(it[b.Label]); b.Label != "" && l != "" {
					names[v] = l
				}
			}
		}
		options, known = slices.Sorted(maps.Keys(seen)), r.worded(&src, b.Field, []string{b.Field})
	}
	value := text(r.params[b.Param])
	if value != "" && !slices.Contains(options, value) {
		options = append(slices.Clone(options), value)
	}
	fl := protocol.Filter{Field: b.Param, Label: b.Title, Value: value, Options: append([]string{}, options...)}
	labels, named := make([]string, len(options)), false
	for i, o := range options {
		labels[i] = cmp.Or(names[o], fmt.Sprint(r.word(known, o)))
		named = named || labels[i] != o
	}
	if named {
		fl.Labels = labels
	}
	if r.tags[cmp.Or(b.Field, b.Param)] {
		fl.Format = "tag"
	}
	return protocol.Ready().Filters([]protocol.Filter{fl}), nil
}

// tagged sets the fields the blocks of a place show as tags, which its filters, first among them, show alike; the
// returned func puts back those of the place around.
func (r *renderer) tagged(bs []manifest.Block) func() {
	was := r.tags
	r.tags = map[string]bool{}
	for _, b := range bs {
		for _, c := range append(slices.Clone(b.Columns), b.Fields...) {
			if f := manifest.OneField(c.Bind); c.Format == "tag" && f != "" {
				r.tags[f] = true
			}
		}
	}
	return func() { r.tags = was }
}
