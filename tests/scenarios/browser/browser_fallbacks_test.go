package browser

import (
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserFallbacksAreTheChain: spec: MDL-044, DMDL-029. In deck's Fallbacks and in a module's Models tab a
// work's chain opens as its list in order, each model moved, removed or added, and the owner's save holds that order.
func TestRealBrowserFallbacksAreTheChain(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	for _, m := range []string{"qwen", "gemma", "mimo"} {
		e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": m, "kind": "text", "call_usd": 0.01}, nil)
	}
	e.Project("films", harness.ModelManifest)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "command": "factcheck", "models": []string{"openrouter/qwen", "openrouter/gemma"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"openrouter/qwen", "openrouter/gemma"}}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 1000})
	chain := `document.querySelector('[data-dialog="assign"] [data-chain]')`
	links := `[...` + chain + `.querySelectorAll('[data-chain-link]')].map((x) => x.dataset.chainLink).join(',')`
	link := func(name string) string { return chain + `.querySelector('[data-chain-link="` + name + `"]')` }
	submit := `(document.querySelector('[data-dialog="assign"] [data-submit]').click(), '')`

	// A module's Models tab: the card of its work opens its chain.
	b.Open(e, "#/p/films/settings?tab=Models")
	card := `[...document.querySelectorAll('[data-item]')].find((r) => r.innerText.includes('Fact check') && r.querySelector('[data-verb="fallbacks"]'))`
	b.until("the card of the module's work", card)
	b.eval(`(` + card + `.querySelector('[data-verb="fallbacks"]').click(), '')`)
	b.until("the module's chain as a list, in its order", chain+` && `+links+` === 'openrouter/qwen,openrouter/gemma'`)
	if got := b.eval(`!` + chain + `.querySelector('input[data-field="models"], [data-field="models"] .mantine-TagsInput-input') && !!` + link("openrouter/qwen") + `.querySelector('[data-chain-up]')?.disabled`); got != "true" {
		t.Fatalf("the chain is a list, not text, and its first does not move up: %s", got)
	}
	b.shot("fallbacks-module")
	b.eval(`(` + link("openrouter/qwen") + `.querySelector('[data-chain-down]').click(), '')`)
	b.until("a model moved down", links+` === 'openrouter/gemma,openrouter/qwen'`)
	b.eval(`(` + link("openrouter/qwen") + `.querySelector('[data-chain-remove]').click(), '')`)
	b.until("a model removed", links+` === 'openrouter/gemma'`)
	b.eval(`(` + chain + `.querySelector('[data-chain-add]').click(), '')`)
	option := `[...document.querySelectorAll('[role=option]')].find((o) => o.querySelector('[data-option]') && o.innerText.includes('mimo'))`
	b.until("the models to add", option)
	b.eval(`(` + option + `.click(), '')`)
	b.until("a model added last", links+` === 'openrouter/gemma,openrouter/mimo'`)
	b.eval(submit)
	e.Until("the module's chain saved in its order", func() bool {
		var m harness.ModelsOut
		e.Must("deck.models_list", map[string]any{"project": "films"}, &m)
		return slices.ContainsFunc(m.Assignments, func(a harness.AssignmentOut) bool {
			return a.Command == "factcheck" && slices.Equal(a.Models, []string{"openrouter/gemma", "openrouter/mimo"})
		})
	})

	// deck's Fallbacks: its works, each opening its chain.
	b.Open(e, "#/deck/settings?tab=Models&dialog=assign")
	work := `[...document.querySelectorAll('[data-dialog="assign"] [data-item]')].find((r) => r.querySelector('[data-verb="fallbacks"]') && r.innerText.includes('→'))`
	b.until("deck's works with their chains", work)
	b.eval(`(` + work + `.querySelector('[data-verb="fallbacks"]').click(), '')`)
	b.until("deck's chain as a list, in its order", chain+` && `+links+` === 'openrouter/qwen,openrouter/gemma'`)
	b.shot("fallbacks-deck")
	b.eval(`(` + link("openrouter/gemma") + `.querySelector('[data-chain-up]').click(), '')`)
	b.until("a model moved up", links+` === 'openrouter/gemma,openrouter/qwen'`)
	b.eval(submit)
	e.Until("deck's chain saved in its order", func() bool {
		return slices.Equal(e.Assigned("", "text"), []string{"openrouter/gemma", "openrouter/qwen"})
	})
}
