package browser

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// moveFrame is one frame of a move: its time after the press, whether a part of the move animated in it, the box of
// each part ([left, top, width, height], or [left] alone), nil while the part is not drawn, and the exit's easings.
type moveFrame struct {
	T float64
	M bool
	P map[string][]float64
	E []string
}

// partGap is how a part of a move ended: the gap between its box on the move's last animated frame and its settled box,
// its step over that frame (the tail), its largest step after the move ended, and how far it went from its first box.
type partGap struct {
	Part                    string
	Gap, Tail, Late, Travel float64
	Frames, Animated        int
}

// easeOfJS is easeOf, an easing as the page computes it, so a token and an animation's easing compare as written.
const easeOfJS = `const easeOf = (v) => { const p = document.body.appendChild(document.createElement('i'));
	p.style.transitionTimingFunction = v; const c = getComputedStyle(p).transitionTimingFunction; p.remove(); return c; };`

// sampleMove presses by act and records each frame the boxes parts gives, whether moving holds and the easings exit's
// element or animations run on, until the move is still for 700 ms; parts and moving may use box, vt, cardOf, running.
func sampleMove(t *testing.T, b *playwright, act, parts, moving, exit string) []moveFrame {
	curves := "[]"
	if exit != "" {
		curves = "curves(" + exit + ")"
	}
	t.Helper()
	out := b.eval(`(async () => {
		const frame = () => new Promise((r) => requestAnimationFrame(() => r()));
		const round = (v) => Math.round(v * 10) / 10;
		const box = (el) => { if (!el?.isConnected) return null; const r = el.getBoundingClientRect(); return r.width || r.height ? [r.left, r.top, r.width, r.height].map(round) : null; };
		const vt = (name) => { const s = getComputedStyle(document.documentElement, '::view-transition-group(' + name + ')'), w = parseFloat(s.width), h = parseFloat(s.height);
			if (!w || !h) return null; const m = new DOMMatrix(s.transform === 'none' ? undefined : s.transform); return [m.e, m.f, w, h].map(round); };
		const cardOf = (p) => document.querySelector('[data-app-tile] > a[data-app="' + p + '"]')?.parentElement;
		const running = (as) => as.some((a) => a.playState === 'running' && a.effect?.getTiming().iterations !== Infinity);
		` + easeOfJS + `
		const curves = (x) => (Array.isArray(x) ? x : x ? x.getAnimations() : []).filter((a) => a.playState === 'running' && a.effect?.getTiming().iterations !== Infinity)
			.map((a) => easeOf(a instanceof CSSTransition ? getComputedStyle(a.effect.target).transitionTimingFunction
				: a.effect.pseudoElement ? getComputedStyle(a.effect.target, a.effect.pseudoElement).animationTimingFunction : a.effect.getTiming().easing));
		const transiting = () => document.getAnimations().some((a) => a.effect?.pseudoElement?.startsWith('::view-transition'));
		const frames = [], t0 = performance.now();
		let seen = false, last = 0;
		` + act + `;
		while (performance.now() - t0 < 6000) {
			await frame();
			const at = performance.now() - t0, m = !!(` + moving + `);
			frames.push({ t: round(at), m, p: ` + parts + `, e: ` + curves + ` });
			if (m) { seen = true; last = at; } else if (seen ? at - last > 700 : at > 3000) break;
		}
		return JSON.stringify(frames);
	})()`)
	var fs []moveFrame
	if err := json.Unmarshal([]byte(out), &fs); err != nil {
		t.Fatalf("the frames of the move: %v %.300s", err, out)
	}
	return fs
}

// endGaps measures each part of a move from its frames; a part missing on the last animated or the settled frame fails.
func endGaps(t *testing.T, what string, fs []moveFrame) []partGap {
	t.Helper()
	last, animated := -1, 0
	for i, f := range fs {
		if f.M {
			last, animated = i, animated+1
		}
	}
	if last < 0 || animated < 3 {
		t.Fatalf("%s: the move animated in %d of %d frames, not seen", what, animated, len(fs))
	}
	settled := fs[len(fs)-1]
	if last == len(fs)-1 {
		t.Fatalf("%s: the move did not end within the sample, %d frames", what, len(fs))
	}
	step := func(a, b []float64) float64 {
		if a == nil || b == nil || len(a) != len(b) {
			return math.Inf(1)
		}
		d := 0.0
		for i := range a {
			d = math.Max(d, math.Abs(a[i]-b[i]))
		}
		return d
	}
	var names []string
	for k := range settled.P {
		names = append(names, k)
	}
	slices.Sort(names)
	var gaps []partGap
	for _, k := range names {
		end, rest := fs[last].P[k], settled.P[k]
		if end == nil || rest == nil {
			t.Fatalf("%s: the part %s has no box on the last animated frame (%v) or settled (%v)", what, k, end, rest)
		}
		g := partGap{Part: k, Gap: step(end, rest), Frames: len(fs), Animated: animated}
		for _, f := range fs {
			if d := step(f.P[k], rest); !math.IsInf(d, 1) {
				g.Travel = math.Max(g.Travel, d)
			}
		}
		if last > 0 && fs[last-1].P[k] != nil {
			g.Tail = step(fs[last-1].P[k], end)
		}
		for i := last + 1; i < len(fs); i++ {
			if s := step(fs[i-1].P[k], fs[i].P[k]); !math.IsInf(s, 1) {
				g.Late = math.Max(g.Late, s)
			}
		}
		gaps = append(gaps, g)
	}
	return gaps
}

// TestRealBrowserMovesEndWhereTheyStand (QUA-018): each move ends within 1 px of where its parts stand settled; an exit
// runs on ease-in and ends within 1 px past its last step, never stepping more after it. spec: DQUA-018, DWEB-013
func TestRealBrowserMovesEndWhereTheyStand(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok))
	e.Project("notes", openManifest)
	var rows []map[string]any
	for i := range 30 {
		rows = append(rows, map[string]any{"title": fmt.Sprintf("Note %03d", i), "note": "a line of the note"})
	}
	e.Must("deck.record_upsert", map[string]any{"project": "notes", "collection": "notes", "records": harness.Jsonl(rows...)}, nil)
	for _, name := range []string{"alpha", "beta", "gamma", "omega"} {
		e.Project(name, harness.PlainManifest)
	}
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/")
	// deck answers 200 ms late, so a read streams in while its move runs, as on the owner's network.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const s = await page.context().newCDPSession(page);
		await s.send('Network.enable');
		await s.send('Network.emulateNetworkConditions', { offline: false, latency: 200, downloadThroughput: -1, uploadThroughput: -1 }); }`})
	idle := `!document.getAnimations().some((a) => a.playState === 'running' && a.effect?.getTiming().iterations !== Infinity)`
	b.until("the desktop's cards", `document.querySelectorAll('[data-apps] [data-cell]').length === 5 && document.querySelector('[data-app="notes"]')`)
	b.eval(`(document.querySelector('[data-chat-close]')?.click(), '')`)
	b.until("the chat closed and nothing moving", `!document.querySelector('[data-chat-panel]') && `+idle)
	// The first open mounts the chat; the sampled slides are those of a chat drawn once.
	b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
	b.until("the chat open once", `document.querySelector('[data-chat-panel] [data-composer]') && `+idle)
	b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)
	b.until("the chat closed again", `!document.querySelector('[data-chat-panel]') && `+idle)
	time.Sleep(time.Second)

	cells := `...Object.fromEntries([...document.querySelectorAll('[data-apps] [data-cell]')].map((c) => ['card ' + c.dataset.cell, box(c)]))`
	module := `document.querySelector('[data-module-view]')`
	chat := `running([...document.querySelectorAll('aside[data-panel], [data-dock], [data-main]')].flatMap((x) => x.getAnimations({ subtree: true })))`
	// The panel's left edge; hidden, the edge it slides out to, its parent's right.
	panel := `(() => { const p = document.querySelector('aside[data-panel]'); if (!p) return null;
		return p.offsetParent ? [Math.round(p.getBoundingClientRect().left * 10) / 10] : [Math.round(p.parentElement.getBoundingClientRect().right * 10) / 10] })()`
	island := `document.querySelector('[data-island]')`
	dialog := `document.querySelector('[data-dialog="rows"] .mantine-Modal-content')`
	// A module's close: the view transition's group of the module as it shrinks into its card.
	shrink := `document.getAnimations().filter((a) => a.effect?.pseudoElement === '::view-transition-group(module)')`
	// The island's own clock: its morph and transitions, not the parts its content animates.
	grows := `running(` + island + `.getAnimations())`
	// A step's act is JS, or key:<name> for a key pressed.
	type step struct{ what, act, ready string }
	moves := []struct {
		what, act, parts, moving, ready string
		// exit is the element of a move that leaves on ease-in, speeding up toward its end.
		exit          string
		before, after []step
	}{
		{what: "a module's open", act: `document.querySelector('[data-app="notes"]').click()`,
			parts: `({ module: transiting() ? vt('module') : box(` + module + `) })`, moving: `transiting()`,
			ready: `location.hash.startsWith('#/p/notes/') && document.querySelectorAll('[data-module-view] [data-item]').length >= 20`},
		{what: "a module's close", act: `document.querySelector('[data-dock-home]').click()`,
			parts: `({ module: transiting() ? vt('module') : box(cardOf('notes')), ` + cells + ` })`, moving: `transiting()`,
			ready: `!location.hash.includes('/p/') && document.querySelector('[data-app="notes"]')`, exit: shrink},
		{what: "the chat's open", act: `document.querySelector('[data-chat-toggle]').click()`,
			parts: `({ panel: ` + panel + `, main: box(document.querySelector('[data-main]')), dock: box(document.querySelector('[data-dock]')), ` + cells + ` })`, moving: chat,
			ready: `document.querySelector('[data-chat-panel] [data-composer]')`},
		{what: "the chat's close", act: `document.querySelector('[data-chat-close]').click()`,
			parts: `({ panel: ` + panel + `, main: box(document.querySelector('[data-main]')), dock: box(document.querySelector('[data-dock]')), ` + cells + ` })`, moving: chat,
			ready: `!document.querySelector('[data-chat-panel]')`, exit: `document.querySelector('aside[data-panel]')`},
		// The desktop hidden under a module measures its width once it shows; the chat opened there narrowed it.
		{what: "a module's close beside the chat", act: `document.querySelector('[data-dock-home]').click()`,
			parts: `({ module: transiting() ? vt('module') : box(cardOf('notes')), ` + cells + ` })`, moving: `transiting()`,
			ready: `!location.hash.includes('/p/') && document.querySelector('[data-app="notes"]')`, exit: shrink,
			before: []step{{"the module open", `document.querySelector('[data-app="notes"]').click()`, `location.hash.startsWith('#/p/notes/') && document.querySelectorAll('[data-module-view] [data-item]').length >= 20`},
				{"the chat open over the module", `document.querySelector('[data-chat-toggle]').click()`, `document.querySelector('[data-chat-panel] [data-composer]')`}},
			after: []step{{"the chat closed", `document.querySelector('[data-chat-close]').click()`, `!document.querySelector('[data-chat-panel]')`}}},
		{what: "Today's growth of the island", act: `document.querySelector('[data-island-pill]').click()`,
			parts: `({ island: box(` + island + `) })`, moving: grows,
			ready: `'today' in ` + island + `.dataset && ` + island + `.querySelector('[data-today-panel] [data-block]')`},
		{what: "the island's fold", act: `document.querySelector('[data-island-pill]').click()`,
			parts: `({ island: box(` + island + `) })`, moving: grows,
			ready: `!('today' in ` + island + `.dataset)`, exit: island},
		{what: "a dialog's open", act: `document.querySelector('[data-dialog-open="rows"]').click()`,
			parts: `({ dialog: box(` + dialog + `) })`, moving: `running(document.getAnimations().filter((a) => a.effect?.target?.closest?.('.mantine-Modal-root')))`,
			ready:  `document.querySelectorAll('[data-dialog="rows"] tbody tr').length >= 20`,
			before: []step{{"the screen with its dialog's button", `location.hash = '#/p/notes/main'`, `document.querySelector('[data-dialog-open="rows"]') && document.querySelectorAll('[data-item]').length >= 20`}},
		},
		// The dialog leaves the page as it closes: only its easing is read.
		{what: "a dialog's close", act: `document.querySelector('[data-dialog="rows"] .mantine-Modal-close').click()`,
			parts: `({})`, moving: `running(document.getAnimations().filter((a) => a.effect?.target?.closest?.('.mantine-Modal-root')))`,
			ready: `!location.hash.includes('dialog=') && !` + dialog, exit: dialog,
			after: []step{{"back on the desktop", `document.querySelector('[data-dock-home]').click()`, `!location.hash.includes('/p/') && document.querySelector('[data-app="notes"]')`}}},
	}
	easeIn := b.eval(`(() => { ` + easeOfJS + ` return easeOf('var(--deck-ease-in)'); })()`)
	steps := func(ss []step) {
		for _, x := range ss {
			if key, ok := strings.CutPrefix(x.act, "key:"); ok {
				b.call("browser_press_key", map[string]any{"key": key})
			} else {
				b.eval(`(` + x.act + `, '')`)
			}
			b.until(x.what, x.ready+` && `+idle)
			time.Sleep(500 * time.Millisecond)
		}
	}
	for round := range 2 {
		for _, m := range moves {
			steps(m.before)
			fs := sampleMove(t, b, m.act, m.parts, m.moving, m.exit)
			b.until(m.what+": its end", m.ready+` && `+idle)
			if m.exit != "" {
				var seen []string
				for _, f := range fs {
					seen = append(seen, f.E...)
				}
				if len(seen) == 0 || slices.ContainsFunc(seen, func(e string) bool { return e != easeIn }) {
					t.Errorf("round %d, %s: the exit runs on %q, not on the theme's ease-in %q", round+1, m.what, slices.Compact(seen), easeIn)
				}
			}
			// A jump is the end gap; an exit on ease-in still moves fast in its last frame, so its jump is past that step.
			worst, jump := partGap{}, -1.0
			for _, g := range endGaps(t, m.what, fs) {
				t.Logf("round %d, %s, %s: end gap %.1f px, tail %.1f px, late step %.1f px, travel %.1f px (%d of %d frames animated)",
					round+1, m.what, g.Part, g.Gap, g.Tail, g.Late, g.Travel, g.Animated, g.Frames)
				j := g.Gap
				if m.exit != "" {
					j = math.Max(0, g.Gap-g.Tail)
					if g.Late > math.Max(g.Tail, 1) {
						t.Errorf("round %d, %s: %s steps %.1f px after its move ended, more than its last step of %.1f px", round+1, m.what, g.Part, g.Late, g.Tail)
					}
				}
				if j > jump {
					worst, jump = g, j
				}
			}
			if jump >= 0 {
				t.Logf("round %d, %s: jump %.1f px (%s: end gap %.1f, tail %.1f)", round+1, m.what, jump, worst.Part, worst.Gap, worst.Tail)
			}
			if jump > 1 {
				t.Errorf("round %d, %s: %s ends %.1f px from where it stands past its last step of %.1f px, a jump over 1 px",
					round+1, m.what, worst.Part, worst.Gap, worst.Tail)
			}
			steps(m.after)
			time.Sleep(500 * time.Millisecond)
		}
	}
}
