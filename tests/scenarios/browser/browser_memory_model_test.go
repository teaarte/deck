package browser

import (
	"fmt"
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserPickingAModelOnMemoryStaysOnMemory: an option of a node's model picker, drawn in a portal, saves
// the model and keeps the owner on Memory; a click on the node's line still opens its runs. spec: MST-022, DMST-019
func TestRealBrowserPickingAModelOnMemoryStaysOnMemory(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	type work struct {
		Project, Command string
		Models           []string
	}
	first := func() string {
		var models struct{ Work []work }
		e.Must("deck.models_list", nil, &models)
		if i := slices.IndexFunc(models.Work, func(w work) bool { return w.Project == "master" && w.Command == "sleep" }); i >= 0 && len(models.Work[i].Models) > 0 {
			return models.Work[i].Models[0]
		}
		return ""
	}
	before := first()

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/settings?tab=Memory")
	const node = `[data-node="sleep"]`
	b.until("sleep's model button", `document.querySelector('`+node+` [data-verb="model"]')`)
	b.eval(`(document.querySelector('` + node + ` [data-verb="model"]').click(), '')`)
	b.until("the model picker", `document.querySelector('`+node+` [data-options]')`)
	b.eval(`(document.querySelector('` + node + ` [data-options]').click(), '')`)
	other := fmt.Sprintf(`(() => { const id = document.querySelector('%s [data-options]').getAttribute('aria-controls'); const box = id && document.getElementById(id);
		return [...(box || document).querySelectorAll('[role=option]')].find((o) => o.getAttribute('value') && o.getAttribute('value') !== %q) })()`, node, before)
	b.until("another model to pick", other)
	pick := b.eval(fmt.Sprintf(`(() => { const o = %s; o.click(); return o.getAttribute('value') })()`, other))
	e.Until("the model picked on the node saved", func() bool { return first() == pick })
	b.until("the owner still on Memory", `document.querySelector('`+node+`') && location.hash.startsWith('#/deck/settings') && location.hash.includes('tab=Memory')`)
	if h := b.eval(`location.hash`); h != "#/deck/settings?tab=Memory" {
		t.Fatalf("picking a model keeps the owner on Memory: %s", h)
	}

	b.eval(`(document.querySelector('` + node + ` [data-item]').click(), '')`)
	b.until("the line opens its runs", `location.hash.startsWith('#/deck/schedule')`)
}
