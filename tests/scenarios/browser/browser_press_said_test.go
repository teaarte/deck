package browser

import (
	"testing"
	"time"

	"deck2/tests/harness"
)

// saidScript answers nothing, a line of what it did, or fails with why, by the type its button gives.
const saidScript = `import json, sys
inp = json.load(sys.stdin)
if inp.get("type") == "break":
    print(json.dumps({"error": "the shelf is full", "type": "input.invalid"}))
    sys.exit(2)
print(json.dumps({"line": "Took 3 rights"} if inp.get("type") == "said" else {}))
`

// TestRealBrowserAPressShowsNoDone: a press whose run answers nothing shows nothing at its button, a line it answers
// shows there and leaves by itself, an error stays: DECK_REAL_BROWSER=1.
func TestRealBrowserAPressShowsNoDone(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("shelf", harness.ScriptManifest("main", "", `, "screens": [{"name": "main", "title": "Shelf", "blocks": [
    {"type": "actions", "title": "Shelf", "actions": [{"label": "Quiet", "command": "main", "params": {"type": "quiet"}},
      {"label": "Says", "command": "main", "params": {"type": "said"}},
      {"label": "Breaks", "command": "main", "params": {"type": "break"}}]}]}], "menu": ["main"]`))
	e.SaveScript("shelf", "scripts/main.py", saidScript)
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
	b.until("the buttons", button("Quiet")+` && `+button("Says")+` && `+button("Breaks"))
	// spec: SCR-015
	b.eval(`(() => { window.said = []; new MutationObserver(() => document.querySelectorAll('[data-press-said]').forEach((x) => window.said.push(x.innerText)))
		.observe(document.body, { childList: true, subtree: true, characterData: true }); return '' })()`)
	b.eval(`(` + button("Quiet") + `.click(), '')`)
	e.Until("the run of the quiet press", func() bool { return runs("done") == 1 })
	b.until("the button free again", button("Quiet")+`.dataset.loading === undefined`)
	if got := b.eval(`JSON.stringify(window.said)`); got != "[]" {
		t.Fatalf("a run that answers nothing shows nothing at its button: %s", got)
	}

	b.eval(`(` + button("Says") + `.click(), '')`)
	b.until("the line the run answered at its button", `document.querySelector('[data-press-said]')?.innerText.includes('Took 3 rights')`)
	shown := time.Now()
	b.shot("press-said")
	b.until("the line gone with no click", `!document.querySelector('[data-press-said]')`)
	if d := time.Since(shown); d > 4*time.Second {
		t.Fatalf("the line left %v after it showed, want within 4 s", d)
	}

	b.eval(`(` + button("Breaks") + `.click(), '')`)
	b.until("why it failed under the button", `document.querySelector('[data-failed-press]')?.innerText.includes('the shelf is full')`)
	time.Sleep(5 * time.Second)
	if got := b.eval(`String(!!document.querySelector('[data-failed-press]')?.innerText.includes('the shelf is full'))`); got != "true" {
		t.Fatalf("an error stays at its button until the next click")
	}
}
