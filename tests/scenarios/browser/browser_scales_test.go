package browser

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"deck2/schemas"
	"deck2/tests/harness"
)

// scalesProbe measures every visible Button, ActionIcon, CloseButton, Badge and field of a step against its control
// height, every drawn NamedIcon of a step against its size, and the stroke of a drawn icon.
const scalesProbe = `(() => { const steps = %s, icons = %s;
	const scale = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--mantine-scale'));
	const kinds = { Button: '.mantine-Button-root', ActionIcon: '.mantine-ActionIcon-root', CloseButton: '.mantine-CloseButton-root',
		Badge: '.mantine-Badge-root', Input: '.mantine-Input-input:not(textarea)' };
	const seen = {}, wrong = [];
	for (const [kind, sel] of Object.entries(kinds)) for (const el of document.querySelectorAll(sel)) {
		const sized = kind === 'Input' ? el.closest('.mantine-Input-wrapper') : el;
		const step = sized?.dataset.size;
		if (!el.offsetParent || !(step in steps)) continue;
		const h = el.getBoundingClientRect().height;
		seen[kind] = (seen[kind] ?? 0) + 1;
		if (Math.abs(h - steps[step] * scale) > 0.75) wrong.push(kind + ' ' + step + ' ' + h);
	}
	const iconWrong = [], iconSteps = {};
	for (const el of document.querySelectorAll('svg[data-icon][data-size], [data-icon-letter][data-size]')) {
		const step = el.dataset.size, r = el.getBoundingClientRect();
		if (!el.getClientRects().length || !(step in icons)) continue;
		iconSteps[step] = (iconSteps[step] ?? 0) + 1;
		if (Math.abs(r.width - icons[step] * scale) > 0.5 || Math.abs(r.height - icons[step] * scale) > 0.5) iconWrong.push(step + ' ' + r.width);
	}
	const drawn = document.querySelector('svg[data-icon]');
	return JSON.stringify({ scale, seen, wrong, iconWrong, iconSteps, stroke: drawn ? getComputedStyle(drawn).strokeWidth : '' }) })()`

type scalesSeen struct {
	Scale     float64        `json:"scale"`
	Seen      map[string]int `json:"seen"`
	Wrong     []string       `json:"wrong"`
	IconWrong []string       `json:"iconWrong"`
	IconSteps map[string]int `json:"iconSteps"`
	Stroke    string         `json:"stroke"`
}

// TestRealBrowserControlsShareOneHeight: a Button, an ActionIcon and a field of one size name stand one height, an icon
// of each step its size in the one stroke, and the Look's large font scales them all: DECK_REAL_BROWSER=1.
func TestRealBrowserControlsShareOneHeight(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	var catalog struct {
		Catalog struct {
			Scales struct {
				Control map[string]float64 `json:"control"`
				Icon    map[string]float64 `json:"icon"`
				Stroke  float64            `json:"stroke"`
			} `json:"scales"`
		} `json:"catalog"`
	}
	if err := json.Unmarshal(schemas.Theme, &catalog); err != nil {
		t.Fatal(err)
	}
	sc := catalog.Catalog.Scales
	steps, _ := json.Marshal(sc.Control)
	icons, _ := json.Marshal(sc.Icon)
	probe := fmt.Sprintf(scalesProbe, steps, icons)

	e := harness.New(t, harness.WithAgent(harness.WebNotesAgent()))
	notes := strings.Replace(harness.WebNotes, `{"type": "form", "title": "Score a title", "command": "score"}`,
		`{"type": "form", "title": "Score a title", "icon": "notes", "command": "score"}`, 1)
	e.Project("web", strings.Replace(notes, `"collections": [`, `"icon": "notes", "collections": [`, 1))
	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.Open(e, "#/p/web/main")
	ready := `document.querySelector('.mantine-Input-input') && document.querySelector('[data-chat-toggle]') && document.querySelector('svg[data-icon]')`
	chat := `[...document.querySelectorAll('[data-chat-send]')].some((x) => x.offsetParent)`
	open := func(what string) {
		t.Helper()
		b.until(what, ready)
		b.eval(`(` + chat + ` || document.querySelector('[data-chat-toggle]').click(), '')`)
		b.until(what+" with the chat open", chat)
	}
	open("a form, an icon and the chat's button")

	measure := func(font string) scalesSeen {
		t.Helper()
		var got scalesSeen
		if err := json.Unmarshal([]byte(b.eval(probe)), &got); err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"Button", "ActionIcon", "Input"} {
			if got.Seen[kind] == 0 {
				t.Fatalf("%s font: no %s of a step on the screen: %+v", font, kind, got)
			}
		}
		if got.IconSteps["sm"] == 0 || got.IconSteps["md"] == 0 {
			t.Fatalf("%s font: no drawn icon of the module's step and of a block title's: %+v", font, got)
		}
		if len(got.Wrong) > 0 || len(got.IconWrong) > 0 {
			t.Fatalf("%s font: parts off their step's height or icons off their size: %+v", font, got)
		}
		if s, want := got.Stroke, fmt.Sprint(sc.Stroke); s != want && s != want+"px" {
			t.Fatalf("%s font: an icon's stroke is %q, not the one %s", font, s, want)
		}
		t.Logf("%s font: %+v", font, got)
		return got
	}
	base := measure("default")
	b.shot("scales-default")

	b.eval(`(localStorage.setItem('deck-look', JSON.stringify({ ...JSON.parse(localStorage.getItem('deck-look') ?? '{}'), font: 'large' })), location.reload(), '')`)
	b.until("the screen in large text", `getComputedStyle(document.documentElement).getPropertyValue('--mantine-scale').trim() === '1.15'`)
	open("the screen in large text")
	large := measure("large")
	if math.Abs(large.Scale-base.Scale*1.15) > 0.001 {
		t.Fatalf("the large font scales by %.3f then %.3f", base.Scale, large.Scale)
	}
	b.shot("scales-large")
}
