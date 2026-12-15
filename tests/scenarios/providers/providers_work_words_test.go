package providers

import (
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestDecksWorksAreSaidInWords: spec: MDL-044, SCR-034. Fallbacks names each work of deck by what it does, never by the
// id of its kind, and a service says it is reached directly, named by the work it serves, which it does not say again.
func TestDecksWorksAreSaidInWords(t *testing.T) {
	t.Parallel()
	e := harness.New(t)

	var m struct {
		Work []struct {
			Kind, Role, Title string
		}
		Accounts []struct {
			Name, Title, Line, Serves string
		}
	}
	e.Must("deck.models_list", nil, &m)
	var titles []string
	for _, w := range m.Work {
		if w.Kind == "default" {
			titles = append(titles, w.Title)
		}
	}
	if !slices.Contains(titles, "Search the web") || !slices.Contains(titles, "The look of cards") ||
		slices.ContainsFunc(titles, func(t string) bool { return t == "stt" || t == "widget" || t == "search" }) {
		t.Fatalf("deck's works are named by what they do: %q", titles)
	}
	for name, title := range map[string]string{"searxng": "Search the web", "whisper": "Speech to text"} {
		i := slices.IndexFunc(m.Accounts, func(a struct{ Name, Title, Line, Serves string }) bool { return a.Name == name })
		if i < 0 || m.Accounts[i].Title != title || m.Accounts[i].Serves != "" ||
			strings.Contains(m.Accounts[i].Line, "search") || !strings.Contains(m.Accounts[i].Line, "directly from deck") {
			t.Fatalf("a service says what it serves in words, its title once: %+v", m.Accounts)
		}
	}
}
