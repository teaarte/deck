package providers

import (
	"testing"

	"deck2/tests/harness"
)

// TestATrialCallsAFreeOrLocalModelWithoutTheOwner: a trial whose model call reaches only free or local models needs
// no money and runs at once; the same call on a paid model waits for the owner (TestAModelCommandOfATrialWaitsForTheOwner).
func TestATrialCallsAFreeOrLocalModelWithoutTheOwner(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText(`{"verdict": "true", "confidence": 0.6}`)
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "ollama", "api": "openai", "url": api.URL + "/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "ollama", "model": "qwen", "kind": "text", "free": true}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"ollama/qwen"}}, nil)
	e.Project("films", harness.Declared(harness.ModelManifest))
	var tried struct{ Process int64 }
	e.Must("deck.command_try", map[string]any{"live": true, "only": true, "command": "films.factcheck", "input": map[string]any{"claim": "two"}}, &tried)
	if got := e.WaitState(tried.Process, "done", "error", "waiting:answer"); got.State != "done" || len(made(api)) != 1 {
		t.Fatalf("a trial's call of a free local model runs without the owner's yes: %+v, %d calls", got, len(made(api)))
	}
}
