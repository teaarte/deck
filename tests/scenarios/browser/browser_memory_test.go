package browser

import (
	"fmt"
	"testing"

	"deck2/internal/words"

	"deck2/tests/harness"
)

// TestRealBrowserMemoryTab opens Settings → Memory: one diagram of deck's block, its nodes linked by curves on a
// desktop and saying where they lead on a phone, the lessons behind their button, in English and in Russian.
func TestRealBrowserMemoryTab(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("shop", harness.TestManifest([]string{harness.AgentCommand("collect", "")}, nil))
	e.Must("deck.document_save", map[string]any{"name": "memory/likes-tea.md", "kind": "memory",
		"text": harness.Fact("likes-tea", "user", "The owner drinks tea")}, nil)
	e.Must("deck.document_save", map[string]any{"name": "memory/MEMORY.md", "kind": "memory", "text": "- [Tea](likes-tea.md) — mornings\n"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "shop", "name": "memory/site-waits.md", "kind": "memory",
		"text": "---\nname: site-waits\ndescription: The site answers after a minute\ntype: lesson\nsource: process:1\ncommand: collect\n---\n\nWait a minute.\n"}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/deck/settings?tab=Memory")
	b.until("the diagram of deck's own block", `document.querySelector('[data-diagram]') && !document.querySelector('iframe[data-custom]')`)
	b.until("sleep linked to what it feeds", `document.querySelector('[data-node="sleep"]') && Number(document.querySelector('[data-links]')?.dataset.links) >= 3`)
	b.until("sleep says its schedule in words", `document.querySelector('[data-node="sleep"]').innerText.includes('03:30')`)
	b.shot("memory-desktop")
	b.call("browser_resize", map[string]any{"width": 390, "height": 844})
	b.until("a node says where it leads on a phone", `[...document.querySelectorAll('[data-leads]')].some((x) => x.offsetParent !== null)`)
	b.shot("memory-phone")
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.press(`[data-dialog-open="lessons"]`)
	b.until("the lesson behind it", `[...document.querySelectorAll('[data-dialog="lessons"] [data-item]')].some((r) => r.innerText.includes('site-waits'))`)

	e.Must("deck.setting_set", map[string]any{"name": "language", "value": "ru"}, nil)
	b.Open(e, "#/deck/settings?tab=Memory")
	// The kinds of memory stand before the diagram of what feeds what.
	b.until("the diagram in Russian", fmt.Sprintf(`[...document.querySelectorAll('[data-diagram]')].some((d) => d.innerText.includes(%q))`, words.In("ru")["Own memory of the agents"]))
	b.shot("memory-desktop-ru")
}
