package browser

import (
	"context"
	"fmt"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestRealBrowserALongLogDrawsWhatShows: an agent's 5 000 lines draw only near the view, and a reader near the bottom
// stays on the line read as a new one comes on top and the oldest shown leaves. spec: PROC-018
func TestRealBrowserALongLogDrawsWhatShows(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	more := make(chan string)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		for i := range 5000 {
			if i >= 4600 {
				// Lines of one millisecond share a key's base; the ones the page shows get their own.
				time.Sleep(2 * time.Millisecond)
			}
			c.Req.OnEvent(provider.Event{Kind: provider.EventMessage, Text: fmt.Sprintf("Line %d of the run.", i)})
		}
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
	b.until("the newest line on top", `document.querySelector('[data-log-virtual] [data-key]')?.innerText.includes('Line 4999 of the run.')`)
	b.until("under 200 lines drawn", `(n => n > 0 && n < 200)(document.querySelectorAll('[data-key]').length)`)

	b.until("the oldest line shown drawn at the bottom", `(() => {
		for (let p = document.querySelector('[data-log-virtual]'); p; p = p.parentElement) p.scrollTop = p.scrollHeight;
		const ls = [...document.querySelectorAll('[data-key]')]; const l = ls[ls.length - 1];
		return l && l.innerText.includes('Line 4700 of the run.') && l.getBoundingClientRect().bottom <= window.innerHeight })()`)
	b.until("still under 200 lines drawn at the bottom", `document.querySelectorAll('[data-key]').length < 200`)
	b.eval(`([...document.querySelectorAll('[data-key]')].find((x) => x.innerText.includes('Line 4710 of the run.')).scrollIntoView({ block: 'center' }), '')`)
	b.until("the line read settles", `(() => { const l = [...document.querySelectorAll('[data-key]')].find((x) => x.innerText.includes('Line 4710 of the run.'));
		const top = l?.getBoundingClientRect().top; const was = window.__was; window.__was = top; return top !== undefined && top === was })()`)
	b.eval(`(() => { const l = [...document.querySelectorAll('[data-key]')].find((x) => x.innerText.includes('Line 4710 of the run.'));
		window.__held = { key: l.dataset.key, top: l.getBoundingClientRect().top };
		window.__at = l.closest('[data-index]').dataset.index; return '' })()`)
	more <- "A new line on top."
	b.until("the new line in the log", `document.querySelector('[data-key="' + window.__held.key + '"]')?.closest('[data-index]').dataset.index === String(+window.__at + 1)`)
	b.until("the line read stays where it was", `(() => { const l = document.querySelector('[data-key="' + window.__held.key + '"]');
		return l && Math.abs(l.getBoundingClientRect().top - window.__held.top) < 2 })()`)
	b.eval(`(window.scrollTo(0, 0), [...document.querySelectorAll('*')].forEach((x) => { if (x.scrollTop) x.scrollTop = 0 }), '')`)
	b.until("the new line on top once scrolled up", `document.querySelector('[data-log-virtual] [data-key]')?.innerText.includes('A new line on top.')`)
	b.shot("long-log")
	e.Must("deck.process_stop", map[string]any{"process": id}, nil)
}
