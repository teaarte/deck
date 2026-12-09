package browser

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// shownMaster answers in the chat with one block of the catalog for each ask, and says what the owner answered.
func shownMaster(ctx context.Context, c *harness.Call) provider.Result {
	p := c.Req.Prompt
	show := func(block, text string) provider.Result {
		if out, bad := c.Tool(ctx, "chat_block_show", map[string]any{"block": block}); bad {
			return provider.Result{Text: "refused: " + out}
		}
		return provider.Result{Text: text}
	}
	switch {
	case strings.Contains(p, "Price, $: "):
		return provider.Result{Text: "Offered it."}
	case strings.Contains(p, "pick a price"):
		return show(`{"type": "form", "title": "Offer", "submit": "Send", "values": {"price": 100},
  "input": {"type": "object", "required": ["price"], "properties": {
    "price": {"type": "integer", "title": "Price, $", "minimum": 0, "maximum": 1000, "multipleOf": 10, "examples": [100, 200, 500, 1000]},
    "rush": {"type": "boolean", "title": "Rush"}}}}`, "How much do you offer?")
	case strings.Contains(p, "which way"):
		return show(`{"type": "choice", "options": [{"label": "Train", "description": "slow"}, {"label": "Plane"}, {"label": "Stay"}]}`, "How do we go?")
	case strings.Contains(p, "compare"):
		return show(`{"type": "table", "title": "Models", "columns": [{"label": "Model"}, {"label": "Fails"}, {"label": "Price", "format": "money", "currency": "USD"}],
  "rows": [["qwen3", 3, 0], ["laguna", 11, 0], ["gpt-oss", 0, 0.18]]}`, "Here is the week.")
	case strings.Contains(p, "show twin "):
		for title, block := range shownTwins {
			if strings.Contains(p, "show twin "+title+".") {
				return show(block, "Shown.")
			}
		}
	case strings.Contains(p, "trend"):
		return show(`{"type": "chart", "title": "Replies", "kind": "bar", "x": ["Mon", "Tue", "Wed"], "series": [{"label": "qwen3", "values": [4, 7, 5]}]}`, "Up midweek.")
	}
	return provider.Result{Text: "ok"}
}

// shownTwins are blocks the master shows, each the twin of a block of the screens of shownRows over its rows.
var shownTwins = map[string]string{
	"T":     `{"type": "table", "title": "T", "columns": [{"label": "Name"}, {"label": "Price", "format": "number"}], "rows": [["a", 1], ["b", 2.5], ["c", 3]]}`,
	"C":     `{"type": "chart", "title": "C", "kind": "bar", "x": ["a", "b", "c"], "series": [{"label": "Price", "values": [1, 2.5, 3]}]}`,
	"K":     `{"type": "card", "title": "K", "fields": [{"label": "Name", "value": "a"}, {"label": "Price", "value": 1, "format": "number"}]}`,
	"Offer": `{"type": "form", "title": "Offer", "submit": "Send", "values": {"price": 100}, "input": {"type": "object", "required": ["price"], "properties": {"price": {"type": "integer", "title": "Price", "minimum": 0, "maximum": 1000}, "rush": {"type": "boolean", "title": "Rush", "default": false}}}}`,
}

// shownRows is a module whose screens draw a table, a chart, a form and a card of a record.
const shownRows = `{"collections": [{"name": "items", "description": "Items", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "price": {"type": "number"}}, "required": ["name"]}}],
  "commands": [{"name": "offer", "title": "Offer", "description": "Offers a price.", "result": {"type": "object"},
    "input": {"type": "object", "required": ["price"], "properties": {"price": {"type": "integer", "title": "Price", "minimum": 0, "maximum": 1000}, "rush": {"type": "boolean", "title": "Rush", "default": false}}},
    "executor": {"type": "agent", "prompt": "Offer."}}],
  "screens": [{"name": "main", "title": "Rows", "blocks": [
    {"type": "table", "title": "T", "source": {"collection": "items", "sort": "name"}, "columns": [{"label": "Name", "bind": "name"}, {"label": "Price", "bind": "price", "format": "number"}]},
    {"type": "chart", "title": "C", "kind": "bar", "source": {"collection": "items", "sort": "name"}, "x": "name", "series": [{"label": "Price", "y": "price"}]},
    {"type": "form", "title": "Offer", "command": "offer", "values": {"price": "100", "rush": "false"}}]},
    {"name": "item", "title": "Item", "record": "items", "blocks": [
      {"type": "card", "title": "K", "fields": [{"label": "Name", "bind": "name"}, {"label": "Price", "bind": "price", "format": "number"}]}]}]}`

// cells are what the owner reads of a block of a kind drawn in el: the cells of a table, the labels under a chart, the
// fields of a form, the lines of a card but its title.
func cells(el, kind string) string {
	return `((el, kind) => !el ? null : kind === 'table' ? [...el.querySelectorAll('tbody td')].map((x) => x.innerText.trim())
		: kind === 'chart' ? [...el.querySelectorAll('.recharts-xAxis-tick-labels .recharts-cartesian-axis-tick-value')].map((x) => x.textContent.trim())
		: kind === 'form' ? [...el.querySelectorAll('[data-field]')].map((x) => x.dataset.field + ': ' + x.innerText.trim())
		: el.innerText.split('\n').map((l) => l.trim()).filter((l) => l && l !== 'K'))(` + el + `, '` + kind + `')`
}

// TestRealBrowserMasterShowsBlocks: a reply shows a sliding form, options (answered in the chat or on Today), a table
// and a chart, on a phone too; a table, a chart, a card and a form it shows have the cells of the same screen block.
func TestRealBrowserMasterShowsBlocks(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(shownMaster))
	b := Open(t)
	say := func(text string) {
		b.type_(`document.querySelector('[data-chat-input]')`, text)
		b.eval(`(document.querySelector('[data-chat-send]').click(), '')`)
	}
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1400, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		b.Open(e, "#/deck/cockpit")
		if size.name == "desktop" {
			b.until("the chat toggle", `document.querySelector('[data-chat-toggle]')`)
			b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
		}
		b.until(size.name+": the chat", `document.querySelector('[data-chat-input]')`)
		b.eval(`(document.querySelector('[data-new-topic]').click(), '')`)
		b.until(size.name+": a new topic", `!document.querySelector('[data-message]')`)
		say("pick a price")
		b.until(size.name+": the form under the text of one message, its price a slider", `(() => {
			const m = [...document.querySelectorAll('[data-message="master"]')].find((x) => x.querySelector('[data-shown="form"]'));
			return m && m.innerText.includes('How much do you offer?') && m.querySelector('[data-field="price"] [data-range-slider]')
				&& m.querySelector('[data-range-value]').value === '100' })()`)
		b.until(size.name+": nothing goes past the edge", `document.documentElement.scrollWidth <= window.innerWidth + 1`)
		if size.name == "desktop" {
			b.gear()
			b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="today"]').click(), '')`)
			b.until("the form's row on Today", decisionRows+`.length === 1`)
			b.eval(`(` + decisionRows + `[0].click(), '')`)
			b.until("the same form waits on Today, in the words of the reply, its price a slider", decisionCard+`?.querySelector('[data-question-form]')?.innerText.includes('How much do you offer?') &&
				`+decisionCard+`.querySelector('[data-field="price"] [data-range-slider]')`)
			b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
			b.until("Today folded", `!`+todayPanel)
		}
		b.shot("shown-form-" + size.name)
		b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
  await page.locator('[data-shown="form"] [data-field="price"] .mantine-Slider-thumb').focus();
  for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowRight');
}`})
		b.until(size.name+": the price moved", `document.querySelector('[data-shown="form"] [data-range-value]').value === '130'`)
		b.press(`[data-shown="form"] [data-submit]`)
		b.until(size.name+": the answer as the owner's message, the form folded, the master acting on it", `(() => {
			const owner = [...document.querySelectorAll('[data-message="owner"]')].pop();
			return owner?.innerText.includes('Price, $: 130') && document.querySelector('[data-shown="form"][data-answered] [data-shown-fold]')
				&& [...document.querySelectorAll('[data-message="master"]')].pop().innerText.includes('Offered it.') })()`)
		b.eval(`(document.querySelector('[data-shown-fold]').click(), '')`)
		b.until(size.name+": the folded form opens as it was sent, with no button", `(() => { const f = document.querySelector('[data-shown="form"][data-answered]');
			return f.querySelector('[data-range-value]')?.value === '130' && !f.querySelector('[data-submit]') })()`)
		b.shot("shown-answered-" + size.name)

		say("which way")
		b.until(size.name+": the options as buttons", `document.querySelectorAll('[data-shown="choice"]:not([data-answered]) button').length === 3`)
		if size.name == "desktop" {
			// Answered on Today, the question the chat shows is answered too.
			b.gear()
			b.eval(`(document.querySelector('[data-gear-menu] [data-gear-item="today"]').click(), '')`)
			b.until("the options' row on Today", decisionRows+`.length === 1`)
			b.eval(`(` + decisionRows + `[0].click(), '')`)
			item := decisionCard
			b.until("the options wait on Today too", item+`?.innerText.includes('How do we go?') && `+item+`.querySelector('[data-question-at] [data-option="Plane"]')`)
			b.eval(`(` + item + `.querySelector('[data-option="Plane"]').click(), '')`)
			b.eval(`([...` + item + `.querySelectorAll('[data-question-at] button')].filter((x) => !x.disabled && x.innerText.trim() !== '').pop().click(), '')`)
		} else {
			b.eval(`([...document.querySelectorAll('[data-shown="choice"]:not([data-answered]) button')].find((x) => x.innerText.includes('Plane')).click(), '')`)
		}
		b.until(size.name+": the option picked stands out", `[...document.querySelectorAll('[data-shown="choice"][data-answered] [data-picked]')].pop()?.innerText.includes('Plane')
			&& [...document.querySelectorAll('[data-message="owner"]')].pop().innerText.includes('Plane')`)
		if size.name == "desktop" {
			b.until("nothing waits on Today", `!`+decisionCard+` && `+decisionRows+`.length === 0`)
			b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)
			b.until("Today folded", `!`+todayPanel)
		}

		say("compare")
		b.until(size.name+": the table of rows", `document.querySelector('[data-shown="table"]')?.innerText.includes('laguna')`)
		say("trend")
		b.until(size.name+": the chart", `document.querySelector('[data-shown="chart"] svg')`)
		b.until(size.name+": nothing goes past the edge at the end", `document.documentElement.scrollWidth <= window.innerWidth + 1`)
		b.shot("shown-table-chart-" + size.name)
	}

	twinsAreDrawnAsOnAScreen(t, e, b, say)
}

// twinsAreDrawnAsOnAScreen reads the cells of the blocks of shownRows on its screens, then has the master show their
// twins in a new topic, and waits for each twin to be drawn with the same cells.
func twinsAreDrawnAsOnAScreen(t *testing.T, e *harness.Env, b *playwright, say func(string)) {
	t.Helper()
	e.Project("rows", harness.Manifest(shownRows))
	e.Must("deck.record_upsert", map[string]any{"project": "rows", "collection": "items",
		"records": harness.Jsonl(map[string]any{"name": "a", "price": 1}, map[string]any{"name": "b", "price": 2.5}, map[string]any{"name": "c", "price": 3})}, nil)
	var recs []harness.RecordRow
	e.Must("deck.records_list", map[string]any{"project": "rows", "collection": "items"}, &recs)
	first := int64(0)
	for _, r := range recs {
		if r.Data["name"] == "a" {
			first = r.ID
		}
	}
	view := `document.querySelector('[data-screen-view]:not([aria-busy])')`
	screen := map[string]string{}
	b.Open(e, "#/p/rows/main")
	b.until("the module's table, chart and form", cells(view, "table")+`?.length >= 6 && `+cells(view, "chart")+`?.length === 3 && `+cells(view, "form")+`?.length === 2`)
	for _, kind := range []string{"table", "chart", "form"} {
		screen[kind] = b.eval(`JSON.stringify(` + cells(view, kind) + `)`)
	}
	b.Open(e, fmt.Sprintf("#/p/rows/item/%d", first))
	card := `document.querySelector('[data-screen-view]:not([aria-busy]) [data-block]')`
	b.until("the module's card of a", cells(card, "card")+`?.includes('Price')`)
	screen["card"] = b.eval(`JSON.stringify(` + cells(card, "card") + `)`)

	b.Open(e, "#/deck/cockpit")
	if b.eval(`String(!document.querySelector('[data-chat-input]'))`) == "true" {
		b.until("the chat toggle", `document.querySelector('[data-chat-toggle]')`)
		b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	}
	b.until("the chat", `document.querySelector('[data-chat-input]')`)
	b.eval(`(document.querySelector('[data-new-topic]').click(), '')`)
	b.until("a new topic for the twins", `!document.querySelector('[data-message]')`)
	for _, twin := range []struct{ title, kind string }{{"T", "table"}, {"C", "chart"}, {"K", "card"}, {"Offer", "form"}} {
		say("show twin " + twin.title + ".")
		b.until("the "+twin.kind+" the master shows with the cells of the screen's "+screen[twin.kind],
			`JSON.stringify(`+cells(`document.querySelector('[data-shown="`+twin.kind+`"]')`, twin.kind)+`) === `+fmt.Sprintf("%q", screen[twin.kind]))
	}
	b.shot("shown-twins")
}
