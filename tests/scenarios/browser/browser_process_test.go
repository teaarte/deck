package browser

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserTheProcessPageReadsQuietly: on the page of a running agent a tool call is one line that opens to its
// input and result, a message has a copy button, and new lines keep a reader scrolled away where he is. spec: PROC-018
func TestRealBrowserTheProcessPageReadsQuietly(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	more := make(chan string)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		for i := range 30 {
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: fmt.Sprintf("Step %d. ", i) + strings.Repeat("The dates check out. ", 20)})
		}
		c.Req.OnEvent(provider.Event{Kind: provider.EventTool, ID: "c1", Title: "read_file", Text: `{"path": "notes.md"}`})
		c.Req.OnEvent(provider.Event{Kind: provider.EventToolUpdate, ID: "c1", Status: "completed", Text: "three notes"})
		for {
			select {
			case s := <-more:
				c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: s})
			case <-ctx.Done():
				return provider.Result{Text: "stopped"}
			}
		}
	}))
	id := e.Run(e.Project("plain", harness.PlainManifest), "work")
	e.WaitState(id, "running")
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	b.Open(e, "#/deck/process/"+fmt.Sprint(id))
	b.until("a call folded to one line", `document.querySelector('[data-log-call]') && !document.querySelector('[data-tool-input]')?.checkVisibility()`)
	b.eval(`(document.querySelector('[data-log-call]').click(), '')`)
	b.until("the call opened to its input and result", `document.querySelector('[data-tool-input]')?.checkVisibility() && document.querySelector('[data-tool-result]')?.innerText.includes('three notes')`)
	b.until("a copy button on a message", `document.querySelector('[data-line=message] [data-log-copy]')`)

	b.eval(`(() => { const l = [...document.querySelectorAll('[data-key]')][20]; l.scrollIntoView({ block: 'center' });
		window.__held = { key: l.dataset.key, top: 0, n: document.querySelectorAll('[data-key]').length }; return '' })()`)
	b.eval(`(window.__held.top = document.querySelector('[data-key="' + window.__held.key + '"]').getBoundingClientRect().top, '')`)
	for i := range 3 {
		more <- fmt.Sprintf("A new line %d.", i)
	}
	b.until("the new lines in the log", `document.querySelectorAll('[data-key]').length >= window.__held.n + 3`)
	b.until("the line read stays where it was", `Math.abs(document.querySelector('[data-key="' + window.__held.key + '"]').getBoundingClientRect().top - window.__held.top) < 2`)
	b.shot("process-reads-quietly")
	e.Must("deck.process_stop", map[string]any{"process": id}, nil)
}

// TestRealBrowserTheProcessPageActs: on a desk and a phone a failed process offers to change the model and run again,
// its details folded, nothing past the edge; Run again opens the new run.
func TestRealBrowserTheProcessPageActs(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 500, "application/json", `{"error": {"message": "the model is down"}}`
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "url": api.URL + "/v1", "key": "k"}, nil)
	for _, m := range []string{"qwen3-fact", "llama-spare"} {
		e.Must("deck.model_set", map[string]any{"connection": "groq", "model": m, "kind": "text"}, nil)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/qwen3-fact"}}, nil)
	e.Project("films", harness.ModelManifest)
	failed := e.Start("films", "factcheck", map[string]any{"claim": "two"})
	e.WaitState(failed, "error")
	b := Open(t)
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1400, 900}, {"phone", 390, 844}} {
		b.call("browser_resize", map[string]any{"width": size.w, "height": size.h})
		b.Open(e, "#/deck/process/"+fmt.Sprint(failed))
		b.until(size.name+": change the model and run again", `[...document.querySelectorAll('[data-block] button')].some((x) => x.innerText.trim() === 'Change the model') &&
			[...document.querySelectorAll('[data-block] button')].some((x) => x.innerText.trim() === 'Run again')`)
		b.until(size.name+": details folded", `[...document.querySelectorAll('[data-fold=closed]')].some((x) => x.innerText.includes('Details'))`)
		b.until(size.name+": nothing goes past the edge", `document.documentElement.scrollWidth <= window.innerWidth + 1`)
		b.shot("process-" + size.name)
	}
	b.eval(`([...document.querySelectorAll('[data-block] button')].find((x) => x.innerText.trim() === 'Run again').click(), '')`)
	b.until("Run again opens the new run", `location.hash.startsWith('#/deck/process/') && location.hash !== '#/deck/process/`+fmt.Sprint(failed)+`'`)
}
