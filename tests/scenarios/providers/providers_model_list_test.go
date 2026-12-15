package providers

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"deck2/internal/egress"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// keyAccount is the account of a key by its name as the Models settings read it.
func keyAccount(t *testing.T, e *harness.Env, name string) provider.Account {
	t.Helper()
	var list struct{ Accounts []provider.Account }
	e.Must("deck.models_list", map[string]any{}, &list)
	for _, a := range list.Accounts {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("no account %s: %+v", name, list.Accounts)
	return provider.Account{}
}

// TestAKeyIsCheckedOnAddByItsList: adding a key reads its list, a wrong key's reason on its card, a node's server
// through its node; Check reads it again, or says in words it cannot. spec: MDL-045, DMDL-029, SCR-034
func TestAKeyIsCheckedOnAddByItsList(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, nil).Lists("sk-good", "gpt-4.1", "gpt-4.1-mini")
	e := harness.New(t, harness.WithProvider(&harness.Fake{ProviderName: "claude-code"}))
	var added struct{ Line string }
	e.Must("deck.connection_set", map[string]any{"name": "wrong", "api": "openai", "url": api.URL + "/v1", "key": "sk-bad"}, &added)
	if a := keyAccount(t, e, "wrong"); a.Status != "error" || !strings.Contains(a.Line, "The key was refused") ||
		!strings.Contains(a.Error, "Incorrect API key provided") || !strings.Contains(added.Line, "The key was refused") {
		t.Fatalf("a wrong key fails on add with its reason on the card: %+v, add said %q", a, added.Line)
	}
	if h := e.WaitHealth("key:wrong", "error"); !strings.Contains(h.Error, "401") {
		t.Fatalf("Health shows the key refused: %+v", h)
	}
	e.Must("deck.connection_set", map[string]any{"name": "good", "api": "openai", "url": api.URL + "/v1", "key": "sk-good"}, &added)
	if a := keyAccount(t, e, "good"); a.Status != "" || !strings.Contains(a.Line, "Models it lists: 2") || added.Line != "Models it lists: 2" {
		t.Fatalf("a good key lists the fake's models on its card: %+v, add said %q", a, added.Line)
	}
	e.Must("deck.connection_set", map[string]any{"name": "wrong", "api": "openai", "url": api.URL + "/v1", "key": "sk-good"}, nil)
	if a := keyAccount(t, e, "wrong"); a.Status != "" || !strings.Contains(a.Line, "Models it lists: 2") {
		t.Fatalf("a key put right checks again on its save: %+v", a)
	}
	var checked struct{ Line string }
	e.Must("deck.provider_check", map[string]any{"provider": "good"}, &checked)
	if checked.Line != "Models it lists: 2" {
		t.Fatalf("Check of a key's account reads its list again: %+v", checked)
	}

	n := e.Node("Mac", api.URL)
	e.WaitHealth("node:Mac", "ok")
	e.Must("deck.connection_set", map[string]any{"name": "home", "api": "openai", "url": api.URL + "/v1", "key": "sk-good", "local": true, "node": "Mac"}, &added)
	if a := keyAccount(t, e, "home"); !strings.Contains(a.Line, "Models it lists: 2") {
		t.Fatalf("a server on a node lists through its node: %+v, add said %q", a, added.Line)
	}
	n.Stop()
	e.Must("deck.provider_check", map[string]any{"provider": "home"}, &checked)
	if !strings.Contains(checked.Line, "did not reach its list of models") {
		t.Fatalf("with its node away deck does not reach the server itself: %+v", checked)
	}

	var said map[string]any
	e.Must("deck.provider_check", map[string]any{"provider": "claude-code"}, &said)
	if line, _ := said["line"].(string); !strings.Contains(line, "Claude Code has no check of its own") || strings.Contains(line, "deck:") {
		t.Fatalf("Check of a login with no self-check says in words what it cannot check: %+v", said)
	}
	var ru map[string]any
	e.In("ru").Must("deck.provider_check", map[string]any{"provider": "claude-code"}, &ru)
	if line, _ := ru["line"].(string); line == said["line"] || line == "" {
		t.Fatalf("the line of Check reads in the owner's language: %+v", ru)
	}
}

// TestAKeyAListDoesNotNeedIsCheckedByItsPath: OpenRouter's key is checked by /key, another public list's by a first
// call. Not parallel: it stands openrouter.ai in for its test. spec: MDL-045, DMDL-029
func TestAKeyAListDoesNotNeedIsCheckedByItsPath(t *testing.T) {
	list := `{"data": [{"id": "free/one"}, {"id": "free/two"}]}`
	api := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = io.WriteString(w, list)
		case r.URL.Path == "/api/v1/key" && r.Header.Get("Authorization") == "Bearer sk-or-good":
			_, _ = io.WriteString(w, `{"data": {"label": "sk-or-..."}}`)
		case r.URL.Path == "/api/v1/key":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error": {"message": "User not found.", "code": 401}}`)
		default:
			http.NotFound(w, r)
		}
	})
	egress.AsLocal(t, "openrouter.ai", api.Listener.Addr().String())
	_, port, _ := strings.Cut(api.Listener.Addr().String(), ":")
	e := harness.New(t)
	var added struct{ Line string }
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "http://openrouter.ai:" + port + "/api/v1", "key": "sk-or-bad"}, &added)
	if a := keyAccount(t, e, "openrouter"); a.Status != "error" || !strings.Contains(added.Line, "The key was refused") || !strings.Contains(a.Error, "User not found") {
		t.Fatalf("a wrong OpenRouter key fails on add, though its list answers anyone: %+v, add said %q", a, added.Line)
	}
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "http://openrouter.ai:" + port + "/api/v1", "key": "sk-or-good"}, &added)
	if a := keyAccount(t, e, "openrouter"); a.Status != "" || added.Line != "Models it lists: 2" {
		t.Fatalf("a good OpenRouter key lists its models: %+v, add said %q", a, added.Line)
	}
	e.WaitHealth("key:openrouter", "ok")

	e.Must("deck.connection_set", map[string]any{"name": "open", "api": "openai", "url": api.URL + "/v1", "key": "sk-any"}, &added)
	if !strings.Contains(added.Line, "to anyone, so its key is checked by the first call") {
		t.Fatalf("a key a list does not need waits for the first call: %q", added.Line)
	}
	for _, r := range e.Health() {
		if r.Subject == "key:open" {
			t.Fatalf("a key no call checked is not ok in Health: %+v", r)
		}
	}
}

// TestAServicesOwnAPIIsNotCheckedByAList: a raw service lists no models, so neither its add nor its Check reads one
// nor marks its key. spec: MDL-045, DMDL-029
func TestAServicesOwnAPIIsNotCheckedByAList(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	e := harness.New(t)
	var added struct{ Line string }
	e.Must("deck.connection_set", map[string]any{"name": "svc", "api": "raw", "url": svc.URL + "/api", "key": "sk-svc"}, &added)
	var checked struct{ Line string }
	e.Must("deck.provider_check", map[string]any{"provider": "svc"}, &checked)
	for _, line := range []string{added.Line, checked.Line} {
		if !strings.Contains(line, "has no check of its own") {
			t.Fatalf("a raw service says it has no check of its own: add %q, check %q", added.Line, checked.Line)
		}
	}
	if seen := svc.Requests(); len(seen) != 0 {
		t.Fatalf("deck asked a raw service nothing to check it: %+v", seen)
	}
	for _, r := range e.Health() {
		if r.Subject == "key:svc" {
			t.Fatalf("a raw service's key is not judged by a list: %+v", r)
		}
	}
}

// TestAddAModelPicksFromTheProvidersList: Add a model offers the models its account lists, of the chosen kind, and
// leaves the id typed for a provider that lists none. spec: MDL-045, DMDL-029
func TestAddAModelPicksFromTheProvidersList(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, nil).Lists("sk-good", "gpt-4.1-mini", "gpt-4.1")
	bare := harness.NewModels(t, nil)
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openai", "api": "openai", "url": api.URL + "/v1", "key": "sk-good"}, nil)
	var added struct{ Line string }
	e.Must("deck.connection_set", map[string]any{"name": "bare", "api": "openai", "url": bare.URL + "/v1"}, &added)
	if !strings.Contains(added.Line, "It lists no models") {
		t.Fatalf("a provider with no list says its key waits for the first call: %q", added.Line)
	}
	if a := keyAccount(t, e, "bare"); a.Status != "" || !strings.HasPrefix(a.Line, "Not checked yet") {
		t.Fatalf("a provider with no list is not checked yet: %+v", a)
	}
	form := func(connection string) (choices map[string][]map[string]any) {
		t.Helper()
		var f struct {
			Choices map[string][]map[string]any `json:"choices"`
		}
		params, _ := json.Marshal(map[string]any{"connection": connection, "kind": "text"})
		for _, d := range e.Screen("", "settings", map[string]any{"params": string(params), "dialog": "model"}) {
			if strings.Contains(string(d["value"]), `"name":"deck.model_set"`) {
				_ = json.Unmarshal(d["value"], &f)
			}
		}
		return f.Choices
	}
	var offered []string
	for _, c := range form("openai")["model"] {
		offered = append(offered, c["value"].(string))
	}
	if !slices.Equal(offered, []string{"gpt-4.1", "gpt-4.1-mini"}) {
		t.Fatalf("Add a model offers the account's list: %v", offered)
	}
	if got, ok := form("bare")["model"]; ok {
		t.Fatalf("a provider with no list leaves the model's id typed: %v", got)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openai", "kind": "text", "model": offered[0]}, nil)
	var list struct {
		Models []struct{ Name, Model string }
	}
	e.Must("deck.models_list", map[string]any{}, &list)
	if !slices.ContainsFunc(list.Models, func(m struct{ Name, Model string }) bool { return m.Model == "gpt-4.1" }) {
		t.Fatalf("the model picked is added: %+v", list.Models)
	}
}
