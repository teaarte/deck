package runs

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// failedFactcheck is a deck whose model of the module films is down, and a fact check of it that failed on it.
func failedFactcheck(t *testing.T) (*harness.Env, int64) {
	t.Helper()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 503, "application/json", `{"error": {"message": "the site is down"}}`
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "groq", "url": api.URL + "/v1", "key": "k"}, nil)
	for _, m := range []string{"fact-model", "spare"} {
		e.Must("deck.model_set", map[string]any{"connection": "groq", "model": m, "kind": "text"}, nil)
	}
	e.Must("deck.assignment_set", map[string]any{"role": "text", "models": []string{"groq/fact-model"}}, nil)
	e.Project("films", harness.ModelManifest)
	failed := e.Start("films", "factcheck", map[string]any{"claim": "two"})
	e.WaitState(failed, "error")
	return e, failed
}

// TestAFailedRunOffersRunAgainFirst: Run again filled, also once closed, Change the model beside it from the model in
// force, models under their account; the log asks Deki about the run. spec: SCR-024, MDL-044
func TestAFailedRunOffersRunAgainFirst(t *testing.T) {
	t.Parallel()
	e, failed := failedFactcheck(t)
	page := e.View("", "process", map[string]any{"record": failed})
	acts := page.Blocks[0].Actions()
	if len(acts) < 2 || acts[0]["verb"] != "run_again" || acts[0]["primary"] != true || acts[1]["verb"] != "model" || acts[1]["primary"] == true {
		t.Fatalf("Run again comes first and filled, Change the model beside it: %+v", acts)
	}
	model := acts[1]
	params, _ := model["params"].(map[string]any)
	if params["model"] != "groq/fact-model" || fmt.Sprint(model["groups"]) != "[groq · paid groq · paid]" {
		t.Fatalf("the pick starts from the model in force, its models under their account: %+v", model)
	}
	// Got it closes the failure on Today; its run still failed, so its page still runs it again.
	e.Must("deck.process_dismiss", map[string]any{"process": failed}, nil)
	page = e.View("", "process", map[string]any{"record": failed})
	if acts := page.Blocks[0].Actions(); len(acts) < 1 || acts[0]["verb"] != "run_again" {
		t.Fatalf("a failed run the owner closed still offers Run again on its page: %+v", acts)
	}
	if page.Shows("gateway") || page.Block("What it asked deck for") == nil {
		t.Fatalf("the calls of a run are said in plain words")
	}
	var say struct {
		Say map[string]any `json:"say"`
	}
	b, _ := json.Marshal(page.Block("Log").Data)
	_ = json.Unmarshal(b, &say)
	if say.Say["label"] != "Ask Deki about this run" || say.Say["command"] != "deck.chat_send" || say.Say["chat"] != true {
		t.Fatalf("the log of a failed run asks Deki about it: %+v", say.Say)
	}
	ps, _ := say.Say["params"].(map[string]any)
	ps["text"] = "Why did it fail?"
	status, out := e.Press(map[string]any{"command": say.Say["command"], "params": ps})
	var sent struct{ Topic int64 }
	if _ = json.Unmarshal(out, &sent); status != 200 || sent.Topic == 0 {
		t.Fatalf("asking Deki opens a topic: %d %s", status, out)
	}
	var ctx string
	// The screen a message of the owner was sent from, which deck shows nowhere.
	e.SQLRow(`SELECT context FROM chat_message WHERE topic_id = ? AND role = 'owner'`, sent.Topic).Scan(&ctx)
	if !strings.Contains(ctx, fmt.Sprintf(`"process":%d`, failed)) {
		t.Fatalf("Deki is asked with the page of the run: %q", ctx)
	}
}

// TestRunAgainOpensANewRun: Run again starts a new run that says it took the failed one's place; the failed run then
// offers only to open it. spec: SCR-024, SCR-015
func TestRunAgainOpensANewRun(t *testing.T) {
	t.Parallel()
	e, failed := failedFactcheck(t)
	acts := e.View("", "process", map[string]any{"record": failed}).Blocks[0].Actions()
	again := harness.Verb(t, acts, "run_again")
	if again["role"] != "follows" {
		t.Fatalf("Run again opens the run it starts: %+v", again)
	}
	status, out := e.Press(again)
	var started struct{ Process int64 }
	if _ = json.Unmarshal(out, &started); status != 200 || started.Process == 0 || started.Process == failed {
		t.Fatalf("Run again starts a new run: %d %s", status, out)
	}
	e.WaitState(started.Process, "error", "done")
	page := e.View("", "process", map[string]any{"record": started.Process})
	if !page.Shows("In place of an earlier run that did not work") {
		t.Fatalf("the new run says it took the failed one's place")
	}
	old := e.View("", "process", map[string]any{"record": failed}).Blocks[0].Actions()
	if harness.HasVerb(old, "run_again") || harness.HasVerb(old, "model") || len(old) != 1 || old[0]["label"] != "Open the new run" || old[0]["primary"] != true {
		t.Fatalf("the failed run, run again, offers only its new run: %+v", old)
	}
}
