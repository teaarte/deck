package egress

import (
	"strings"
	"testing"
	"time"

	"deck2/internal/egress"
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

// TestADeadAddressOfANameLeavesTimeForTheNext: a name whose first address drops packets reaches its next one within
// deck's one bound of a dial, not after a whole bound of its own. spec: MDL-045
func TestADeadAddressOfANameLeavesTimeForTheNext(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, nil).Lists("sk-good", "gpt-4.1")
	live := strings.TrimPrefix(api.URL, "http://")
	_, port, _ := strings.Cut(live, ":")
	egress.AsLocal(t, "dual.example", "192.0.2.1:"+port, live)
	e := harness.New(t)
	start := time.Now()
	var added struct{ Line string }
	e.Must("deck.connection_set", map[string]any{"name": "dual", "api": "openai", "url": "http://dual.example:" + port + "/v1", "key": "sk-good"}, &added)
	if took := time.Since(start); added.Line != "Models it lists: 1" || took > 8*time.Second {
		t.Fatalf("the live address is reached within the bound: %q after %s", added.Line, took)
	}
}
