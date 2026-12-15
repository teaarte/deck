package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deck2/internal/health"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestAnAssignmentTakesItsFallbackWhileTheFirstIsDown: a new turn of a project starts on the first provider of
// its assignment, and on the next one while the first is red, waiting for a login or paused by a limit.
func TestAnAssignmentTakesItsFallbackWhileTheFirstIsDown(t *testing.T) {
	t.Parallel()
	main := &harness.Fake{Script: func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "main"} }}
	other := &harness.Fake{ProviderName: "other", Script: func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "other"} }}
	e := harness.New(t, harness.WithProvider(main, other))
	p := e.Project("plain", harness.Declared(harness.PlainManifest))
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "models": []string{"other", "fake"}}, nil)
	if got := e.WaitState(e.Run(p, "work"), "done"); !strings.Contains(string(got.Result), "other") {
		t.Fatalf("the first of the assignment of the project runs its commands: %s", got.Result)
	}
	health.Write(t.Context(), e.App.Store, health.Of{}, "provider:other", "paused", "the usage limit")
	if got := e.WaitState(e.Run(p, "work"), "done"); !strings.Contains(string(got.Result), "main") {
		t.Fatalf("a fallback takes the turn while the first is paused: %s", got.Result)
	}
	var m harness.ModelsOut
	e.Must("deck.models_list", nil, &m)
	for _, a := range m.Assignments {
		if a.Project == "plain" && a.Using != "fake" {
			t.Fatalf("the assignment says the fallback works: %+v", a)
		}
	}
	health.Write(t.Context(), e.App.Store, health.Of{}, "provider:other", "ok", "")
	if got := e.WaitState(e.Run(p, "work"), "done"); !strings.Contains(string(got.Result), "other") {
		t.Fatalf("back to the first once it is up: %s", got.Result)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "models": []string{}}, nil)
	if got := e.WaitState(e.Run(p, "work"), "done"); !strings.Contains(string(got.Result), "main") {
		t.Fatalf("without the assignment the main provider runs: %s", got.Result)
	}
	e.Refused("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "models": []string{"nobody"}}, 404, "no provider")
}

// modelScript is a script that posts a body to a path under DECK_MODELS, as a module calls a model, and returns
// what came back.
const modelScript = `import json, os, sys, urllib.request, urllib.error
inp = json.load(sys.stdin)
method = inp.get("method") or "POST"
body = None if method == "GET" else inp["form"].encode() if inp.get("form") else json.dumps(json.loads(inp["other"])).encode()
req = urllib.request.Request(os.environ["DECK_MODELS"] + "/" + inp["key"], data=body, method=method,
    headers={"Authorization": "Bearer " + os.environ["DECK_TOKEN"], "Content-Type": inp.get("type") or "application/json"})
if inp.get("use"):
    req.add_header("X-Deck-Model", inp["use"])
try:
    with urllib.request.urlopen(req, timeout=60) as r:
        status, text = r.status, r.read().decode()
except urllib.error.HTTPError as e:
    status, text = e.code, e.read().decode()
keys = [k for k, v in os.environ.items() if "sk-or" in v]
print(json.dumps({"status": status, "answer": text[:4000], "keys": keys}))
`

// picture is the body the films module sends for a picture, as its script builds it.
const picture = `{"model": "google/gemini-3.1-flash-lite-image", "messages": [{"role": "user", "content": "A medieval manuscript painter"}],
  "modalities": ["image", "text"], "image_config": {"aspect_ratio": "9:16"}}`

// TestAScriptCallsAModelThroughDeckWithoutItsKey: a script calls a model through DECK_MODELS without its key, deck
// keeps what OpenRouter says it cost; a connection takes no daily limit.
func TestAScriptCallsAModelThroughDeckWithoutItsKey(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.PictureAnswer(0.033631)
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-real"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image", "kind": "image", "name": "painter", "call_usd": 0.04}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["openrouter"], "why": "calls models"}]`)))
	e.SaveScript("films", "scripts/main.py", modelScript)
	for i := range 3 {
		got := e.WaitState(e.Start("films", "media", map[string]any{"key": "openrouter/chat/completions", "other": picture}), "done", "error")
		var out map[string]any
		if got.State != "done" || json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v", got)
		}
		if out["status"] != 200.0 || !strings.Contains(out["answer"].(string), "data:image/png;base64") || len(out["keys"].([]any)) != 0 {
			t.Fatalf("call %d reaches the model with the answer as it came and no key in the script: %v", i, out)
		}
	}
	calls := api.Calls()
	if len(calls) != 3 || calls[0].Auth != "Bearer sk-or-real" || calls[0].Model != "google/gemini-3.1-flash-lite-image" ||
		calls[0].Body["image_config"].(map[string]any)["aspect_ratio"] != "9:16" {
		t.Fatalf("deck put in the key and passed the body on: %+v", calls)
	}
	var spend []harness.SpendRow
	e.ModelCalls("films", 0, &spend)
	if len(spend) != 3 || spend[0].Provider != "painter" || spend[0].Model != "google/gemini-3.1-flash-lite-image" || spend[0].Command != "media" ||
		spend[0].Process == 0 || spend[0].Cost == nil || *spend[0].Cost != 0.033631 {
		t.Fatalf("each call is in the journal of model calls with what OpenRouter said it cost: %+v", spend)
	}
	e.Refused("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "daily_usd": 1}, 422, "daily_usd")
}

// TestAnAgentTurnReachesOnlyTheModelOfItsTurn: a turn of an ACP agent calls its model through deck's proxy, which
// sends every call to the model the turn started on, whatever model the agent names, priced by that model.
func TestAnAgentTurnReachesOnlyTheModelOfItsTurn(t *testing.T) {
	t.Parallel()
	f := harness.NewACP(t)
	llm := harness.NewModels(t, nil).Chat(func(int, harness.ChatRequest) harness.ChatReply { return harness.TextReply("ok") })
	f.StreamText(4, harness.AcpStream(harness.AcpInit, `{"reply": "session/new", "result": {"sessionId": "s-1"}}`, `{"reply": "session/prompt"}`,
		`{"model": {"model": "pricier-model", "messages": [{"role": "user", "content": "hi"}]}}`,
		`{"mcp": {"tool": "result_submit", "arguments": {"result": {"color": "blue"}}}}`, `{"end": "end_turn"}`))
	f.StreamText(5, harness.AcpStream(harness.AcpInit, `{"reply": "session/new", "result": {"sessionId": "s-2"}}`, `{"reply": "session/prompt"}`, harness.AcpModel,
		`{"fail": {"code": -32603, "message": "Internal error: turn failed"}}`))
	e := harness.New(t, harness.WithACP(f, llm))
	e.Must("deck.model_set", map[string]any{"connection": "acp", "model": "m", "name": "acp", "input_usd": 1000, "output_usd": 2000}, nil)
	p := e.AcpProject("paint", harness.ColorManifest)
	if got := e.WaitState(e.Run(p, "work"), "done", "error"); got.State != "done" {
		t.Fatalf("the first turn runs: %+v", got)
	}
	reqs := llm.Chats()
	if last := reqs[len(reqs)-1]; last.Model != "m" {
		t.Fatalf("an agent reaches only the model of its turn: %+v", last)
	}
	var spend []harness.SpendRow
	e.ModelCalls("paint", 0, &spend)
	if len(spend) != 1 || spend[0].Cost == nil || math.Abs(*spend[0].Cost-0.12) > 1e-9 {
		t.Fatalf("a turn is priced by its model, 100 tokens in and 10 out: %+v", spend)
	}
}

// TestAScriptCallsARoleAndAFallbackTakesARefusal: @tts goes to the first model assigned, past a 429 to the next, priced
// per call; a role reaches only the paths of model calls.
func TestAScriptCallsARoleAndAFallbackTakesARefusal(t *testing.T) {
	t.Parallel()
	busy := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/audio/speech": func(int, map[string]any) (int, string, string) {
			return 429, "application/json", `{"error": "rate limited"}`
		},
	})
	spare := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/audio/speech": func(int, map[string]any) (int, string, string) { return 200, "audio/mpeg", "ID3-voice" },
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "busy", "api": "openai", "url": busy.URL + "/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "spare", "api": "openai", "url": spare.URL + "/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "busy", "model": "voice-1", "kind": "tts", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "spare", "model": "voice-2", "kind": "tts", "call_usd": 0.02}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "tts", "models": []string{"busy/voice-1", "spare/voice-2"}}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("voice", "", `, "rights": [{"right": "money", "what": ["@tts", "spare"], "why": "calls models"}]`)))
	e.SaveScript("films", "scripts/main.py", modelScript)
	speech := `{"model": "@tts", "input": "Knights against snails", "voice": "alloy", "response_format": "mp3"}`
	got := e.WaitState(e.Start("films", "voice", map[string]any{"key": "@/audio/speech", "other": speech}), "done", "error")
	var out map[string]any
	if json.Unmarshal(got.Result, &out) != nil || out["status"] != 200.0 || out["answer"] != "ID3-voice" {
		t.Fatalf("the fallback answers after the refusal of the first: %+v", got)
	}
	if b, s := busy.Calls(), spare.Calls(); len(b) != 1 || b[0].Model != "voice-1" || len(s) != 1 || s[0].Model != "voice-2" || s[0].Body["voice"] != "alloy" {
		t.Fatalf("each model got the body with its own name in place of the role: %+v %+v", b, s)
	}
	var spend []harness.SpendRow
	e.ModelCalls("films", 0, &spend)
	if len(spend) != 1 || spend[0].Provider != "spare/voice-2" || spend[0].Cost == nil || *spend[0].Cost != 0.02 {
		t.Fatalf("the call is counted on the model that made it, by its price per call: %+v", spend)
	}

	got = e.WaitState(e.Start("films", "voice", map[string]any{"key": "@/files", "other": `{"model": "@tts"}`}), "done", "error")
	if json.Unmarshal(got.Result, &out) != nil || out["status"] != 403.0 || !strings.Contains(out["answer"].(string), "not a call of a model") {
		t.Fatalf("a role reaches only the paths of model calls, not the rest of the connection behind it: %+v", got)
	}
	got = e.WaitState(e.Start("films", "voice", map[string]any{"key": "spare/images/generations", "other": `{"model": "@image"}`}), "done", "error")
	if json.Unmarshal(got.Result, &out) != nil || out["status"] != 422.0 || !strings.Contains(out["answer"].(string), "no model is assigned to image") {
		t.Fatalf("a role nothing is assigned to is refused with what to do: %+v", got)
	}
}

// TestAModelTakesItsPriceAndKindFromTheCatalogOfItsConnection: a model added without a price takes the one OpenRouter
// lists and its kind, video too; free is kept when left out, false clears it, a zero of a model making more than text is no proof.
func TestAModelTakesItsPriceAndKindFromTheCatalogOfItsConnection(t *testing.T) {
	t.Parallel()
	catalog := `{"data": [{"id": "google/gemini-3.1-flash-lite-image", "pricing": {"prompt": "0.0000003", "completion": "0.0000025", "request": "0", "image": "0.00003"},
	  "architecture": {"input_modalities": ["text", "image"], "output_modalities": ["image", "text"]}},
	  {"id": "qwen/qwen3.8-27b:free", "pricing": {"prompt": "0", "completion": "0"}, "architecture": {"output_modalities": ["text"]}},
	  {"id": "google/lyria-3-pro-preview", "pricing": {"prompt": "0", "completion": "0"}, "architecture": {"output_modalities": ["text", "audio"]}},
	  {"id": "alibaba/wan-2.6", "pricing": {"prompt": "0", "completion": "0"}, "architecture": {"input_modalities": ["text", "image"], "output_modalities": ["video"]}},
	  {"id": "nvidia/nemotron-3:free", "architecture": {"output_modalities": ["text"]}}]}`
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/models": func(int, map[string]any) (int, string, string) { return 200, "application/json", catalog },
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-new"}, nil)
	var m struct {
		Name      string
		Kind      string
		InputUSD  float64 `json:"input_usd"`
		OutputUSD float64 `json:"output_usd"`
		Free      bool
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image"}, &m)
	if m.Name != "openrouter/google/gemini-3.1-flash-lite-image" || m.Kind != "image" || math.Abs(m.InputUSD-0.3) > 1e-9 || math.Abs(m.OutputUSD-2.5) > 1e-9 || m.Free {
		t.Fatalf("the price per million tokens and the kind come from the catalog: %+v", m)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen/qwen3.8-27b:free", "name": "qwen"}, &m)
	if m.Kind != "text" || !m.Free {
		t.Fatalf("a model the catalog lists at zero is free: %+v", m)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/lyria-3-pro-preview", "name": "lyria"}, &m)
	if m.Free {
		t.Fatalf("a zero in tokens is no price of a song: a model making more than text is free only when the catalog says so: %+v", m)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "alibaba/wan-2.6", "name": "wan"}, &m)
	if m.Kind != "video" || m.Free {
		t.Fatalf("a model of the catalog making video makes video and is not free on a zero: %+v", m)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "nvidia/nemotron-3:free", "name": "nemotron"}, &m)
	if !m.Free {
		t.Fatalf("a model whose id ends in :free is free though the catalog lists no price: %+v", m)
	}
	// One read of the add goes without the key: whether the list needs it.
	keyed := slices.DeleteFunc(api.ListReads(), func(c harness.ModelCall) bool { return c.Auth == "" })
	if len(keyed) != 6 || keyed[0].Auth != "Bearer sk-or-new" {
		t.Fatalf("the key given with the connection is kept and used: %+v", api.ListReads())
	}
	if _, err := os.Stat(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Keys(1), "openrouter")); err != nil {
		t.Fatalf("the key of a connection is kept apart from the secrets of modules: %v", err)
	}
	m.InputUSD = 0
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen/qwen3.8-27b:free", "name": "qwen", "kind": "text"}, &m)
	if !m.Free || math.Abs(m.InputUSD) > 1e-9 {
		t.Fatalf("a model changed without free or a price keeps them: %+v", m)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen/qwen3.8-27b:free", "name": "qwen", "free": false}, &m)
	if m.Free {
		t.Fatalf("free false makes a model paid again: %+v", m)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen/qwen3.8-27b:free", "name": "qwen", "free": true}, &m)
}

// TestAModuleCallsOnlyTheModelsTheOwnerGranted: a project calls models only through what its manifest names; a new
// name waits for the owner's button, and a draft calls only a model that is free on this machine.
func TestAModuleCallsOnlyTheModelsTheOwnerGranted(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "ollama", "api": "openai", "url": api.URL + "/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "ollama", "model": "qwen", "kind": "text", "free": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	call := func(project, path string) map[string]any {
		got := e.WaitState(e.Start(project, "media", map[string]any{"key": path, "other": `{"model": "qwen", "messages": []}`}), "done", "error")
		var out map[string]any
		if json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v", got)
		}
		return out
	}
	e.Project("plain", harness.Declared(harness.ScriptManifest("media", "", "")))
	e.SaveScript("plain", "scripts/main.py", modelScript)
	if out := call("plain", "openrouter/chat/completions"); out["status"] != 403.0 || !strings.Contains(out["answer"].(string), "does not declare the right money on openrouter") {
		t.Fatalf("a call through a connection the manifest does not name is refused with what to do: %v", out)
	}
	_, tok := e.Token("terminal", "deck.*")
	var w struct{ Ungranted []string }
	code, raw := e.As(tok).Call("deck.manifest_save", map[string]any{"project": "plain", "manifest": harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["openrouter"], "why": "calls models"}]`)})
	if code != 200 || json.Unmarshal(raw, &w) != nil || !slices.Contains(w.Ungranted, "it spends money through openrouter") {
		t.Fatalf("a new connection for models is declared and waits for the owner's grant: %d %s", code, raw)
	}
	if out := call("plain", "openrouter/chat/completions"); out["status"] != 403.0 {
		t.Fatalf("a declared connection the owner has not granted is refused to a script: %v", out)
	}
	e.Grant("plain", "money", "openrouter")
	if out := call("plain", "openrouter/chat/completions"); out["status"] != 200.0 {
		t.Fatalf("once granted the call goes: %v", out)
	}

	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "draft", "manifest": harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["openrouter", "ollama"], "why": "calls models"}]`)}); code != 200 {
		t.Fatalf("project_create: %d %s", code, out)
	}
	e.SaveScript("draft", "scripts/main.py", modelScript)
	before := len(api.Calls())
	if out := call("draft", "openrouter/chat/completions"); out["status"] != 403.0 || !strings.Contains(out["answer"].(string), "only to the free models") || len(api.Calls()) != before {
		t.Fatalf("a draft's call of a paid model is refused with what to do: %v", out)
	}
	if out := call("draft", "ollama/chat/completions"); out["status"] != 200.0 || len(api.Calls()) != before+1 {
		t.Fatalf("a draft's call of a free model on the owner's machine goes: %v", out)
	}
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "paid", "kind": "text", "call_usd": 0.1}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"ollama/qwen", "openrouter/paid"}}, nil)
	e.Must("deck.manifest_save", map[string]any{"project": "draft", "manifest": harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["@text"], "why": "calls models"}]`)}, nil)
	got := e.WaitState(e.Start("draft", "media", map[string]any{"key": "@/chat/completions", "other": `{"model": "@text", "messages": []}`}), "done", "error")
	var out map[string]any
	if json.Unmarshal(got.Result, &out) != nil || out["status"] != 403.0 || len(api.Calls()) != before+1 {
		t.Fatalf("a draft's call that may fall back to a paid model is refused: %+v", got)
	}
}

// TestAModuleCallsOnlyTheModelsOfDecksSettings: a call names a model the owner added (body, form, Google's path or
// X-Deck-Model) on a path of a model call; any other model or path is refused with what to do.
func TestAModuleCallsOnlyTheModelsOfDecksSettings(t *testing.T) {
	t.Parallel()
	ok := func(int, map[string]any) (int, string, string) {
		return 200, "application/json", harness.ChatText("hi")
	}
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": ok, "/v1/images/edits": ok, "/v1/key": ok, "/v1/models/gemma:generateContent": ok, "/svc/v1/generate": ok,
		"/v1/models/other:generateContent": ok, "/v1/videos/job-1": ok,
		"/v1/videos": func(int, map[string]any) (int, string, string) { return 200, "application/json", `{"id": "job-1"}` },
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "gemini", "api": "google", "url": api.URL + "/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "svc", "api": "raw", "url": api.URL + "/svc"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "painter", "kind": "image", "call_usd": 0.02}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "veo", "kind": "video", "call_usd": 0.5}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "gemini", "model": "gemma", "kind": "text", "call_usd": 0.03}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "svc", "model": "track", "kind": "text", "name": "svc-track", "call_usd": 0.05}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["openrouter", "gemini", "svc"], "why": "calls models"}]`)))
	e.SaveScript("films", "scripts/main.py", modelScript)
	call := func(in map[string]any) map[string]any {
		got := e.WaitState(e.Start("films", "media", in), "done", "error")
		var out map[string]any
		if json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v", got)
		}
		return out
	}
	form := "--b\r\nContent-Disposition: form-data; name=\"model\"\r\n\r\npainter\r\n--b\r\nContent-Disposition: form-data; name=\"prompt\"\r\n\r\nthe same knight\r\n--b--\r\n"
	for _, in := range []map[string]any{
		{"key": "openrouter/chat/completions", "other": `{"model": "qwen", "messages": []}`},
		{"key": "openrouter/images/edits", "form": form, "type": "multipart/form-data; boundary=b"},
		{"key": "gemini/models/gemma:generateContent", "other": `{"contents": []}`},
		{"key": "svc/v1/generate", "other": `{"prompt": "calm piano"}`, "use": "track"},
		{"key": "openrouter/videos", "other": `{"model": "veo", "prompt": "a knight"}`},
		{"key": "openrouter/videos/job-1", "method": "GET"},
	} {
		if out := call(in); out["status"] != 200.0 {
			t.Fatalf("a model of deck's settings is called: %v %v", in, out)
		}
	}
	before := len(api.Calls())
	twice := strings.Replace(form, "--b--", "--b\r\nContent-Disposition: form-data; name=\"model\"\r\n\r\nanthropic/claude-opus\r\n--b--", 1)
	for _, c := range []struct {
		in   map[string]any
		says string
	}{
		{map[string]any{"key": "openrouter/chat/completions", "other": `{"model": "anthropic/claude-opus", "messages": []}`}, "not in deck's settings"},
		{map[string]any{"key": "openrouter/key", "method": "GET"}, "not a call of a model"},
		{map[string]any{"key": "gemini/models/other:generateContent", "other": `{"contents": []}`}, "not in deck's settings"},
		{map[string]any{"key": "svc/v1/generate", "other": `{"prompt": "calm piano"}`}, "not in deck's settings"},
		{map[string]any{"key": "svc/v1/generate", "other": `{"prompt": "calm piano"}`, "use": "qwen"}, "not in deck's settings"},
		{map[string]any{"key": "openrouter/chat/completions", "other": `{"model": "anthropic/claude-opus", "MODEL": "qwen", "messages": []}`}, "not MODEL"},
		{map[string]any{"key": "openrouter/chat/completions", "other": `{"model": ["qwen"], "messages": []}`}, "a string"},
		{map[string]any{"key": "gemini/models/other:generateContent", "other": `{"model": "gemma", "contents": []}`}, "two models"},
		{map[string]any{"key": "openrouter/key", "method": "GET", "use": "qwen"}, "not a call of a model"},
		{map[string]any{"key": "openrouter/chat/completions", "other": `{"messages": []}`, "use": "qwen"}, "raw service"},
		{map[string]any{"key": "openrouter/chat/completions", "other": `{"model": "qwen", "models": ["anthropic/claude-opus"], "messages": []}`}, "models"},
		{map[string]any{"key": "openrouter/images/edits", "form": twice, "type": "multipart/form-data; boundary=b"}, "once"},
		{map[string]any{"key": "openrouter/chat/completions", "other": `{"model": "qwen", "Model": "anthropic/claude-opus", "messages": []}`}, "not Model"},
		{map[string]any{"key": "gemini/models/gemma:x/%2E%2E/%2E%2E/models/other:generateContent", "other": `{"contents": []}`}, ". or .."},
		{map[string]any{"key": "openrouter/files", "other": `{"model": "qwen", "purpose": "batch"}`}, "not a call of a model"},
		{map[string]any{"key": "openrouter/chat/completions", "method": "DELETE", "other": `{"model": "qwen"}`}, "not a call of a model"},
		{map[string]any{"key": "openrouter/videos/job-1", "method": "DELETE", "other": `{}`}, "not a call of a model"},
	} {
		if out := call(c.in); out["status"] != 403.0 || !strings.Contains(out["answer"].(string), c.says) {
			t.Fatalf("a request past the models of deck's settings is refused with what to do: %v %v", c.in, out)
		}
	}
	calls := api.Calls()
	if len(calls) != before {
		t.Fatalf("a refused call reaches no API: %+v", calls[before:])
	}
	for _, c := range calls {
		if c.Header != "" {
			t.Fatalf("X-Deck-Model stays with deck: %+v", c)
		}
	}
	if out := call(map[string]any{"key": "@/chat/completions", "other": `{"model": "@search", "messages": []}`}); out["status"] != 422.0 ||
		!strings.Contains(out["answer"].(string), "web search of agents") {
		t.Fatalf("@search is not a model to call: %v", out)
	}
	e.Refused("deck.model_request", map[string]any{"connection": "openrouter", "path": "chat/completions",
		"body": `{"model": "qwen", "messages": []}`}, 404, "model_request")
	var spend []harness.SpendRow
	e.ModelCalls("films", 0, &spend)
	got := map[string]float64{}
	for _, s := range spend {
		if s.Cost != nil {
			got[s.Provider] += *s.Cost
		}
	}
	if len(spend) != 6 || got["openrouter/veo"] != 0.5 || got["openrouter/qwen"] != 0.01 || got["openrouter/painter"] != 0.02 || got["gemini/gemma"] != 0.03 || got["svc-track"] != 0.05 {
		t.Fatalf("each call is counted on its model of deck's settings: %+v", spend)
	}
	e.Project("plain", harness.Declared(harness.PlainManifest))
	var models []string
	for _, r := range harness.BlockData[[]harness.ScreenRow](t, e.ScreenBlock("films", "settings", "Model calls", nil)["rows"]) {
		models = append(models, fmt.Sprint(r.Cells[1]))
	}
	slices.Sort(models)
	if !slices.Equal(models, []string{"gemini/gemma", "openrouter", "openrouter/painter", "openrouter/qwen", "openrouter/veo", "svc-track"}) {
		t.Fatalf("the settings of a module show the models its scripts called, a poll of a job on its connection: %v", models)
	}
	var ps []struct {
		Name   string
		Models []string
	}
	e.Must("deck.projects_list", nil, &ps)
	for _, p := range ps {
		if p.Name == "films" && !slices.Equal(p.Models, []string{"openrouter", "gemini", "svc"}) {
			t.Fatalf("the project says what it may call: %+v", p)
		}
	}
	if calls := e.Read("plain", "settings", nil).Find("Model calls"); calls != nil {
		t.Fatalf("only the module's own calls, none of another: %v", calls.Rows())
	}
}

// TestAModuleDoesNotHoldTheKeyOfAConnection: a module that names $secret.openrouter gets no key of the connection
// openrouter, by a header or by auth: the name is of its own secrets, not set until the owner sets it for the module.
func TestAModuleDoesNotHoldTheKeyOfAConnection(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{}`) })
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": svc.URL + "/api/v1", "key": "sk-or"}, nil)
	tool := fmt.Sprintf(`, "tools": {"http": [{"name": "image", "description": "A picture.", "method": "POST",
	  "url": "%[1]s/api/v1/chat/completions", "auth": {"type": "secret", "secret": "openrouter"}, "input": {"type": "object"}},
	  {"name": "header", "description": "A picture.", "method": "POST",
	  "url": "%[1]s/api/v1/chat/completions", "headers": {"Authorization": "Bearer $secret.openrouter"}, "input": {"type": "object"}}]}`, svc.URL)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "", tool)))
	var m struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "films"}, &m)
	if len(m.Warnings) != 0 {
		t.Fatalf("a module may name any secret of its own: %+v", m)
	}
	for _, name := range []string{"films.image", "films.header"} {
		if code, out := e.Call(name, map[string]any{}); code == 200 || !strings.Contains(string(out), `secret "openrouter" of films is not set`) {
			t.Fatalf("%s gets no key of the connection: %d %s", name, code, out)
		}
	}
	if n := len(svc.To("/api/v1/chat")); n != 0 {
		t.Fatalf("nothing left deck: %d requests", n)
	}
	e.WaitHealth("secret:films.openrouter", "error")
}

// TestAModuleProposesAModelAndTheOwnerAddsItWithOneButton: an agent of a module that needs a model deck lacks calls
// deck.model_set; its turn waits for the owner, and the owner's yes adds the model.
func TestAModuleProposesAModelAndTheOwnerAddsItWithOneButton(t *testing.T) {
	t.Parallel()
	var said string
	var bad bool
	turns := 0
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if turns++; turns == 1 {
			said, bad = c.Tool(ctx, "model_set", map[string]any{"connection": "openrouter", "model": "google/lyria-3-pro-preview", "name": "lyria", "kind": "music", "call_usd": 0.08})
		}
		return provider.Result{Text: "proposed"}
	}))

	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	p := e.Project("films", harness.Declared(harness.PlainManifest))
	id := e.Run(p, "work")
	e.WaitState(id, "waiting:answer")
	var m harness.ModelsOut
	e.Must("deck.models_list", nil, &m)
	lyria := func() bool {
		for _, x := range m.Models {
			if x.Name == "lyria" {
				return true
			}
		}
		return false
	}
	if lyria() {
		t.Fatalf("no model before the owner's yes: %+v", m.Models)
	}
	var ask int64
	for _, a := range e.Asks() {
		if a.Kind == "call" && strings.Contains(a.Text, "model_set") {
			ask = a.ID
		}
	}
	if ask == 0 {
		t.Fatalf("the owner has the proposal to answer: %+v", e.Asks())
	}
	e.Answer(ask, "allow")
	if got := e.WaitState(id, "done"); got.State != "done" || bad {
		t.Fatalf("the agent goes on once the owner answered: %v %s", bad, said)
	}
	e.Must("deck.models_list", nil, &m)
	if !lyria() {
		t.Fatalf("the owner's yes adds the model: %+v", m.Models)
	}
}

// TestTheSettingsOfAModuleShowTheModelsOfItsWork: the settings of a project list the models assigned to its kinds of
// work and commands, the one at work now first in mind, and only its own.
func TestTheSettingsOfAModuleShowTheModelsOfItsWork(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "media", "api": "openai", "url": "http://127.0.0.1:9/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "media", "model": "klein", "name": "local-image", "kind": "image", "free": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "media", "model": "cloud", "name": "cloud-image", "kind": "image", "call_usd": 0.03}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["@image"], "why": "calls models"}]`)))
	e.Project("plain", harness.Declared(harness.PlainManifest))
	e.Must("deck.assignment_set", map[string]any{"role": "image", "project": "films", "models": []string{"local-image", "cloud-image"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "project": "plain", "models": []string{"cloud-image"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "models": []string{"cloud-image"}}, nil)
	e.Project("pics", harness.Declared(harness.ScriptManifest("media", "", `, "rights": [{"right": "money", "what": ["@image"], "why": "calls models"}]`)))
	cards := func(project string) []harness.ListItem {
		return harness.BlockData[[]harness.ListItem](t, e.ScreenBlock(project, "settings", "Models", nil)["items"])
	}
	line := func(c harness.ListItem) string { return c.Title + " " + c.Text + " · " + c.Meta }
	pics := cards("pics")
	if len(pics) != 2 || line(pics[1]) != "image cloud-image · $0.03 a call · default" {
		t.Fatalf("a kind of work on the model deck's settings give everywhere is the default, not the module's own: %+v", pics)
	}
	rows := cards("films")
	if len(rows) != 2 || rows[0].Title != "Publish" || rows[0].Meta != "default" || line(rows[1]) != "image local-image → cloud-image · free · chosen here" {
		t.Fatalf("the settings of a module show the models of its commands and scripts and only its own: %+v", rows)
	}
	rows = rows[1:]
	plain := cards("plain")
	if len(plain) != 1 || plain[0].Title != "Work" || plain[0].Meta != "default" || plain[0].Text == "" {
		t.Fatalf("a command runs on a model, the default one when the module picked none: %+v", plain)
	}
	pick := harness.Verb(t, rows[0].Actions, "model")
	if fmt.Sprint(pick["options"]) != "[local-image cloud-image]" || fmt.Sprint(pick["groups"]) != "[media · free media · paid]" {
		t.Fatalf("the model is picked from the models of its kind, the free ones of a provider first, each group saying so: %v", pick)
	}
	params := pick["params"].(map[string]any)
	params["model"] = "cloud-image"
	e.Must(pick["command"].(string), params, nil)
	rows = cards("films")[1:]
	var list harness.ModelsOut
	e.Must("deck.models_list", map[string]any{"project": "films"}, &list)
	if line(rows[0]) != "image cloud-image → local-image · $0.03 a call · chosen here" || fmt.Sprint(list.Assignments[0].Models) != "[cloud-image local-image]" {
		t.Fatalf("a picked model goes first and the one before stays its fallback, the card saying the chain: %v %+v", line(rows[0]), list.Assignments)
	}
	back := slices.IndexFunc(rows[0].Actions, func(a map[string]any) bool { return a["label"] == "Use the default" })
	if back < 0 {
		t.Fatalf("a work of its own model goes back to the default by one press: %+v", rows[0].Actions)
	}
	e.Must(rows[0].Actions[back]["command"].(string), rows[0].Actions[back]["params"], nil)
	if rows = cards("films")[1:]; line(rows[0]) != "image cloud-image · $0.03 a call · default" {
		t.Fatalf("back to the default, the work runs on the one deck's settings give: %v", line(rows[0]))
	}
}

// TestAModuleScriptReadsTheModelsOfDeck: a script of a module reads the models of deck and their assignments to the
// workspace and its own project, without the secrets connections keep their keys in.
func TestAModuleScriptReadsTheModelsOfDeck(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1", "key": "sk-or-hidden"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "painter", "kind": "image", "call_usd": 0.02}, nil)
	e.Project("films", harness.Declared(harness.ScriptManifest("media", "", "")))
	e.Project("plain", harness.Declared(harness.PlainManifest))
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"openrouter/qwen"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "project": "films", "models": []string{"openrouter/painter"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "project": "plain", "models": []string{"openrouter/painter"}}, nil)
	e.SaveScript("films", "scripts/main.py", harness.PythonLib+`
status, out = deck("deck.models_list", {"fields": ["models", "connections", "assignments"]})
print(json.dumps({"status": status, "out": out}))
`)
	got := e.WaitState(e.Start("films", "media", nil), "done", "error")
	var res struct {
		Status int
		Out    harness.ModelsOut
	}
	if json.Unmarshal(got.Result, &res) != nil || res.Status != 200 {
		t.Fatalf("a script of a module reads the models of deck: %+v %s", got, got.Result)
	}
	var models []string
	for _, m := range res.Out.Models {
		models = append(models, m.Name)
	}
	if !slices.Contains(models, "openrouter/qwen") || !slices.Contains(models, "openrouter/painter") {
		t.Fatalf("the models of deck are listed: %v", models)
	}
	i := slices.IndexFunc(res.Out.Connections, func(c harness.ModelsOutConnection) bool { return c.Name == "openrouter" })
	if i < 0 || res.Out.Connections[i].Key != "set" ||
		strings.Contains(string(got.Result), "sk-or-hidden") {
		t.Fatalf("a module learns that a connection has a key, not where deck keeps it: %s", got.Result)
	}
	var where []string
	for _, a := range res.Out.Assignments {
		where = append(where, a.Role+":"+a.Project)
	}
	slices.Sort(where)
	if !slices.Equal(where, []string{"image:films", "search:", "stt:", "text:"}) {
		t.Fatalf("a module sees the assignments of the workspace and its own, not of other projects: %v", where)
	}
}

// TestAssignmentsGoWithTheirCommandsAndModels: an assignment of a command a save drops goes, one may always be
// removed, a removed model leaves the assignments that named it, and one deck has no model of is in health.
func TestAssignmentsGoWithTheirCommandsAndModels(t *testing.T) {
	t.Parallel()
	other := &harness.Fake{ProviderName: "other", Script: func(context.Context, *harness.Call) provider.Result { return provider.Result{Text: "other"} }}
	e := harness.New(t, harness.WithProvider(&harness.Fake{}, other))
	e.Project("plain", harness.Declared(harness.TestManifest([]string{harness.AgentCommand("work", ""), harness.AgentCommand("spare", "")}, nil)))
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "command": "spare", "models": []string{"other"}}, nil)
	assigned := func(command string) *harness.AssignmentOut {
		var m harness.ModelsOut
		e.Must("deck.models_list", nil, &m)
		for _, a := range m.Assignments {
			if a.Project == "plain" && a.Command == command {
				return &a
			}
		}
		return nil
	}
	e.Must("deck.manifest_save", map[string]any{"project": "plain", "manifest": harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil)}, nil)
	e.Until("the assignment of a command the manifest dropped goes", func() bool { return assigned("spare") == nil })

	// An assignment an older deck left to a command no manifest has, which assignment_set refuses.
	e.SQL(`INSERT INTO assignment (workspace_id, project_id, command, role, models) SELECT 1, id, 'gone', 'agent', '["other"]' FROM project WHERE name = 'plain'`)
	e.Must("deck.assignment_set", map[string]any{"role": "agent", "project": "plain", "command": "gone", "models": []string{}}, nil)
	if assigned("gone") != nil {
		t.Fatal("an assignment of a command that is gone is removed")
	}

	// An assignment left to a model deck no longer has, which assignment_set refuses.
	e.SQL(`INSERT INTO assignment (workspace_id, project_id, command, role, models) SELECT 1, id, 'work', 'agent', '["vanished", "other"]' FROM project WHERE name = 'plain'`)
	if a := assigned("work"); a == nil || a.Using != "other" || !strings.Contains(a.Why, "vanished") {
		t.Fatalf("a model deck has none of is not the one that works, and the assignment says why: %+v", a)
	}
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	if h := e.WaitHealth("model:vanished", "warning"); !strings.Contains(h.Error, "plain.work") {
		t.Fatalf("health names the assignments of a model deck has none of: %+v", h)
	}
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "x/voice", "name": "voice", "kind": "tts"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "x/voice2", "name": "voice2", "kind": "tts"}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "tts", "models": []string{"voice", "voice2"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "tts", "project": "plain", "models": []string{"voice"}}, nil)
	e.Must("deck.model_delete", map[string]any{"name": "voice"}, nil)
	var m harness.ModelsOut
	e.Must("deck.models_list", nil, &m)
	for _, a := range m.Assignments {
		if a.Role == "tts" && (a.Project != "" || !slices.Equal(a.Models, []string{"voice2"})) {
			t.Fatalf("a removed model leaves its assignments, and one left with none goes: %+v", m.Assignments)
		}
	}
}

// TestAModelOfAConnectionIsAddedOnceAndItsPriceReads: a second name of the same model of a connection is refused,
// one with other options is its own model; a model of a local connection is free, one without a price unknown.
func TestAModelOfAConnectionIsAddedOnceAndItsPriceReads(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "api", "api": "openai", "url": "http://127.0.0.1:9/v1"}, nil)
	e.Must("deck.connection_set", map[string]any{"name": "box", "api": "openai", "url": "http://127.0.0.1:9/v1", "local": true}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "api", "model": "flash"}, nil)
	if code, body := e.Call("deck.model_set", map[string]any{"connection": "api", "model": "flash", "name": "api-flash"}); code < 400 ||
		!strings.Contains(string(body), "already model api/flash") {
		t.Fatalf("the same model of a connection under another name is refused, naming the one to change: %d %s", code, body)
	}
	e.Must("deck.model_set", map[string]any{"connection": "api", "model": "flash", "name": "flash-ru", "options": `{"language": "ru"}`}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "box", "model": "qwen"}, nil)
	var m struct {
		Models []struct{ Name, Price string } `json:"models"`
	}
	e.Must("deck.models_list", nil, &m)
	price := map[string]string{}
	for _, v := range m.Models {
		price[v.Name] = v.Price
	}
	if price["api/flash"] != "unknown" || price["flash-ru"] != "unknown" || price["box/qwen"] != "free" {
		t.Fatalf("a model without a price reads unknown, one of a local connection free: %v", price)
	}
}

// TestModelsListGivesTheChoicesOnceAKind: the models that could do a kind of work come once for the kind, with
// their groups; an assignment says only its models, the one it uses and why.
func TestModelsListGivesTheChoicesOnceAKind(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": "https://openrouter.ai/api/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.01}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "flux", "kind": "image", "call_usd": 0.02}, nil)
	e.Project("films", harness.Declared(harness.PlainManifest))
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"openrouter/qwen"}}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "project": "films", "models": []string{"openrouter/qwen"}}, nil)
	var raw map[string]json.RawMessage
	e.Must("deck.models_list", nil, &raw)
	var assignments []map[string]any
	if err := json.Unmarshal(raw["assignments"], &assignments); err != nil || len(assignments) == 0 {
		t.Fatalf("the assignments are listed: %s", raw["assignments"])
	}
	for _, a := range assignments {
		if _, ok := a["choices"]; ok || a["price"] != nil || a["role"] == "text" && a["using"] != "openrouter/qwen" {
			t.Fatalf("an assignment holds its models, using and why, not the choices: %v", a)
		}
	}
	var choices []struct {
		Role   string   `json:"role"`
		Models []string `json:"models"`
		Groups []string `json:"groups"`
	}
	if err := json.Unmarshal(raw["choices"], &choices); err != nil {
		t.Fatal(err)
	}
	of := map[string][]string{}
	for _, c := range choices {
		if _, twice := of[c.Role]; twice || len(c.Groups) != len(c.Models) {
			t.Fatalf("a kind is listed once, a group for each model: %s", raw["choices"])
		}
		of[c.Role] = c.Models
	}
	if !slices.Equal(of["text"], []string{"openrouter/qwen"}) || !slices.Equal(of["image"], []string{"openrouter/flux"}) || !slices.Contains(of["agent"], "fake") {
		t.Fatalf("each kind lists the models that could do it: %v", of)
	}
}

// TestAScriptsFirstCallOfMoneyAsksTheOwnerOnce: money is asked at first use; a script cannot wait, so its call is
// refused and its module asks the owner once, and the owner's always lets the next run through.
func TestAScriptsFirstCallOfMoneyAsksTheOwnerOnce(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.PictureAnswer(0.03)
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-real"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image", "kind": "image", "name": "painter", "call_usd": 0.04}, nil)
	e.Must("deck.project_create", map[string]any{"name": "films", "manifest": harness.Declared(harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["openrouter"], "why": "calls models"}]`))}, nil)
	e.SaveScript("films", "scripts/main.py", modelScript)
	run := func() map[string]any {
		got := e.WaitState(e.Start("films", "media", map[string]any{"key": "openrouter/chat/completions", "other": picture}), "done", "error")
		var out map[string]any
		_ = json.Unmarshal(got.Result, &out)
		return out
	}
	for range 2 {
		if out := run(); out["status"] != 403.0 || len(api.Calls()) != 0 {
			t.Fatalf("an unanswered right of money refuses the call of a script: %v", out)

		}
	}
	asks := e.Asks()
	if len(asks) != 1 || asks[0].Kind != "call" || asks[0].Process != 0 {
		t.Fatalf("the module asked the owner once: %+v", asks)
	}
	e.Answer(asks[0].ID, "allow_always")
	if out := run(); out["status"] != 200.0 || len(api.Calls()) != 1 {
		t.Fatalf("always lets the next run through: %v", out)
	}
}

// manyCalls calls the model of its input times times in one run and gives the status of each.
const manyCalls = `import json, os, sys, urllib.request, urllib.error
inp = json.load(sys.stdin)
out = []
for _ in range(inp["times"]):
    req = urllib.request.Request(os.environ["DECK_MODELS"] + "/" + inp["key"], data=inp["other"].encode(), method="POST",
        headers={"Authorization": "Bearer " + os.environ["DECK_TOKEN"], "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            out.append(r.status)
    except urllib.error.HTTPError as e:
        out.append(e.code)
print(json.dumps({"statuses": out}))
`

// TestAlwaysOfMoneyHoldsToTheMostARunSpends: the owner's always lets a script's calls through until its run spent the
// run_usd its module declares, then refuses them; a new run starts from nothing.
func TestAlwaysOfMoneyHoldsToTheMostARunSpends(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.PictureAnswer(0.03)
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-real"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image", "kind": "image", "name": "painter", "call_usd": 0.04}, nil)
	e.Must("deck.project_create", map[string]any{"name": "films", "manifest": harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["openrouter"], "run_usd": 0.05, "why": "calls models"}]`)}, nil)
	e.Grant("films", "money", "openrouter")
	e.SaveScript("films", "scripts/main.py", manyCalls)
	var last int64
	run := func(times int) []any {
		last = e.Start("films", "media", map[string]any{"key": "openrouter/chat/completions", "other": picture, "times": times})
		got := e.WaitState(last, "done", "error")
		var out struct{ Statuses []any }
		if json.Unmarshal(got.Result, &out) != nil {
			t.Fatalf("the script ran: %+v", got)
		}
		return out.Statuses
	}
	if got := run(3); fmt.Sprint(got) != "[200 200 403]" || len(api.Calls()) != 2 {
		t.Fatalf("always goes until the run spent 0.05 (0.03 a call), then the next call is refused: %v, %d calls", got, len(api.Calls()))
	}
	if asks := e.Asks(); len(asks) != 0 {
		t.Fatalf("past the cap a program's call is refused and nothing asked, as the owner's always is in force: %+v", asks)
	}
	var explain struct {
		Row   string `json:"row"`
		Facts struct{ Over bool }
	}
	e.Must("deck.call_explain", map[string]any{"command": "deck.model_call", "process": last,
		"input": `{"kind": "image", "model": "painter", "prompt": "a picture"}`}, &explain)
	if explain.Row != "over" || !explain.Facts.Over {
		t.Fatalf("call_explain names the row of the cap: %+v", explain)
	}
	if got := run(1); fmt.Sprint(got) != "[200]" || len(api.Calls()) != 3 {
		t.Fatalf("a new run starts from nothing spent: %v", got)
	}
	code, raw := e.Call("deck.manifest_save", map[string]any{"project": "films", "manifest": harness.ScriptManifest("media", "",
		`, "rights": [{"right": "network", "what": ["example.com"], "run_usd": 0.05, "why": "reads a page"}, {"right": "money", "what": ["openrouter"], "why": "calls models"}]`)})
	if code == 200 || !strings.Contains(string(raw), "run_usd is of money alone") {
		t.Fatalf("run_usd on another right is refused on save: %d %s", code, raw)
	}
}

// parallelCalls is a script that makes its calls of a model at once.
const parallelCalls = `import json, os, sys, urllib.request, urllib.error
from concurrent.futures import ThreadPoolExecutor
inp = json.load(sys.stdin)
def call(_):
    req = urllib.request.Request(os.environ["DECK_MODELS"] + "/" + inp["key"], data=inp["other"].encode(), method="POST",
        headers={"Authorization": "Bearer " + os.environ["DECK_TOKEN"], "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code
with ThreadPoolExecutor(inp["times"]) as ex:
    out = list(ex.map(call, range(inp["times"])))
print(json.dumps({"statuses": out}))
`

// TestAlwaysOfMoneyHoldsToTheMostARunSpendsInParallel: calls of one run made at once are counted against its
// run_usd as they go, so the run spends no more than when it calls one after another.
func TestAlwaysOfMoneyHoldsToTheMostARunSpendsInParallel(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			time.Sleep(500 * time.Millisecond)
			return 200, "application/json", harness.PictureAnswer(0.03)
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or-real"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image", "kind": "image", "name": "painter", "call_usd": 0.04}, nil)
	e.Must("deck.project_create", map[string]any{"name": "films", "manifest": harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["openrouter"], "run_usd": 0.05, "why": "calls models"}]`)}, nil)
	e.Grant("films", "money", "openrouter")
	e.SaveScript("films", "scripts/main.py", parallelCalls)
	asked := func() int {
		return len(slices.DeleteFunc(api.Calls(), func(c harness.ModelCall) bool { return c.Path != "/api/v1/chat/completions" }))
	}
	before := asked()
	id := e.Start("films", "media", map[string]any{"key": "openrouter/chat/completions", "other": picture, "times": 10})
	got := e.WaitState(id, "done", "error")
	var out struct{ Statuses []int }
	if json.Unmarshal(got.Result, &out) != nil || len(out.Statuses) != 10 {
		t.Fatalf("the script ran: %+v", got)
	}
	if n := asked() - before; n > 2 {
		t.Fatalf("ten calls at once under run_usd 0.05 at 0.03 a call reach the model %d times, want at most 2: %v", n, out.Statuses)
	}
}

// TestRunCapCountsUnpricedCalls: under run_usd a paid call deck cannot price counts as past the cap, so the owner's
// always does not cover spending deck does not count.
func TestRunCapCountsUnpricedCalls(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "paid", "api": "openai", "url": api.URL + "/v1", "key": "sk-real"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "paid", "model": "fact-model", "kind": "text", "name": "writer"}, nil)
	e.Must("deck.project_create", map[string]any{"name": "films", "manifest": harness.ScriptManifest("media", "",
		`, "rights": [{"right": "money", "what": ["paid"], "run_usd": 0.05, "why": "calls models"}]`)}, nil)
	e.Grant("films", "money", "paid")
	e.SaveScript("films", "scripts/main.py", manyCalls)
	asked := func() int {
		return len(slices.DeleteFunc(api.Calls(), func(c harness.ModelCall) bool { return c.Path != "/v1/chat/completions" }))
	}
	before := asked()
	id := e.Start("films", "media", map[string]any{"key": "paid/chat/completions", "other": `{"model": "fact-model", "messages": [{"role": "user", "content": "hi"}]}`, "times": 3})
	got := e.WaitState(id, "done", "error")
	var out struct{ Statuses []any }
	if json.Unmarshal(got.Result, &out) != nil {
		t.Fatalf("the script ran: %+v", got)
	}
	if fmt.Sprint(out.Statuses) != "[200 403 403]" || asked()-before != 1 {
		t.Fatalf("after a call deck could not price the run is past its cap: %v, %d calls", out.Statuses, asked()-before)
	}
}

// TestAnAgentPastTheMostARunSpendsWaitsForTheOwnersOnce: past the run_usd of its module an agent's call of a model
// waits for the owner's yes to that very call, which offers no always.
func TestAnAgentPastTheMostARunSpendsWaitsForTheOwnersOnce(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	var mu sync.Mutex
	var answers []string
	said := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(answers)
	}
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		for range 3 {
			out, _ := c.Tool(ctx, "model_call", map[string]any{"kind": "text", "prompt": "hi", "why": "a test"})
			mu.Lock()
			answers = append(answers, out)
			mu.Unlock()
		}
		return provider.Result{Text: "done"}
	}))
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/v1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "qwen", "kind": "text", "call_usd": 0.03}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"openrouter/qwen"}}, nil)
	e.Project("writer", harness.Manifest(`{"rights": [{"right": "money", "what": ["@text"], "run_usd": 0.05, "why": "writes with a model"}],
	  "commands": [{"name": "write", "title": "Write", "description": "Writes.", "executor": {"type": "agent", "prompt": "Write."}}]}`))
	e.Grant("writer", "money", "@text")
	// The probe of a connection is no call of the turn.
	asked := func() int {
		return len(slices.DeleteFunc(api.Calls(), func(c harness.ModelCall) bool { return c.Path != "/v1/chat/completions" }))
	}
	e.Start("writer", "write", map[string]any{})
	a := e.WaitAsk()
	e.Until("the turn made its three calls", func() bool { return len(said()) == 3 })
	if answers := said(); asked() != 2 || !strings.Contains(answers[2], "spent the most its module declares per run") {
		t.Fatalf("two calls go by always, the third past 0.05 waits for the owner: %d calls, %q", asked(), said())
	}
	if code, out := e.Call("deck.ask_answer", map[string]any{"ask": a.ID, "answer": "allow_always"}); code == 200 || !strings.Contains(string(out), "allow it once") {
		t.Fatalf("past the cap the owner answers once, not always: %d %s", code, out)
	}
	e.Answer(a.ID, "allow")
	e.Until("the owner's once makes the call", func() bool { return asked() >= 3 })
}

// TestModelCardShowsUseAndSpendOverAPeriod: models_list with a period gives each model its use from spend_list by model,
// null spend for an unknown price, a free model its quota unknown and the reset of its refusal (MDL-049).
func TestModelCardShowsUseAndSpendOverAPeriod(t *testing.T) {
	t.Parallel()
	var refuse atomic.Bool
	var reset atomic.Int64
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(_ int, body map[string]any) (int, string, string) {
			if body["model"] == "f:free" && refuse.Load() {
				return 429, "application/json", fmt.Sprintf(`{"error": {"message": "Rate limit exceeded: free-models-per-day", "code": 429,
				  "metadata": {"headers": {"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "%d"}}}}`, reset.Load())
			}
			return 200, "application/json", harness.ChatText("hi")
		},
	})
	e := harness.New(t, harness.WithClock())
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": api.URL + "/v1", "key": "k-1"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "p", "name": "priced", "kind": "text", "input_usd": 1, "output_usd": 2}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "u", "name": "unpriced", "kind": "text"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "f:free", "name": "free", "kind": "text", "free": true}, nil)
	ask := func(model string) (int, string) {
		code, out := e.Call("deck.model_call", map[string]any{"model": model, "kind": "text", "prompt": "hi"})
		return code, string(out)
	}
	ask("priced")
	// The call above and the checks of the models are two days old: no period of a day counts them.
	e.Clock.Add(48 * time.Hour)
	for _, m := range []string{"priced", "priced", "unpriced", "free"} {
		if code, out := ask(m); code != 200 {
			t.Fatalf("%s answers: %d %s", m, code, out)
		}
	}
	reset.Store(e.Clock.Now().Add(time.Hour).UnixMilli())
	refuse.Store(true)
	if code, out := ask("free"); code == 200 {
		t.Fatalf("the free model is refused for a limit: %s", out)
	}

	var got struct {
		Models []struct {
			Name string
			Use  *struct {
				Calls    int64
				Tokens   int64
				SpendUSD *float64 `json:"spend_usd"`
			}
			Limit *struct {
				Quota     string
				RefusedAt string `json:"refused_at"`
				Reset     string
			}
		}
	}
	e.Must("deck.models_list", map[string]any{"period": "day"}, &got)
	by := map[string]int{}
	for i, m := range got.Models {
		by[m.Name] = i
	}
	priced, unpriced, free := got.Models[by["priced"]], got.Models[by["unpriced"]], got.Models[by["free"]]
	if u := priced.Use; u == nil || u.Calls != 2 || u.Tokens != 440 || u.SpendUSD == nil || math.Abs(*u.SpendUSD-0.00048) > 1e-12 {
		t.Fatalf("a priced model has its two calls of the day and what they cost, not the older one: %+v", priced.Use)
	}
	if u := unpriced.Use; u == nil || u.Calls != 1 || u.SpendUSD != nil {
		t.Fatalf("an unknown price is a null spend, never zero: %+v", unpriced.Use)
	}
	if u := free.Use; u == nil || u.Calls != 1 || u.SpendUSD == nil || *u.SpendUSD != 0 || priced.Limit != nil {
		t.Fatalf("a free model's call costs nothing, a paid one has no limits: %+v %+v", free.Use, priced.Limit)
	}
	if l := free.Limit; l == nil || l.Quota != "unknown" || l.RefusedAt == "" || l.Reset == "" {
		t.Fatalf("a free model says its quota unknown and the reset of its refusal: %+v", free.Limit)
	}

	var spend []struct {
		Provider string
		Calls    int64
		Unpriced int64
	}
	e.Must("deck.spend_list", map[string]any{"period": "day", "by": "model"}, &spend)
	rows := map[string]int64{}
	for _, r := range spend {
		rows[r.Provider] += r.Calls
	}
	if rows["priced"] != 2 || rows["unpriced"] != 1 || rows["free"] != 1 {
		t.Fatalf("spend_list by model is the one count the card reads: %+v", spend)
	}
	var plain struct{ Models []map[string]any }
	e.Must("deck.models_list", nil, &plain)
	if _, ok := plain.Models[0]["use"]; ok {
		t.Fatalf("without a period no use is read: %+v", plain.Models[0])
	}
}

// TestModelsTabHoldsAllOfModels: the Models tab holds one list of every model with filters by kind, connection and
// state, the agents with their version, and a model in error says it in one line, the whole error in its details.
func TestModelsTabHoldsAllOfModels(t *testing.T) {
	t.Parallel()
	// spec: MDL-045, DMDL-029
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "router", "api": "openai", "url": "http://127.0.0.1:1/v1", "key": "k"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "router", "model": "m", "name": "broken", "kind": "text"}, nil)
	e.Until("the self-check of the model", func() bool {
		h, err := health.Get(t.Context(), e.App.Store.Q, health.Of{Workspace: 1}, health.Model("broken"))
		return err != nil || h.Status != "checking"
	})
	whole := "the model answered 500: upstream failed\n" + strings.Repeat("a trace of the failure ", 20)
	if err := health.Write(t.Context(), e.App.Store, health.Of{Workspace: 1}, health.Model("broken"), health.Error, whole); err != nil {
		t.Fatal(err)
	}

	id, shown := e.FindBlock("", "settings", "Models")
	if shown["tab"] != "Models" {
		t.Fatalf("the one list of models is on the Models tab: %s %v", id, shown)
	}
	block := e.SettingsBlock("Models", nil)
	var filters []map[string]any
	_ = json.Unmarshal(block["filters"], &filters)
	var fields []string
	for _, f := range filters {
		fields = append(fields, fmt.Sprint(f["field"]))
	}
	if !slices.Equal(fields, []string{"kind", "status"}) {
		t.Fatalf("the models filter by kind and state, their account on top: %v", fields)
	}
	items := e.AllModels(nil)
	var broken *harness.ListItem
	builtin := false
	for i, r := range items {
		builtin = builtin || r.Title == "fake"
		if r.Title == "broken" {
			broken = &items[i]
		}
	}
	if broken == nil || !builtin {
		t.Fatalf("one list holds the built-in agents and the models of connections: %+v", items)
	}
	if broken.Tone != "error" || strings.Contains(broken.Text, "\n") || !strings.HasPrefix(broken.Text, "the model answered 500") ||
		len([]rune(broken.Text)) > 120 || broken.Details != whole {
		t.Fatalf("a model in error says it in one line, the whole error in its details: %+v", broken)
	}

	if _, shown := e.FindBlock("", "settings", "Models, where they come from"); shown["tab"] != "Models" {
		t.Fatalf("the accounts stand on the Models tab, not on Advanced: %v", shown)
	}
	if accounts := harness.BlockData[[]harness.ListItem](t, e.SettingsBlock("Models, where they come from", nil)["items"]); len(accounts) == 0 {
		t.Fatal("the Models tab lists the accounts with their state")
	}
}
