package chat

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestExplainOpensATopicHoldingTheAsk: Explain opens a master's topic holding the request; only the owner's press there
// answers it, never the master's ask_answer or reply, and chat_send is the owner's only. spec: GATE-039
func TestExplainOpensATopicHoldingTheAsk(t *testing.T) {
	t.Parallel()
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "x"}`) })
	var mu sync.Mutex
	var brief string
	sendOut, sendRefused := "", false
	answerOut, answerRefused, explained := "", false, int64(0)
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch {
		case strings.Contains(c.Req.Prompt, "pressed Explain on request"):
			sent, sendBad := c.Tool(ctx, "chat_send", map[string]any{"text": "explain", "screen": `{"ask": 1}`})
			var id int64
			_, after, _ := strings.Cut(c.Req.Prompt, "pressed Explain on request ")
			if _, err := fmt.Sscanf(after, "%d", &id); err != nil {
				return provider.Result{Text: "no request: " + err.Error()}
			}
			answered, answerBad := c.Tool(ctx, "ask_answer", map[string]any{"ask": id, "answer": "allow"})
			mu.Lock()
			brief, sendOut, sendRefused, answerOut, answerRefused, explained = c.Req.Prompt, sent, sendBad, answered, answerBad, id
			mu.Unlock()
			return provider.Result{Text: "allow"}
		case strings.Contains(c.Req.Prompt, "post a note"):
			out, _ := c.Tool(ctx, "notes__post", map[string]any{"id": "a", "text": "hi", "why": "the owner asked to post it"})
			return provider.Result{Text: "asked: " + out}
		}
		return provider.Result{Text: "ok"}
	}), harness.WithConfig(harness.WithTTL))
	e.Project("notes", harness.PostManifest(svc.URL, ""))
	e.Secret("notes", "svc", "k")

	first := e.Say(0, "post a note")
	var c harness.ChatD5
	e.Until("the call to wait in its topic", func() bool {
		c = chatBlock(e, fmt.Sprintf(`{"b0": {"topic": "%d"}}`, first))
		return len(c.Asks) == 1
	})
	a := c.Asks[0]
	var here map[string]any
	for _, x := range c.Asks[0].Actions {
		if x.Label == "Explain" && x.Command == "deck.chat_send" {
			here = x.Params
		}
	}
	if here == nil || !strings.Contains(fmt.Sprint(here["screen"]), fmt.Sprint(a.ID)) {
		t.Fatalf("the request's card in the chat has Explain: %+v", a.Actions)
	}
	decisions := harness.BlockData[[]harness.ListItem](t, e.ScreenBlock("", "cockpit", "Decisions", nil)["items"])
	var explain map[string]any
	for _, d := range decisions {
		for _, x := range d.Actions {
			if x["label"] == "Explain" {
				explain = x
			}
		}
	}
	if explain == nil || explain["command"] != "deck.chat_send" || explain["chat"] != true {
		t.Fatalf("Today's decision has Explain opening a topic: %+v", decisions)
	}
	var sent struct{ Topic int64 }
	e.Must("deck.chat_send", explain["params"].(map[string]any), &sent)
	if sent.Topic == 0 || sent.Topic == first {
		t.Fatalf("Explain opens a topic of its own: %+v", sent)
	}

	var rows []struct {
		ID            int64
		Headline, Why string
	}
	e.Must("deck.asks_list", nil, &rows)
	if len(rows) != 1 || rows[0].ID != a.ID || rows[0].Why == "" || rows[0].Headline == "" {
		t.Fatalf("one request with its why: %+v", rows)
	}
	e.MasterSaid(sent.Topic, 1)
	mu.Lock()
	got, out, refused, aOut, aRefused, aID := brief, sendOut, sendRefused, answerOut, answerRefused, explained
	mu.Unlock()
	for _, want := range []string{rows[0].Headline, rows[0].Why, "The rights a yes touches: ", "which rights it touches and what the owner risks"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the master's turn holds %q:\n%s", want, got)
		}
	}
	if !refused {
		t.Fatalf("chat_send is the owner's only, the master's call is refused: %s", out)
	}
	if aID != a.ID || !aRefused {
		t.Fatalf("the master's ask_answer on the explained request %d is refused: %s", aID, aOut)
	}
	if st := e.AskState(a.ID); st != "open" || len(svc.Requests()) != 0 {
		t.Fatalf("the master's reply allow leaves the request open, nothing posted: %s, %d posts", st, len(svc.Requests()))
	}

	var card *struct {
		ID      int64
		Kind    string
		What    string
		Actions []struct {
			Verb, Label, Command, Until string
			Primary, Hold               bool
			Params                      map[string]any
		} `json:"actions"`
	}
	e.Until("the request's card in the new topic", func() bool {
		c = chatBlock(e, fmt.Sprintf(`{"b0": {"topic": "%d"}}`, sent.Topic))
		for i := range c.Asks {
			if c.Asks[i].ID == a.ID {
				card = &c.Asks[i]
			}
		}
		return card != nil
	})
	verbs := map[string]int{}
	for i, x := range card.Actions {
		verbs[x.Verb] = i
		if x.Label == "Explain" {
			t.Fatalf("the topic explaining a request offers no Explain of it: %+v", card.Actions)
		}
	}
	_, yes := verbs["allow"]
	no, kept := verbs["deny_kept"]
	if !kept {
		no, kept = verbs["deny"]
	}
	if !yes || !kept {
		t.Fatalf("the card holds allow and deny: %+v", card.Actions)
	}
	e.Must(card.Actions[no].Command, card.Actions[no].Params, nil)
	e.Until("the owner's no answers the request", func() bool { return e.AskState(a.ID) == "answered" })
	got2, _ := e.App.Store.Q.GetAsk(context.Background(), a.ID)
	answer := got2.Answer
	if !strings.HasPrefix(answer, "deny") || len(svc.Requests()) != 0 {
		t.Fatalf("the request is denied and nothing posted: %q, %d posts", answer, len(svc.Requests()))
	}
}
