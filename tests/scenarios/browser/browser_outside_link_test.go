package browser

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// opensRecorded has the page keep each window.open it makes, in window.opened, and still open it.
const opensRecorded = `(() => { window.opened = []; const o = window.open;
  window.open = (...a) => { window.opened.push(a.join(' ')); return o.apply(window, a); }; return '' })()`

// TestRealBrowserAWidgetRowOpensItsSiteInANewTab: a widget's row says the host of its site after its meta, a LAN one too;
// a press opens it in a new tab, calls nothing of deck; on a phone a button and a table row say their host. spec: SCR-043
func TestRealBrowserAWidgetRowOpensItsSiteInANewTab(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("sites", harness.Manifest(`{"collections": [{"name": "sites", "description": "A site.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "url": {"type": "string"}, "note": {"type": "string"}}, "required": ["name"]}}],
  "screens": [{"name": "main", "title": "Sites", "blocks": [
      {"type": "table", "title": "All", "source": {"collection": "sites"}, "columns": [{"label": "Name", "bind": "name"}],
        "actions": [{"label": "Visit", "url": "=url", "primary": true}]},
      {"type": "actions", "actions": [{"label": "Docs", "url": "https://example.com/docs"}]}]}],
  "widget": {"name": "card", "sizes": ["2x2"], "blocks": [
      {"type": "list", "title": "Sites", "source": {"collection": "sites"}, "item": {"title": "name", "meta": "note"},
        "actions": [{"label": "Visit", "url": "=url", "primary": true}]}]}}`))
	e.Must("deck.record_upsert", map[string]any{"project": "sites", "collection": "sites",
		"records": harness.Jsonl(map[string]any{"name": "Mail", "url": "https://mail.example/inbox", "note": "work"},
			map[string]any{"name": "Photos", "url": "http://192.168.1.10:2283/"})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1100})
	b.Open(e, "")
	b.until("the cards", `document.querySelector('[data-cols]')`)
	place(b, colsOf(b), harness.DeskCard{ID: "sites", X: 0, Y: 0, W: 2, H: 2})
	b.open(b.base + "/?reload=sites")
	row := `document.querySelector('[data-cell="sites"] [data-widget-view] [data-opens]')`
	b.until("the widget's row of the site", row+` && `+row+`.innerText.includes('Mail')`)
	if n := b.eval(`document.querySelectorAll('[data-cell="sites"] [data-widget-view] button').length + ''`); n != "0" {
		t.Fatalf("the row itself opens its site, with no button of its own: %s buttons", n)
	}
	rows := `[...document.querySelectorAll('[data-cell="sites"] [data-widget-view] [data-opens]')]`
	b.until("both rows", rows+`.length === 2`)
	if got := b.eval(rows + `.map((r) => r.title + ' ' + r.innerText.replace(/\s+/g, ' ')).join('; ')`); !strings.Contains(got, "mail.example Mail work · mail.example") ||
		!strings.Contains(got, "192.168.1.10:2283 Photos 192.168.1.10:2283") {
		t.Fatalf("a row says the host its press leads to after its meta, of the owner's network too: %s", got)
	}
	before := b.eval(`location.href`)
	b.eval(opensRecorded)
	// A press of a button sends its key; a read the page makes by itself sends none.
	b.eval(`(() => { window.calls = 0; const f = window.fetch;
  window.fetch = (u, o) => { if (o?.headers?.['Deck-Key']) window.calls++; return f(u, o); }; return '' })()`)
	b.eval(`(() => { ` + row + `.click(); return '' })()`)
	b.until("the site opened", `window.opened.length === 1`)
	if got := b.eval(`window.opened[0]`); got != "https://mail.example/inbox _blank noopener,noreferrer" {
		t.Fatalf("the row opens its site in a new tab with no reference to deck's page: %q", got)
	}
	tabs := b.call("browser_tabs", map[string]any{"action": "list"})
	if strings.Count(tabs, "- ") < 2 || !strings.Contains(tabs, "mail.example") {
		t.Fatalf("a new tab of the site: %s", tabs)
	}
	b.call("browser_tabs", map[string]any{"action": "select", "index": 0})
	if got := b.eval(`location.href`); got != before {
		t.Fatalf("deck's page stays where it was: %s, was %s", got, before)
	}
	if got := b.eval(`window.calls + ''`); got != "0" {
		t.Fatalf("the press calls nothing of deck: %s calls", got)
	}

	// On a phone, with no hover, a button and a row of a table say their host in their text.
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.open(b.base + "/#/p/sites/main")
	button := `[...document.querySelectorAll('button')].find((x) => x.innerText.includes('Docs'))`
	b.until("the button of the docs", button)
	if got := b.eval(button + `.innerText.replace(/\s+/g, ' ')`); !strings.Contains(got, "example.com") {
		t.Fatalf("a button says the host it leads to on a phone: %q", got)
	}
	trs := `[...document.querySelectorAll('tbody tr')].map((r) => r.innerText.replace(/\s+/g, ' ')).join('; ')`
	b.until("the rows of the table", `document.querySelectorAll('tbody tr').length === 2`)
	if got := b.eval(trs); !strings.Contains(got, "Mail mail.example") || !strings.Contains(got, "Photos 192.168.1.10:2283") {
		t.Fatalf("a row of a table says the host it leads to on a phone: %s", got)
	}
}
