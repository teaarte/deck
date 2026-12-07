package owner

import (
	"testing"

	"deck2/tests/harness"
)

// lightScreens are the most a whole read of each screen of deck may weigh on lightEnv, in bytes; schedule's carries
// the 10 KB of the HTML of its timeline and the 2 KB of its frame's signed buttons.
var lightScreens = map[string]int{"settings": 38_500, "files": 25_000, "spend": 10_000, "schedule": 18_000, "cockpit": 10_000}

// TestTheScreensOfDeckStayLight: a whole read of each screen of deck stays within its weight on a working week, the
// tabs not shown, the collapsed blocks, the pages and the light copies left out.
func TestTheScreensOfDeckStayLight(t *testing.T) {
	t.Parallel()
	e := harness.LightEnv(t)
	// weight is the size of deck.screen_get's answer, the collapsed blocks of the view read open as the owner opens them.
	weight := func(in map[string]any, v *harness.View) int {
		if in["state"] == nil {
			open := []string{}
			for _, b := range v.All() {
				if b.Fields["collapsed"] == true {
					open = append(open, b.ID)
				}
			}
			in["state"] = map[string]any{"open": open}
		}
		code, out := e.Call("deck.screen_get", in)
		if code != 200 {
			t.Fatalf("deck.screen_get %v: %d %s", in, code, out)
		}
		return len(out)
	}
	for screen, most := range lightScreens {
		size := weight(map[string]any{"screen": screen, "lang": "ru", "state": map[string]any{"open": []string{}}}, nil)
		t.Logf("%s: %d bytes", screen, size)
		if size > most {
			t.Errorf("a whole read of %s weighs %d bytes, more than %d", screen, size, most)
		}
	}
	code, out := e.Call("deck.widget_get", map[string]any{"widget": "chat", "lang": "ru"})
	if t.Logf("chat: %d bytes", len(out)); code != 200 || len(out) > 10_000 {
		t.Errorf("a read of deck's chat widget answers %d with %d bytes, at most 10000", code, len(out))
	}
	size := weight(map[string]any{"project": "notes", "screen": "main"}, e.Read("notes", "main", nil))
	if t.Logf("notes main: %d bytes", size); size > 15_000 {
		t.Errorf("a screen of a module with 200 records weighs %d bytes", size)
	}
}
