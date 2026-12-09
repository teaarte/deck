package providers

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deck2/tests/harness"
)

// TestAModelsCardShowsItsRecentRefusals: the journal of calls keeps the calls a free model refused for a limit, so its
// card counts each of them over the period, not only the pause in force, and they are no use of the model.
func TestAModelsCardShowsItsRecentRefusals(t *testing.T) {
	t.Parallel()
	// spec: MDL-049, DMDL-029
	var refuse atomic.Bool
	var reset atomic.Int64
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(_ int, _ map[string]any) (int, string, string) {
			if refuse.Load() {
				return 429, "application/json", fmt.Sprintf(`{"error": {"message": "Rate limit exceeded: free-models-per-day", "code": 429,
				  "metadata": {"headers": {"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "%d"}}}}`, reset.Load())
			}
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t, harness.WithClock())
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": api.URL + "/v1", "key": "k-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "f:free", "name": "free", "kind": "text", "free": true, "tpm": 8000}, nil)
	ask := func() int {
		t.Helper()
		code, _ := e.Call("deck.model_call", map[string]any{"model": "free", "kind": "text", "prompt": "hi"})
		return code
	}
	if code := ask(); code != 200 {
		t.Fatalf("the free model answers: %d", code)
	}
	reset.Store(e.Clock.Now().Add(time.Hour).UnixMilli())
	refuse.Store(true)
	for range 2 {
		if code := ask(); code == 200 {
			t.Fatal("the free model is refused for a limit")
		}
		e.Clock.Add(time.Minute)
	}
	refuse.Store(false)
	if code := ask(); code != 200 {
		t.Fatalf("the free model answers once its limit lets it: %d", code)
	}

	type limit struct {
		Refused   int64
		RefusedAt string `json:"refused_at"`
	}
	read := func(period string) (limit, int64, string) {
		t.Helper()
		var listed struct {
			Models []struct {
				Name  string
				Use   struct{ Calls int64 }
				Limit limit
			}
		}
		e.Must("deck.models_list", map[string]any{"period": period}, &listed)
		extra := map[string]any{}
		if period == "month" {
			extra["params"] = `{"period": "30 days"}`
		}
		card := ""
		for _, it := range e.AllModels(extra) {
			if it.Title == "free" {
				card = it.Text
			}
		}
		for _, m := range listed.Models {
			if m.Name == "free" {
				return m.Limit, m.Use.Calls, card
			}
		}
		t.Fatalf("models_list has the free model: %+v", listed)
		return limit{}, 0, ""
	}
	l, calls, card := read("week")
	if l.Refused != 2 || l.RefusedAt == "" || !strings.Contains(card, "refusals for a limit: 2, the last at ") {
		t.Fatalf("the card counts the refusals of the week: %+v %q", l, card)
	}
	if calls != 2 {
		t.Fatalf("a refused call is no use of the model: %d calls", calls)
	}
	e.Clock.Add(8 * 24 * time.Hour)
	if l, _, card := read("week"); l.Refused != 0 || strings.Contains(card, "refusals for a limit") {
		t.Fatalf("refusals older than the period are not counted: %+v %q", l, card)
	}
	if l, _, card := read("month"); l.Refused != 2 || !strings.Contains(card, "refusals for a limit: 2") {
		t.Fatalf("the month counts them: %+v %q", l, card)
	}
}
