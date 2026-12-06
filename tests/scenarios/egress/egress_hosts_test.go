package egress

import (
	"slices"
	"testing"

	"deck2/tests/harness"
)

// TestAHostOfANetworkIsReadInLowerCase: a host a manifest names in capitals is read as the same host in lower case.
func TestAHostOfANetworkIsReadInLowerCase(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	_, tok := e.Token("terminal", "deck.*")
	e.As(tok).Call("deck.project_create", map[string]any{"name": "tools", "manifest": harness.ScriptManifest("collect", "", `, "rights": [{"right": "network", "what": ["HF.Co"], "why": "reads it"}]`)})
	if r := e.ProjectRow("tools").Rights; !slices.Equal(r, []string{"its programs reach hf.co and may send its data there"}) {
		t.Fatalf("HF.Co is the host hf.co: %v", r)
	}
}
