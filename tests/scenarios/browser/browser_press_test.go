package browser

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// TestRealBrowserPressAnswersItsAsk: the call the run of Apply waits for comes up over the screen, yes applies it:
// DECK_REAL_BROWSER=1 go test ./tests/scenarios/browser -run TestRealBrowserPressAnswersItsAsk -v.
func TestRealBrowserPressAnswersItsAsk(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "gemma", "kind": "text", "call_usd": 0.02}, nil)
	e.Project("films", harness.PlainManifest)
	form, _ := json.Marshal(map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	params, _ := json.Marshal(map[string]string{"method": "deck.assignment_set", "form": string(form)})
	e.Project("picker", harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Proposals", "blocks": [
    {"type": "actions", "title": "Proposal", "actions": [{"label": "Apply", "command": "main", "params": `+string(params)+`}]}]}], "menu": ["main"]`))
	e.SaveScript("picker", "scripts/main.py", harness.PressScript)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)

	b := Open(t)
	for _, size := range []struct {
		name          string
		width, height int
	}{{"desktop", 1400, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.width, "height": size.height})
		b.Open(e, "#/deck/cockpit")
		b.until("the cockpit", `document.querySelector('[data-today-date]')`)
		b.open(b.base + "/?size=" + size.name + "#/p/picker/main")
		b.until("the Apply button", `[...document.querySelectorAll('button')].some((x) => x.innerText === 'Apply')`)
		b.eval(`([...document.querySelectorAll('button')].find((x) => x.innerText === 'Apply').click(), '')`)
		// spec: SCR-041
		ask := `document.querySelector('[data-island] [data-ask]')`
		b.until("the island grows by itself into the call of the run", `'grown' in `+islandEl+`.dataset && `+ask+`?.querySelector('[data-verb="allow"]') && `+islandStill)
		b.press(`[data-island] [data-ask] [data-details]`)
		b.until("what changes and the call whole under its details", ask+`?.innerText.includes('text of films:') && `+ask+`.innerText.includes('→ openrouter/qwen') && `+ask+`.innerText.includes('"role": "text"')`)
		b.until("one card of the ask, none at the screen's foot", `(() => { const id = `+ask+`.dataset.ask;
			return document.querySelectorAll('[data-ask="' + id + '"]').length === 1 && !document.querySelector('[data-press-ask], [data-toast]') })()`)
		b.shot("press-ask-" + size.name)
		b.press(`[data-island] [data-ask] [data-verb="allow"]`)
		b.until("the island folds after yes", `!('grown' in `+islandEl+`.dataset) && !document.querySelector('[data-island] [data-ask]')`)
		if got := e.Assigned("films", "text"); !slices.Equal(got, []string{"openrouter/qwen"}) {
			t.Fatalf("yes at the button applies the call on a %s: %v", size.name, got)
		}
		var left []struct{ Kind string }
		e.Must("deck.asks_list", nil, &left)
		if len(left) != 0 {
			t.Fatalf("nothing waits in the cockpit on a %s: %+v", size.name, left)
		}
		e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/gemma"}}, nil)
	}
}

// slowApplyScript is applyScript that takes a moment first, as a real apply reads deck before it calls.
const slowApplyScript = "import time\ntime.sleep(1.5)\n" + harness.ApplyScript

// TestRealBrowserTenQuickPressesEachGetAnAnswer: ten quick presses of Apply each go busy at once and make their call
// with nothing to answer; a busy button is blocked, a press again sends no second call: DECK_REAL_BROWSER=1.
func TestRealBrowserTenQuickPressesEachGetAnAnswer(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	for _, m := range []string{"qwen", "gemma"} {
		e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": m, "kind": "text", "call_usd": 0.01}, nil)
	}
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.PickerManifest)
	e.SaveScript("picker", "scripts/apply.py", slowApplyScript)
	var rows []map[string]any
	for i := range 10 {
		rows = append(rows, map[string]any{"name": fmt.Sprint("p", i), "project": "films", "models": []string{"openrouter/qwen", "openrouter/gemma"}[i%2]})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "picker", "collection": "proposals", "records": harness.Jsonl(rows...)}, nil)

	b := Open(t)
	applies := `[...document.querySelectorAll('[data-block] button')].filter((x) => x.innerText.trim() === 'Apply')`
	runs := func() int {
		n := 0
		for _, p := range e.Procs() {
			if p.Command == "apply" && p.Trigger == 0 && p.Parent == 0 {
				n++
			}
		}
		return n
	}
	for i, size := range []struct {
		name          string
		width, height int
	}{{"desktop", 1400, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.width, "height": size.height})
		b.Open(e, "#/p/picker/main")
		b.until("ten Apply buttons", applies+`.length === 10`)
		// A busy button hides its label, so the busy ones are counted as they go, from the press on.
		// A failure under a button closes on a click elsewhere, so what showed is kept as it shows.
		b.eval(`(() => { window.notes = []; new MutationObserver(() => document.querySelectorAll('[data-failed-press]').forEach((x) => window.notes.push(x.innerText)))
			.observe(document.body, { childList: true, subtree: true, characterData: true }); return '' })()`)
		b.eval(`(() => { window.most = 0; const t0 = performance.now(); (function watch() {
			window.most = Math.max(window.most, document.querySelectorAll('button[data-loading]').length);
			if (performance.now() - t0 < 1000) requestAnimationFrame(watch) })();
			const bs = ` + applies + `; bs.forEach((x) => x.click()); bs[0].click(); return '' })()`)
		b.until("every pressed button busy at once", `window.most === 10`)
		b.shot("ten-presses-" + size.name)
		want := 10 * (i + 1)
		e.Until("a run of every press", func() bool { return runs() == want })
		b.until("every press told how it went, nothing to answer over the screen", applies+`.length === 10 && `+applies+`.every((x) => x.dataset.loading === undefined) && !document.querySelector('[data-island] [data-ask]')`)
		if got := b.eval(`JSON.stringify(window.notes)`); got != "[]" {
			t.Fatalf("runs that ended well tell nothing over the buttons on a %s: %s", size.name, got)
		}
		b.shot("ten-presses-done-" + size.name)
		if got := runs(); got != want {
			t.Fatalf("the press again of a busy button on a %s sent no call of its own: %d runs, want %d", size.name, got, want)
		}
		open, unfinished := len(e.Asks()), 0
		for _, p := range e.Procs() {
			if p.Command == "apply" && p.State != "done" {
				unfinished++
			}
		}
		if open != 0 || unfinished != 0 {
			t.Fatalf("each press made its call with no second yes on a %s: %d open asks, %d runs not done", size.name, open, unfinished)
		}
	}
}

// TestRealBrowserFallbacksOpenAtOnce: the dialog of the fallbacks of a work opens from its module's settings as they
// are, reading only the dialog, and closes without reading the screen again.
func TestRealBrowserFallbacksOpenAtOnce(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	for _, m := range []string{"qwen", "gemma"} {
		e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": m, "kind": "text", "call_usd": 0.01}, nil)
	}
	e.Project("plain", harness.PlainManifest)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/p/plain/settings?tab=Models")
	b.until("the fallbacks of a work", `document.querySelector('[data-verb="fallbacks"]')`)
	b.eval(`(() => { window.reads = 0; const f = window.fetch;
		window.fetch = (u, o) => { if (String(u).includes('deck.screen_get') && !String(o?.body ?? '').includes('"block"')) window.reads++; return f(u, o) }; return '' })()`)
	b.eval(`(window.t1 = 0, window.t0 = performance.now(), document.querySelector('[data-verb="fallbacks"]').click(),
		(function wait() { if (document.querySelector('[data-form="deck.assignment_set"] [data-submit]')) window.t1 = performance.now(); else requestAnimationFrame(wait) })(), '')`)
	b.until("the dialog with its form", `window.t1 > 0`)
	ms, _ := strconv.Atoi(b.eval(`String(Math.round(window.t1 - window.t0))`))
	b.shot("fallbacks-open")
	t.Logf("the dialog of the fallbacks opens in %d ms", ms)
	if ms > 3000 {
		t.Fatalf("the dialog of the fallbacks opens in %d ms; it must well under 3000", ms)
	}
	b.eval(`(document.querySelector('.mantine-Modal-close').click(), '')`)
	b.until("the dialog closed", `!document.querySelector('[data-form="deck.assignment_set"]')`)
	if got := b.eval(`String(window.reads) + ' ' + location.hash`); got != "0 #/p/plain/settings?tab=Models" {
		t.Fatalf("opening and closing the dialog reads no screen whole and leaves the address as it was: %s", got)
	}
}

// TestRealBrowserANewAskComesToTodayLive: a call that waits for the owner grows the island, Today's handle, by the
// event of it, with no reload.
func TestRealBrowserANewAskComesToTodayLive(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Project("films", harness.PlainManifest)
	e.Project("picker", harness.ScriptManifest("main", "", ""))
	e.SaveScript("picker", "scripts/main.py", harness.DeckCallScript)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	b.Open(e, "#/")
	b.until("the island, calm", islandEl+`?.dataset.island === 'idle'`)
	b.eval(`(window.seen = 0, (function wait() { if (` + islandEl + `?.dataset.island === 'ask') window.seen = performance.now(); else requestAnimationFrame(wait) })(), '')`)
	e.ScriptCall("picker", "deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}})
	asked := time.Now()
	b.until("the decision on the island", `window.seen > 0`)
	d := time.Since(asked)
	t.Logf("the decision came to the island %v after it was asked", d)
	if d > 3*time.Second {
		t.Fatalf("the decision came to the island %v after it was asked", d)
	}
	b.shot("today-live-ask")
	if got := b.eval(`String(performance.getEntriesByType('navigation').length)`); !strings.HasPrefix(got, "1") {
		t.Fatalf("the page was not reloaded: %s", got)
	}
}

// shelfScript does well, or fails with why when its button says break.
const shelfScript = `import json, sys
inp = json.load(sys.stdin)
if inp.get("type") == "break":
    print(json.dumps({"error": "the shelf is full", "type": "input.invalid"}))
    sys.exit(2)
print("{}")
`

// TestRealBrowserPressesShowNothingOverTheIsland: presses that go well tell nothing on top of the screen, one that fails
// says why under its button, and the island stays free after several in a row: DECK_REAL_BROWSER=1.
func TestRealBrowserPressesShowNothingOverTheIsland(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("shelf", harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Shelf", "blocks": [
    {"type": "actions", "title": "Shelf", "actions": [{"label": "Fine", "command": "main", "params": {"type": "fine"}},
      {"label": "Breaks", "command": "main", "params": {"type": "break"}}]}]}], "menu": ["main"]`))
	e.SaveScript("shelf", "scripts/main.py", shelfScript)
	runs := func(state string) int {
		n := 0
		for _, p := range e.Procs() {
			if p.Command == "main" && p.State == state {
				n++
			}
		}
		return n
	}

	b := Open(t)
	b.Open(e, "#/p/shelf/main")
	button := func(label string) string {
		return `[...document.querySelectorAll('[data-block] button')].find((x) => x.innerText.trim() === '` + label + `')`
	}
	b.until("the buttons", button("Fine")+` && `+button("Breaks"))
	// Anything that floats over the page after a press is kept as it shows: a note, a toast, an Undo.
	b.eval(`(() => { window.over = []; new MutationObserver(() => document.querySelectorAll('.mantine-Notification-root, [data-undo], [data-toast]:not([data-press-ask])')
		.forEach((x) => window.over.push(x.innerText))).observe(document.body, { childList: true, subtree: true, characterData: true }); return '' })()`)
	free := `(() => { const p = document.querySelector('[data-island-pill]'); if (!p) return false; const r = p.getBoundingClientRect();
		return !!document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)?.closest('[data-island]') })()`
	for i := 1; i <= 4; i++ {
		b.eval(`(` + button("Fine") + `.click(), '')`)
		e.Until("the run of the press", func() bool { return runs("done") == i })
		b.until("the button free again", button("Fine")+`.dataset.loading === undefined`)
	}
	b.eval(`(` + button("Breaks") + `.click(), '')`)
	b.until("why it failed under the button", `(() => { const f = document.querySelector('[data-failed-press]'), r = `+button("Breaks")+`.getBoundingClientRect();
		return f?.innerText.includes('the shelf is full') && f.getBoundingClientRect().top >= r.bottom - 2 })()`)
	b.shot("presses-failed")
	if got := b.eval(`String(` + free + `)`); got != "true" {
		t.Fatalf("after several presses the island's centre is the island")
	}
	if got := b.eval(`JSON.stringify(window.over)`); got != "[]" {
		t.Fatalf("a press shows nothing over the page, failed or not: %s", got)
	}
	if n := runs("error"); n != 1 {
		t.Fatalf("the press that breaks made its run: %d", n)
	}
}
