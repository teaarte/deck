package owner

import (
	"encoding/json"
	"testing"

	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestTheIslandNamesItsButtonsByRole: the island's widget gives Allow all and the mark of auto mode by role, labelled in
// the owner's language, so the client picks neither by its command. spec: DSCR-032, DSCR-003
func TestTheIslandNamesItsButtonsByRole(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	ru := words.In("ru")
	for _, c := range []struct{ lang, all, off string }{{"", "Allow all", "Turn off"}, {"ru", ru["Allow all"], ru["Turn off"]}} {
		var m struct {
			Nodes map[string]struct {
				Widget struct {
					Actions []map[string]any `json:"actions"`
				} `json:"widget"`
			} `json:"nodes"`
		}
		e.Must("deck.widget_get", map[string]any{"widget": "island", "lang": c.lang}, &m)
		byRole := map[string]map[string]any{}
		for _, a := range m.Nodes["root"].Widget.Actions {
			if r, _ := a["role"].(string); r != "" {
				byRole[r] = a
			}
		}
		all, off := byRole["all"], byRole["manual"]
		if all == nil || all["label"] != c.all || all["command"] != "deck.ask_answer" || all["primary"] != true || all["icon"] != "checks" {
			b, _ := json.Marshal(m.Nodes["root"].Widget.Actions)
			t.Fatalf("%q: Allow all is the button of role all, in the accent: %s", c.lang, b)
		}
		if off == nil || off["label"] != c.off || off["command"] != "deck.auto_mode_set" || off["icon"] != "bolt-off" {
			b, _ := json.Marshal(m.Nodes["root"].Widget.Actions)
			t.Fatalf("%q: the mark of auto mode turns it off by role manual: %s", c.lang, b)
		}
	}
}
