package browser

import (
	"testing"

	"deck2/tests/harness"
)

// readable is "ok" when the button of Allow all under root holds its whole label, unclipped, inside the box that holds
// it, filled with the primary accent; else what is wrong.
const readable = `((root) => {
	const btn = [...(root?.querySelectorAll('button') ?? [])].find((b) => b.innerText.trim() === 'Allow all');
	if (!btn) return 'no button';
	const label = btn.querySelector('.mantine-Button-label') ?? btn;
	if (label.scrollWidth > label.clientWidth + 1) return 'label cut: ' + label.scrollWidth + ' > ' + label.clientWidth;
	const b = btn.getBoundingClientRect(), l = label.getBoundingClientRect(), r = root.getBoundingClientRect();
	if (l.left < b.left - 1 || l.right > b.right + 1) return 'label out of the button';
	if (b.left < r.left - 1 || b.right > r.right + 1 || b.right > innerWidth) return 'button out of its box: ' + JSON.stringify([b.left, b.right, r.left, r.right]);
	const probe = document.createElement('div');
	probe.style.background = 'var(--mantine-primary-color-filled)';
	btn.parentElement.appendChild(probe);
	const accent = getComputedStyle(probe).backgroundColor;
	probe.remove();
	const bg = getComputedStyle(btn).backgroundColor;
	return bg === accent ? 'ok' : 'not the accent: ' + bg + ' vs ' + accent;
})`

// TestRealBrowserAllowAllIsReadable: Allow all stands in the primary accent with its whole label readable, at the head
// of the island's stack on a phone and of Today's Decisions in the desktop panel; auto mode's mark turns it off.
func TestRealBrowserAllowAllIsReadable(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e, b, post, _ := islandEnv(t, 390, 844)
	post("a")
	post("b")
	b.until("the island grown into the stack of asks", `'grown' in `+islandEl+`.dataset && `+islandEl+`.querySelector('[data-allow-all]') && `+islandStill)
	b.shot("allow-all-phone")
	if got := b.eval(readable + `(` + islandEl + `.querySelector('[data-allow-all]'))`); got != "ok" {
		t.Fatalf("on a phone Allow all is readable in the accent: %s", got)
	}

	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/cockpit")
	b.until("Today's panel with its Decisions", todayPanel+`?.querySelector('[data-block]') && `+todayPanel+`.innerText.includes('Allow all') && `+islandStill)
	b.shot("allow-all-desktop")
	if got := b.eval(readable + `([...` + todayPanel + `.querySelectorAll('[data-block]')].find((x) => x.innerText.includes('Allow all')))`); got != "ok" {
		t.Fatalf("in the desktop panel Allow all is readable in the accent: %s", got)
	}

	// While auto mode is on the calm island says so, and one press on that mark turns it off.
	for _, a := range e.Asks() {
		e.Answer(a.ID, "deny")
	}
	e.Must("deck.auto_mode_set", map[string]any{"on": true}, nil)
	b.until("Today says auto mode is on", todayPanel+`?.innerText.includes('Auto mode is on')`)
	b.call("browser_press_key", map[string]any{"key": "Escape"})
	b.until("the calm island's mark of auto mode", islandEl+`?.querySelector('[data-island-auto]') && `+islandStill)
	b.shot("auto-mode-island")
	b.press(`[data-island-auto]`)
	e.Until("auto mode off", func() bool {
		var v struct{ Items []any }
		e.Must("deck.auto_mode_get", nil, &v)
		return len(v.Items) == 0
	})
	b.until("the mark gone", `!`+islandEl+`?.querySelector('[data-island-auto]')`)
}
