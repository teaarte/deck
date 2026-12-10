package browser

import (
	"net/http"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// moved records on the page every animation and transition that starts or plays, and every view transition.
const moved = `(() => {
	window.moved = [];
	const add = (s) => { if (window.moved.length < 100) window.moved.push(s) };
	const at = (el) => el?.tagName ? el.tagName.toLowerCase() + (typeof el.className === 'string' && el.className ? '.' + el.className.split(' ')[0] : '') : '';
	document.addEventListener('animationstart', (e) => add('animation ' + e.animationName + ' ' + at(e.target)), true);
	document.addEventListener('transitionrun', (e) => add('transition ' + e.propertyName + ' ' + at(e.target)), true);
	const look = () => {
		for (const a of document.getAnimations()) add('playing ' + (a.animationName || a.transitionProperty || a.id || 'script') + ' ' + at(a.effect?.target));
		requestAnimationFrame(look);
	};
	requestAnimationFrame(look);
	const go = document.startViewTransition?.bind(document);
	if (go) document.startViewTransition = (f) => { add('view transition'); return go(f) };
	return '';
})()`

// TestRealBrowserReducedMotionIsOneSwitch: with the system's reduced motion and with the look's motion off, nothing
// moves as a module opens, a dialog opens, the island grows and the cards are arranged; Mantine's dialog too. spec: QUA-018
func TestRealBrowserReducedMotionIsOneSwitch(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("notes", asksModule(svc.URL))
	e.Project("web", harness.RoutedManifest)
	_, tok := e.Token("terminal", "deck.*", "notes.*")
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})

	still := func(how, id string) {
		t.Helper()
		b.until("the desktop held still "+how, `document.documentElement.dataset.deckMotion === 'off' && document.querySelector('[data-app=web]') && `+
			islandEl+`?.dataset.island !== 'ask'`)
		b.eval(moved)
		b.eval(`(document.querySelector('[data-app=web]').click(), '')`)
		b.until("the module open "+how, `location.hash.startsWith('#/p/web/') && document.querySelector('[data-dialog-open="rescore"]')`)
		b.eval(`(document.querySelector('[data-dialog-open="rescore"]').click(), '')`)
		b.until("the dialog open "+how, `document.querySelector('[data-dialog="rescore"] input[data-field="title"]')`)
		dialog := `document.querySelector('[data-dialog="rescore"] input').closest('.mantine-Modal-content')`
		if got := b.eval(`(` + dialog + `?.style.transitionDuration ?? 'missing') || 'none'`); got != "none" {
			t.Fatalf("Mantine's dialog holds still %s: %q", how, got)
		}
		b.eval(`(location.hash = '#/', '')`)
		b.until("the desktop again "+how, `!document.querySelector('[data-dialog="rescore"]') && document.querySelector('[data-app=web]')`)
		if code, out := e.As(tok).Call("notes.post", map[string]any{"id": id, "text": "hi"}); code >= 300 || !strings.Contains(string(out), `"waiting"`) {
			t.Fatalf("a post waits for the owner: %d %s", code, out)
		}
		b.until("the island grown "+how, `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-ask] [data-verb="allow"]')`)
		b.press(`[data-island] [data-ask] [data-verb="allow"]`)
		b.until("the island calm "+how, islandEl+`?.dataset.island !== 'ask' && !('grown' in `+islandEl+`.dataset)`)
		b.arrange()
		b.eval(`(document.querySelector('[data-placing-done]').click(), '')`)
		b.until("the cards arranged "+how, `!document.querySelector('[data-apps][data-placing]')`)
		if got := b.eval(`window.moved.join('\n')`); got != "" {
			t.Fatalf("nothing moves %s, yet:\n%s", how, got)
		}
	}

	b.Open(e, "#/")
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	still("with the system's reduced motion", "a")

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'no-preference' }); }`})
	b.until("motion again with the system's", `document.documentElement.dataset.deckMotion === 'on'`)
	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), motion: false })), location.reload(), '')`)
	still("with the look's motion off", "b")
}
