package egress

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestATestReachesNoAddressOnTheInternet: in a test, a connection to a public address no test stood up is refused
// before it dials, a stand-in on loopback is reached. spec: MDL-045
func TestATestReachesNoAddressOnTheInternet(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, nil).Lists("sk-good", "gpt-4.1")
	e := harness.New(t)
	var added struct{ Line string }
	e.Must("deck.connection_set", map[string]any{"name": "far", "api": "openai", "url": "https://93.184.215.14/v1", "key": "sk-x"}, &added)
	if !strings.Contains(added.Line, "a test reaches no address on the internet") {
		t.Fatalf("a public address no test stood up is refused: %q", added.Line)
	}
	e.Must("deck.connection_set", map[string]any{"name": "near", "api": "openai", "url": api.URL + "/v1", "key": "sk-good"}, &added)
	if added.Line != "Models it lists: 1" {
		t.Fatalf("a stand-in is reached: %q", added.Line)
	}
}
