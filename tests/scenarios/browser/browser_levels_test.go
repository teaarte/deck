package browser

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// worn is a surface in the page with the shadow level and the corner role its kind wears.
type worn struct{ name, sel, level, role string }

// wornJS is "ok" when each surface's computed shadow and corners are those of the edge, its level and its corner
// role, read off a probe of the same variables; else what each wears instead.
func wornJS(ws []worn) string {
	var rows []string
	for _, w := range ws {
		rows = append(rows, "['"+w.name+"', `"+w.sel+"`, '"+w.level+"', '"+w.role+"']")
	}
	return `(() => { const out = [];
  for (const [name, sel, lvl, role] of [` + strings.Join(rows, ", ") + `]) {
    const el = document.querySelector(sel); if (!el) { out.push(name + ': missing'); continue; }
    const p = document.createElement('div'); p.style.boxShadow = 'var(--deck-ring), var(--mantine-shadow-' + lvl + ')';
    p.style.borderRadius = 'var(--deck-corner-' + role + ')'; document.body.appendChild(p);
    const w = getComputedStyle(p), g = getComputedStyle(el), want = w.boxShadow + ' / ' + w.borderTopLeftRadius, got = g.boxShadow + ' / ' + g.borderTopLeftRadius;
    p.remove(); if (got !== want) out.push(name + ': ' + got + ', not ' + want); }
  return out.length ? out.join(' | ') : 'ok' })()`
}

// levelOf is the computed shadow of a level and the corner of a role, with no surface: "<shadow> / <radius>".
func levelOf(lvl, role string) string {
	return `(() => { const p = document.createElement('div'); p.style.boxShadow = 'var(--mantine-shadow-` + lvl + `)';
  p.style.borderRadius = 'var(--deck-corner-` + role + `)'; document.body.appendChild(p); const s = getComputedStyle(p);
  const v = s.boxShadow + ' / ' + s.borderTopLeftRadius; p.remove(); return v })()`
}

// wears waits until each surface wears the edge, its level and its corner role.
func (b *playwright) wears(what string, ws ...worn) {
	b.t.Helper()
	last := ""
	defer func() {
		if last != "ok" {
			b.t.Logf("%s: %s", what, last)
		}
	}()
	harness.UntilWithin(b.t, pageWait, what, func() bool { last = b.eval(wornJS(ws)); return last == "ok" })
}

// hardLevels is a theme of one hard shadow recipe and no roundness.
const hardLevels = `{"version": 1, "title": {"en": "Hard"}, "mood": "m", "roundness": 0,
  "tokens": {"shadow-color": "#000000", "shadow-offset": "4px 4px", "shadow-blur": "0", "shadow-spread": "0", "edge": "0 0 0 2px #000000"}}`

// TestRealBrowserEveryShadowIsALevel: the dock, the chat, a card, a block, a dialog, a menu and a filled button's hover
// wear their kind's level, edge and corners; a hard recipe changes them all alike, roundness 0 squares them (SCR-028).
func TestRealBrowserEveryShadowIsALevel(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b := surfacesEnv(t)
	walk := func(theme string) {
		b.Open(e, "#/deck/apps")
		b.until(theme+": the cards and the dock", `document.documentElement.dataset.deckTheme === '`+theme+`' && document.querySelector('[data-app-tile][data-surface=card]') && document.querySelector('[data-dock]')`)
		b.wears(theme+": the dock and a card", worn{"dock", "[data-dock][data-surface=panel]", "md", "panel"},
			worn{"card", "[data-app-tile][data-surface=card]", "sm", "block"})
		b.eval(`(document.querySelector('[data-chat-toggle]').click(), '')`)
		b.until(theme+": the chat as a panel", `document.querySelector('[data-chat-panel][data-surface=panel]')`)
		b.wears(theme+": the chat's panel", worn{"chat", "[data-chat-panel][data-surface=panel]", "md", "panel"})
		b.eval(`(document.querySelector('[data-chat-close]').click(), '')`)

		b.eval(`(location.hash = '#/p/web/main', '')`)
		b.until(theme+": the module's blocks and its menu", `document.querySelector('[data-main] [data-block][data-surface]') && document.querySelector('[data-module-more]')`)
		b.eval(`(document.querySelector('[data-module-more]').click(), '')`)
		b.until(theme+": the module's menu", `document.querySelector('[data-module-more-menu]')`)
		b.wears(theme+": a block and a menu", worn{"block", "[data-main] [data-block][data-surface]", "sm", "block"},
			worn{"menu", "[data-module-more-menu]", "lg", "dialog"})
		b.eval(`(document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), '')`)

		b.eval(`(location.hash = '#/deck/cockpit', '')`)
		b.until(theme+": History in the head of Today", `document.querySelector('[data-screen-head] [data-dialog-open="changes"]')`)
		b.eval(`(document.querySelector('[data-screen-head] [data-dialog-open="changes"]').click(), '')`)
		b.until(theme+": the dialog of History", `document.querySelector('[data-dialog="changes"] .mantine-Modal-content')`)
		b.wears(theme+": a dialog", worn{"dialog", `[data-dialog="changes"] .mantine-Modal-content`, "lg", "dialog"})
		b.shot("levels-" + theme)
		b.eval(`(document.querySelector('[data-dialog="changes"] .mantine-Modal-close').click(), '')`)
	}

	walk("juce")
	if got := b.eval(`[...document.styleSheets].flatMap((s) => [...s.cssRules]).filter((r) => /^\.mantine-Button-root\[data-variant=.?filled.?\]:not\(:disabled\):hover$/.test(r.selectorText ?? '')).map((r) => r.style.boxShadow).join(' | ')`); got != "var(--mantine-shadow-md)" {
		t.Fatalf("a filled button's hover lifts it to level 2, a shadow of the levels: %q", got)
	}
	if sm, md, lg := b.eval(levelOf("sm", "block")), b.eval(levelOf("md", "panel")), b.eval(levelOf("lg", "dialog")); sm == md || md == lg ||
		strings.HasSuffix(sm, " 0px") || strings.HasSuffix(md, " 0px") {
		t.Fatalf("juce's levels grow and its corners are round: %q %q %q", sm, md, lg)
	}

	e.Must("deck.theme_save", map[string]any{"name": "hard", "text": hardLevels}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "hard"}, nil)
	walk("hard")
	for lvl, want := range map[string]string{"sm": "rgb(0, 0, 0) 4px 4px 0px 0px / 0px", "md": "rgb(0, 0, 0) 8px 8px 0px 0px / 0px",
		"lg": "rgb(0, 0, 0) 16px 16px 0px 0px / 0px"} {
		if got := b.eval(levelOf(lvl, "block")); got != want {
			t.Fatalf("the hard recipe draws level %s as %q, not %q", lvl, got, want)
		}
	}
}
