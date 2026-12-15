package screen

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

func (r *renderer) blocks(prefix string, bs []manifest.Block) []string {
	ids := make([]string, 0, len(bs))
	before := false
	defer r.tagged(bs)()
	for i, b := range bs {
		id := blockID(prefix, i)
		holds, err := r.holds(id, b)
		if !holds {
			continue
		}
		ids = append(ids, id)
		r.block(id, b)
		if _, ok := r.data[id]; ok && err != nil {
			r.data[id] = r.broken(fmt.Errorf("when: %w", err))
		}
		// A block with nothing in it that is not the first of its place stands out of sight: an empty one is of no
		// use but to say why a screen is empty.
		if b.Type != "dialog" && b.Type != "filter" {
			if d, ok := r.data[id]; ok && before && d.State() == protocol.StateEmpty && len(b.Head) == 0 && len(b.Filter)+len(b.Search) == 0 && !b.Collapsed {
				d.Quiet()
			}
			before = true
		}
	}
	return ids
}

// tabHolds reports whether a tab is on the screen by its when, read over the params and the screen's project; a
// when that fails shows the tab.
func (r *renderer) tabHolds(t manifest.Tab) bool {
	if t.When == "" {
		return true
	}
	ok, err := manifest.Where(t.When, r.withParam(map[string]any{"project": r.project()}))
	return ok || err != nil
}

// project is the screen's project as a when reads it; models says it calls a model, as Deki always does.
func (r *renderer) project() map[string]any {
	builtin := r.req.Project.Builtin == 1
	return map[string]any{"name": r.req.Project.Name, "builtin": builtin, "models": builtin || callsModels(r.req.Manifest)}
}

// callsModels says a manifest has a command an agent or a model does, or a script calling a model by its @role.
func callsModels(m *manifest.Manifest) bool {
	if m == nil {
		return false
	}
	return slices.ContainsFunc(m.Commands, func(c manifest.Command) bool { return c.Executor.Type == "agent" || c.Executor.Type == "model" }) ||
		slices.ContainsFunc(m.Called(), func(u string) bool { return strings.HasPrefix(u, "@") })
}

// holds reports whether the block is on the screen by its when; a when that fails shows the block with its error.
// A read of some blocks after an event reads no source for it: one whose when it may change draws the screen whole.
func (r *renderer) holds(id string, b manifest.Block) (bool, error) {
	// A block of a tab not shown that shows by a when waits for its tab, which draws the screen again.
	if b.When != "" && len(r.dialogs) == 0 && r.closed(id) {
		return false, nil
	}
	if b.When == "" || len(r.req.Topics) > 0 && b.Source != nil || r.req.Block != "" || r.closed(id) {
		return true, nil
	}
	env := map[string]any{}
	if r.record == nil {
		env["project"] = r.project()
	}
	maps.Copy(env, r.record)
	if b.Source != nil && b.Source.From != manifest.LogSource {
		items, _, _, err := r.rows(id, b, nil)
		if err != nil {
			// The block reads its source again from what rows kept and shows the error as its own.
			return true, nil
		}
		env["rows"] = items
	}
	ok, err := manifest.Where(b.When, r.withParam(env))
	return ok || err != nil, err
}

// maxPages is the most pages of its limit a block shows.
const maxPages = 100

// rows are the items of a block's source with the filters the owner picked, read once per screen without picks,
// and how many its limit left out.
func (r *renderer) rows(id string, b manifest.Block, picked map[string]string) ([]map[string]any, []protocol.Filter, int, error) {
	src := *b.Source
	if src.Limit == 0 && b.Paged() {
		src.Limit = manifest.Page
	}
	if n := min(r.req.Pages[id], maxPages); n > 1 && src.Limit > 0 {
		src.Limit *= n
	}
	if len(picked) > 0 {
		items, filters, more, err := r.filtered(src, b.Filter, b.Search, picked)
		r.labeled(b, filters)
		return items, filters, more, err
	}
	if got, ok := r.read[id]; ok {
		return got.items, got.filters, got.more, got.err
	}
	items, filters, more, err := r.filtered(src, b.Filter, b.Search, nil)
	r.labeled(b, filters)
	r.read[id] = readOf{items, filters, more, err}
	return items, filters, more, err
}

// labeled gives a filter without a label of its own the label of the column of its field, else its field's name.
func (r *renderer) labeled(b manifest.Block, filters []protocol.Filter) {
	for i := range filters {
		fl := &filters[i]
		if fl.Label != "" {
			continue
		}
		f := fl.Field
		label := strings.ToUpper(f[:min(1, len(f))]) + strings.ReplaceAll(f[min(1, len(f)):], "_", " ")
		for _, c := range b.Columns {
			if strings.TrimSpace(c.Bind) == f || manifest.OneField(c.Bind) == f {
				label = c.Label
				break
			}
		}
		fl.Label = r.tr(label)
	}
}

type readOf struct {
	items   []map[string]any
	filters []protocol.Filter
	more    int
	err     error
}

func (r *renderer) block(id string, b manifest.Block) {
	keys := make([]string, len(b.Tabs))
	for j, t := range b.Tabs {
		if r.tabHolds(t) {
			keys[j] = t.Title
		}
	}
	// The blocks of a tab translate themselves, so the keys of the tabs inside keep the manifest's titles.
	raw := b.Tabs
	b = r.translated(b)
	switch b.Type {
	case "columns":
		n := r.node(id, "columns", b.Title, b.Description)
		r.inRow++
		n.Children = r.blocks(inside(id), b.Blocks)
		r.inRow--
		r.spanned(id, b, n)
		return
	case "dialog":
		n := r.node(id, "dialog", b.Title, "")
		n.Props["name"] = b.Name
		if b.Primary {
			n.Props["primary"] = true
		}
		if b.Compact {
			n.Props["compact"] = true
		}
		if b.Button != nil && !*b.Button {
			n.Props["button"] = false
		}
		if b.Icon != "" {
			n.Props["icon"] = b.Icon
		}
		row := r.inRow
		r.dialogs, r.inRow = append(r.dialogs, b.Name), 0
		r.grid(n, r.blocks(inside(id), b.Blocks))
		r.dialogs, r.inRow = r.dialogs[:len(r.dialogs)-1], row
		return
	case "tabs":
		n := r.node(id, "tabs", b.Title, b.Description)
		// A tab not on this project's screen has no key; the first that has one shows without a pick.
		shown := slices.IndexFunc(keys, func(k string) bool { return k != "" })
		if want := []string{r.req.Tab, r.req.Sub}[min(r.tabs, 1)]; want != "" && slices.Contains(keys, want) {
			shown = slices.Index(keys, want)
		}
		r.tabs++
		defer func() { r.tabs-- }()
		for j, t := range b.Tabs {
			if keys[j] == "" {
				continue
			}
			tid := TabID(id, j)
			n.Children = append(n.Children, tid)
			panel := r.node(tid, "screen", t.Title, "")
			panel.Props["key"] = keys[j]
			if t.Icon != "" {
				panel.Props["icon"] = t.Icon
			}
			if t.Count != "" {
				panel.Props["count"] = t.Count
			}
			row, hidden := r.inRow, r.hidden
			r.inRow = 0
			if j != shown {
				r.hidden++
			}
			r.grid(panel, r.blocks(inside(tid), raw[j].Blocks))
			r.inRow, r.hidden = row, hidden
		}
		r.spanned(id, b, n)
		return
	}
	n := r.node(id, b.Type, b.Title, b.Description)
	maps.Copy(n.Props, static(b))
	n.Props["span"] = span(b)
	k := kindOf(b.Type)
	if k.props != nil {
		k.props(b, n.Props)
	}
	if len(r.req.Topics) > 0 && (!slices.ContainsFunc(r.req.Topics, func(t string) bool { return follows(r.req.Deck, b, r.deck(), t) }) || !r.reads(b, r.req.Changed)) ||
		!r.wanted(id) || r.folded(id, b) {
		return
	}
	value, err := r.resolve(id, b)
	name := fmt.Sprintf("%s block %q", b.Type, cmp.Or(b.Title, id))
	if errors.Is(err, OwnerOnly) {
		r.data[id] = protocol.Empty(r.tr(OwnerOnly.Error()))
		return
	}
	if err != nil {
		r.data[id] = r.broken(err)
		r.errs = append(r.errs, name+": "+err.Error())
		return
	}
	r.good = append(r.good, name)
	r.data[id] = value
}

// spanned gives a container its span: inside columns its weight there, on a screen the screen's to say.
func (r *renderer) spanned(id string, b manifest.Block, n *protocol.Node) {
	switch {
	case b.Span.N > 0 && r.inRow > 0:
		n.Props["weight"] = b.Span.N
	case b.Span.N > 0:
		r.spans[id] = b.Span.N
	}
}

// grid gives a screen, a tab or the window of a dialog its blocks, its dialogs and the spans of its standard blocks.
func (r *renderer) grid(n *protocol.Node, ids []string) {
	var dialogs []string
	n.Children, dialogs = r.split(ids)
	n.Props["dialogs"] = dialogs
	spans := map[string]any{}
	for _, id := range ids {
		if sp, ok := r.spans[id]; ok {
			spans[id] = sp
		}
	}
	if len(spans) > 0 {
		n.Props["spans"] = spans
	}
}

// split puts the dialogs and menus of a screen apart from its blocks: their buttons stand beside its title.
func (r *renderer) split(ids []string) (blocks, dialogs []string) {
	blocks, dialogs = []string{}, []string{}
	for _, id := range ids {
		if n := r.nodes[id]; n != nil && n.Kind == "dialog" {
			dialogs = append(dialogs, id)
		} else {
			blocks = append(blocks, id)
		}
	}
	return blocks, dialogs
}

// closed says whether the block of id is inside a dialog that is not open or, but for a read of its own block, in a
// tab not shown; an open dialog is read in any tab.
func (r *renderer) closed(id string) bool {
	switch {
	case r.every:
		return false
	case len(r.dialogs) > 0:
		return r.dialogs[len(r.dialogs)-1] != r.req.Dialog
	}
	return r.hidden > 0 && !r.within(id)
}

// within says whether the read is of one block and id is that block or inside it.
func (r *renderer) within(id string) bool {
	return r.req.Block != "" && (id == r.req.Block || strings.HasPrefix(id, inside(r.req.Block)))
}

// wanted says whether the data of the block of id is read now: it is in no closed dialog or hidden tab and, when the
// read is of one block, it is that block or inside it.
func (r *renderer) wanted(id string) bool {
	if r.closed(id) {
		r.skipped = true
		return false
	}
	return r.req.Block == "" || r.within(id)
}

// folded says a block is collapsed and not opened, so its data waits for a read of it or of a block inside it; a read
// of a block around it, such as a tab shown, leaves it folded.
func (r *renderer) folded(id string, b manifest.Block) bool {
	return b.Collapsed && !r.every && !r.req.Open[id] && r.req.Block != id && !strings.HasPrefix(r.req.Block, inside(id))
}

// whenUnder says whether a block of id or inside it shows by a when, which may change what the screen holds.
func whenUnder(s *manifest.Screen, id string) bool {
	for bid, b := range Walk(s) {
		if b.When != "" && (bid == id || strings.HasPrefix(bid, inside(id))) {
			return true
		}
	}
	return false
}
