package browser

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// engineCanvas is the one canvas of the engine in the page.
const engineCanvas = `document.querySelector('canvas[data-engine]')`

// engineSettled holds once the engine drew and its ticker stopped, nothing moving.
const engineSettled = `(() => { const c = ` + engineCanvas + `; return !!c && !!c.dataset.frames && !('ticking' in c.dataset) && !('moving' in c.dataset) })()`

// underEverySurface is "ok" when the engine drew a surface at the rect of each surface of the page in view that is not
// part of another or of a dialog, else the surfaces it missed.
const underEverySurface = `(() => {
  const c = ` + engineCanvas + `, drawn = c.drawn ?? [];
  const missed = [...document.querySelectorAll('[data-surface]')].filter((el) => !el.parentElement.closest('[data-surface], [role=dialog]'))
    .map((el) => [el, el.getBoundingClientRect()]).filter(([, r]) => r.width >= 1 && r.height >= 1 && r.bottom > 0 && r.top < innerHeight)
    .filter(([el, r]) => !drawn.some((d) => d.kind === el.dataset.surface && Math.abs(d.x - r.left) < 1.5 && Math.abs(d.y - r.top) < 1.5 &&
      Math.abs(d.w - r.width) < 1.5 && Math.abs(d.h - r.height) < 1.5))
    .map(([el]) => el.dataset.surface + ':' + (el.getAttribute('aria-label') ?? el.dataset.title ?? el.dataset.app ?? ''));
  return drawn.length === 0 ? 'nothing drawn' : missed.length ? missed.join(', ') : 'ok';
})()`

// allHTML is "ok" when every button and link of the main column and the chat answers a press at its middle as HTML,
// over the canvas, which takes no pointer.
const allHTML = `(() => {
  const c = ` + engineCanvas + `;
  if (getComputedStyle(c).pointerEvents !== 'none') return 'the canvas takes the pointer';
  const bad = [...document.querySelectorAll('[data-main] button, [data-main] a[href], [data-chat-panel] button')].filter((el) => {
    const r = el.getBoundingClientRect();
    if (r.width < 4 || r.height < 4 || r.bottom < 0 || r.top > innerHeight || r.right < 0 || r.left > innerWidth) return false;
    const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    return !at || at === c || at.tagName === 'CANVAS';
  });
  return bad.length ? 'drawn, not HTML: ' + bad.map((el) => el.outerHTML.slice(0, 80)).join(' | ') : 'ok';
})()`

// selected selects the text of the first block and says what the selection holds.
const selected = `(() => { const b = document.querySelector('[data-block][data-surface]'); const r = document.createRange(); r.selectNodeContents(b);
  getSelection().removeAllRanges(); getSelection().addRange(r); const s = getSelection().toString(); getSelection().removeAllRanges(); return s })()`

func engineEnv(t *testing.T) (*harness.Env, *playwright) {
	t.Helper()
	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	e.Project("web", harness.WebNotesMark)
	e.Must("deck.record_upsert", map[string]any{"project": "web", "collection": "notes",
		"records": harness.Jsonl(map[string]any{"title": "alpha", "source": "mail"}, map[string]any{"title": "beta", "source": "web"})}, nil)
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 900})
	return e, b
}

func engineFrames(b *playwright) int {
	n, _ := strconv.Atoi(b.eval(engineCanvas + `?.dataset.frames ?? '0'`))
	return n
}

// TestRealBrowserTheEngineDrawsUnderEveryScreen: on Today, a module's screen and the chat one canvas lies under the
// frame on WebGPU or WebGL2, a surface under each block; a screen change is a transition; text and buttons stay HTML.
func TestRealBrowserTheEngineDrawsUnderEveryScreen(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := engineEnv(t)
	b.Open(e, "#/deck/cockpit")
	b.until("Today drawn by the engine", `document.querySelector('[data-block][data-surface]') && `+engineSettled)
	if got := b.eval(`String(document.querySelectorAll('canvas').length) + ' ' + ` + engineCanvas + `.dataset.engine`); got != "1 webgpu" && got != "1 webgl2" {
		t.Fatalf("one canvas, on WebGPU or WebGL2: %s", got)
	}
	if got := b.eval(`(() => { const c = ` + engineCanvas + `, s = getComputedStyle(c); return [c.parentElement === document.body, s.position, s.zIndex, c.width > 0].join(' ') })()`); got != "true fixed -1 true" {
		t.Fatalf("the canvas lies under the whole frame: %s", got)
	}
	for _, check := range []struct{ what, js string }{{"a surface under each block of Today", underEverySurface}, {"Today's text and buttons are HTML", allHTML}} {
		if got := b.eval(check.js); got != "ok" {
			t.Fatalf("%s: %s", check.what, got)
		}
	}
	b.shot("engine-today")

	before := b.eval(engineCanvas + `.dataset.transitions ?? '0'`)
	b.eval(`(location.hash = '#/p/web/main', '')`)
	b.until("the notes of the module", `[...document.querySelectorAll('[data-block][data-surface]')].some((x) => x.innerText.includes('alpha'))`)
	b.until("the screen change drawn as a transition", `(`+engineCanvas+`.dataset.transitions ?? '0') !== '`+before+`' && `+engineSettled)
	for _, check := range []struct{ what, js string }{{"a surface under each block of the module", underEverySurface}, {"the module's text and buttons are HTML", allHTML}} {
		if got := b.eval(check.js); got != "ok" {
			t.Fatalf("%s: %s", check.what, got)
		}
	}
	if got := b.eval(selected); !strings.Contains(got, "alpha") || !strings.Contains(got, "beta") {
		t.Fatalf("the text of a block is selected as HTML: %q", got)
	}
	b.shot("engine-module")

	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat drawn as an island", `document.querySelector('[data-chat-panel][data-surface=island]') && `+engineSettled+` && `+engineCanvas+`.drawn.some((d) => d.kind === 'island')`)
	for _, check := range []struct{ what, js string }{{"a surface under the chat and the blocks", underEverySurface}, {"the chat's buttons are HTML", allHTML}} {
		if got := b.eval(check.js); got != "ok" {
			t.Fatalf("%s: %s", check.what, got)
		}
	}
	b.shot("engine-chat")

	still := engineFrames(b)
	time.Sleep(2 * time.Second)
	if got := engineFrames(b); got != still || b.eval(`String('ticking' in `+engineCanvas+`.dataset)`) != "false" {
		t.Fatalf("the ticker stops while nothing moves: %d frames, then %d", still, got)
	}

	// A hidden page draws nothing, even on a change, until it shows again.
	b.eval(`(Object.defineProperty(document, 'hidden', { configurable: true, get: () => true }),
		Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' }),
		document.dispatchEvent(new Event('visibilitychange')), document.querySelector('[data-block][data-surface]').style.minHeight = '420px', '')`)
	time.Sleep(time.Second)
	if got := engineFrames(b); got != still || b.eval(`String('ticking' in `+engineCanvas+`.dataset)`) != "false" {
		t.Fatalf("the ticker stops while the page is hidden: %d frames, then %d", still, got)
	}
	b.eval(`(delete document.hidden, delete document.visibilityState, document.dispatchEvent(new Event('visibilitychange')), '')`)
	b.until("the change drawn once the page shows", engineCanvas+`.dataset.frames !== '`+strconv.Itoa(still)+`' && `+engineSettled)
	if got := b.eval(underEverySurface); got != "ok" {
		t.Fatalf("the grown block followed: %s", got)
	}

	// A lost GPU context is restored and drawn again; the blocks stay HTML meanwhile.
	if b.eval(engineCanvas+`.dataset.engine`) == "webgl2" {
		at := engineFrames(b)
		b.eval(`(window.engineLoss = ` + engineCanvas + `.getContext('webgl2').getExtension('WEBGL_lose_context'), window.engineLoss.loseContext(), '')`)
		if got := b.eval(allHTML); got != "ok" {
			t.Fatalf("the buttons stay HTML while the context is lost: %s", got)
		}
		b.eval(`(window.engineLoss.restoreContext(), '')`)
		b.until("the canvas drawn again after its context came back", engineCanvas+`.dataset.frames !== '`+strconv.Itoa(at)+`' && `+engineSettled)
	}
}

// TestRealBrowserReducedMotionStillsTheEngine: under reduced motion the engine draws no frame without a change, and a
// screen's transition lasts the short QUICK of the engine (100 ms), seen ended at its next frame.
func TestRealBrowserReducedMotionStillsTheEngine(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := engineEnv(t)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ reducedMotion: 'reduce' }); }`})
	b.Open(e, "#/deck/cockpit")
	b.until("Today drawn by the engine", `document.querySelector('[data-block][data-surface]') && `+engineSettled)
	still := engineFrames(b)
	time.Sleep(2 * time.Second)
	if got := engineFrames(b); got != still {
		t.Fatalf("no frame drawn for 2 s without a change: %d, then %d", still, got)
	}
	before := b.eval(engineCanvas + `.dataset.transitions ?? '0'`)
	b.eval(`(location.hash = '#/p/web/main', '')`)
	b.until("the screen change ended", `(`+engineCanvas+`.dataset.transitions ?? '0') !== '`+before+`' && `+engineSettled)
	if got := b.eval(engineCanvas + `.dataset.transition`); got != "100" {
		t.Fatalf("a transition under reduced motion lasts 100 ms: %s", got)
	}
	// One frame of a GPU-less VM may take a few hundred ms; the end is seen at the frame after 100 ms.
	if took, _ := strconv.Atoi(b.eval(engineCanvas + `.dataset.took`)); took > 600 {
		t.Fatalf("the transition ended within the short bound: %d ms", took)
	}
	b.until("the notes of the module", `[...document.querySelectorAll('[data-block][data-surface]')].some((x) => x.innerText.includes('alpha'))`)
	b.until("the module drawn", engineSettled)
	if got := b.eval(underEverySurface); got != "ok" {
		t.Fatalf("a surface under each block under reduced motion: %s", got)
	}
	still = engineFrames(b)
	time.Sleep(2 * time.Second)
	if got := engineFrames(b); got != still {
		t.Fatalf("the module's screen draws no frame for 2 s without a change: %d, then %d", still, got)
	}
}
