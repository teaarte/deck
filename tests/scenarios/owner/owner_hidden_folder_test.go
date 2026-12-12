package owner

import (
	"slices"
	"testing"

	"deck2/tests/harness"
)

// hiddenView is the layout of a device with the name of the folder of the modules taken off the home.
type hiddenView struct {
	Hidden string
	Cards  []harness.DeskCard
}

// TestTheHiddenFolderIsAReservedKey: the folder of the modules taken off the home is a key deck gives, so a folder
// the owner names More stays the owner's; a layout v0.4.2 stored with its More folder reads under the key (SCR-026).
func TestTheHiddenFolderIsAReservedKey(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Ok), harness.WithHome(t.TempDir()))
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.Project(name, harness.PlainManifest)
	}
	var v hiddenView
	e.Device("laptop").Must("deck.layout_get", map[string]any{"columns": 4}, &v)
	if v.Hidden == "" || v.Hidden == "More" {
		t.Fatalf("deck gives a key of its own for the folder of hidden modules: %q", v.Hidden)
	}
	key := v.Hidden
	e.Place("laptop", 4, harness.DeskCard{ID: "folder:More", X: 0, W: 1, H: 1}, harness.DeskCard{ID: "alpha", In: "More"},
		harness.DeskCard{ID: "folder:" + key, X: 1, W: 1, H: 1}, harness.DeskCard{ID: "beta", In: key},
		harness.DeskCard{ID: "gamma", X: 2, W: 1, H: 1})
	v = hiddenView{}
	e.Device("laptop").Must("deck.layout_get", map[string]any{"columns": 4}, &v)
	in := func(id string) string {
		i := slices.IndexFunc(v.Cards, func(c harness.DeskCard) bool { return c.ID == id })
		if i < 0 {
			return "none"
		}
		return v.Cards[i].In
	}
	if in("alpha") != "More" || in("beta") != key || in("folder:More") != "" || in("folder:"+key) != "" {
		t.Fatalf("the owner's More is a folder apart from the hidden one: %+v", v.Cards)
	}
	// A layout as v0.4.2 stored it, its hidden modules in the folder More.
	e.Place("laptop", 4, harness.DeskCard{ID: "folder:More", X: 0, W: 1, H: 1}, harness.DeskCard{ID: "alpha", In: "More"},
		harness.DeskCard{ID: "gamma", X: 2, W: 1, H: 1}, harness.DeskCard{ID: "beta", X: 1, W: 1, H: 1})
	e.Rewind(118)
	e = e.Restart()
	v = hiddenView{}
	e.Device("laptop").Must("deck.layout_get", map[string]any{"columns": 4}, &v)
	if in("alpha") != key || in("folder:"+key) != "" || in("folder:More") != "none" || in("beta") != "" {
		t.Fatalf("the update moves the More folder v0.4.2 stored to the key: %+v", v.Cards)
	}
}
