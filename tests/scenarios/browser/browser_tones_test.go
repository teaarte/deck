package browser

import (
	"testing"

	"deck2/tests/harness"
)

// tonesManifest is a module whose one screen lists a row of each tone, tags them by tone and counts them in a warn stat.
var tonesManifest = harness.Manifest(`{"collections": [{"name": "runs", "description": "Runs", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "status": {"type": "string"}}, "required": ["title"]}}],
  "screens": [{"name": "main", "title": "Runs", "blocks": [
    {"type": "list", "title": "Runs", "source": {"collection": "runs"}, "item": {"title": "title", "text": "status", "tone": "status"}},
    {"type": "table", "title": "Tags", "source": {"collection": "runs"}, "columns": [{"label": "Status", "bind": "status", "format": "tag", "tone": "status"}]},
    {"type": "stat", "title": "Runs", "source": {"collection": "runs"}, "tone": "'warn'", "compare": {"previous": "1"}}]}],
  "menu": ["main"]}`)

// tonedTheme sets the error and warn tones apart in each scheme.
const tonedTheme = `{"version": 1, "title": {"en": "Toned"}, "mood": "m",
  "light": {"tone-error": "#8a1c7c", "tone-warn": "#1f6f8b"}, "dark": {"tone-error": "#f2a0e0", "tone-warn": "#9fd8ea"}}`

// tagAndChange is the color of the tag of the error tone and of the warn stat's change.
const tagAndChange = `(() => { const tag = document.querySelector('[data-format="tag"][data-tone="error"]'), ch = document.querySelector('[data-stat-change]');
  return tag && ch ? getComputedStyle(tag).color + ' / ' + getComputedStyle(ch).color : '' })()`

// toneOf is the color of the icon of the row of a tone and the font size and weight of its title.
func toneOf(tone string) string {
	return `(() => { const row = document.querySelector('[data-item][data-tone="` + tone + `"]'); if (!row) return '';
  const icon = getComputedStyle(row.querySelector('[data-tone-icon]')), title = getComputedStyle(row.querySelector('p'));
  return icon.color + ' / ' + title.fontSize + ' ' + title.fontWeight })()`
}

// TestRealBrowserRowTonesWearTheTheme: a theme's tones colour an error row, an error tag and a warn stat's change in both
// schemes, the other tones keep deck's; a row's title is 14px at weight 600 (SCR-028, DSCR-024, DSCR-008).
func TestRealBrowserRowTonesWearTheTheme(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	e.Project("tones", tonesManifest)
	e.Must("deck.record_upsert", map[string]any{"project": "tones", "collection": "runs", "records": harness.Jsonl(
		map[string]any{"title": "broke", "status": "error"}, map[string]any{"title": "went", "status": "ok"},
		map[string]any{"title": "slow", "status": "warn"})}, nil)
	e.Must("deck.theme_save", map[string]any{"name": "toned", "text": tonedTheme}, nil)
	e.Must("deck.theme_use", map[string]any{"name": "toned"}, nil)

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1280, "height": 820})
	b.Open(e, "#/p/tones/main")
	for _, x := range []struct{ scheme, error, warn, ok string }{
		{"light", "rgb(138, 28, 124)", "rgb(31, 111, 139)", "rgb(1, 168, 77)"}, {"dark", "rgb(242, 160, 224)", "rgb(159, 216, 234)", "rgb(13, 215, 102)"},
	} {
		b.open(b.base + "/?theme=toned&scheme=" + x.scheme + "#/p/tones/main")
		b.until("the rows of each tone in "+x.scheme, `document.documentElement.dataset.mantineColorScheme === '`+x.scheme+`' && `+
			`document.querySelectorAll('[data-item][data-tone] [data-tone-icon]').length === 3`)
		if got, want := b.eval(toneOf("error")), x.error+" / 14px 600"; got != want {
			t.Fatalf("%s: the error row wears %q, not the theme's %q", x.scheme, got, want)
		}
		if got, want := b.eval(toneOf("ok")), x.ok+" / 14px 600"; got != want {
			t.Fatalf("%s: the ok row wears %q, not deck's %q", x.scheme, got, want)
		}
		if got, want := b.eval(tagAndChange), x.error+" / "+x.warn; got != want {
			t.Fatalf("%s: the error tag and the warn change wear %q, not the theme's %q", x.scheme, got, want)
		}
		b.shot("tones-" + x.scheme)
	}
}
