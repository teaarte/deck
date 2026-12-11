package runs

import (
	"context"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// workCard is a row of asks_list as one card of what waits: its count and the buttons that answer it.
type workCard struct {
	ID       int64
	Kind     string
	Headline string
	Count    int
	Details  string
	Actions  []struct {
		Verb   string
		Params map[string]any
	}
}

// workCards are the cards of calls that wait for the owner, modules to enable left out.
func workCards(e *harness.Env) []workCard {
	var rows []workCard
	e.Must("deck.asks_list", nil, &rows)
	out := rows[:0]
	for _, r := range rows {
		if r.Kind == "call" {
			out = append(out, r)
		}
	}
	return out
}

// answerWorkCard answers a card as its button of verb does, for every ask it stands for.
func answerWorkCard(t *testing.T, e *harness.Env, c workCard, verb string) {
	t.Helper()
	for _, a := range c.Actions {
		if a.Verb == verb {
			e.Must("deck.ask_answer", a.Params, nil)
			return
		}
	}
	t.Fatalf("the card has no button %s: %+v", verb, c)
}

// markedWork starts pages's read of a page, then a turn of the master that reads its records, so marked, and calls work.
func markedWork(t *testing.T, work func(ctx context.Context, c *harness.Call)) *harness.Env {
	page := injected(t, "https://example.com")
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			return readPage(ctx, c, page.URL+"/a")
		case "reply":
			c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
			work(ctx, c)
			return provider.Result{Text: "done"}
		}
		return provider.Result{Text: "ok"}
	}))
	e.Project("pages", pagesManifest)
	e.Project("tyres", harness.Manifest(`{"commands": [`+harness.AgentCommand("search", "")+`]}`))
	for _, d := range []struct{ project, name string }{{"pages", "a.md"}, {"pages", "b.md"}, {"pages", "c.md"}, {"pages", "d.md"}, {"tyres", "prompt.md"}} {
		e.Must("deck.document_save", map[string]any{"project": d.project, "name": d.name, "kind": "prompt", "text": "As it was."}, nil)
	}
	e.WaitState(e.Start("pages", "read", nil), "done")
	return e
}

// savePrompt is a marked turn's save of a prompt of project, what deck answered it.
func savePrompt(ctx context.Context, c *harness.Call, project, name, text string) string {
	out, _ := c.Tool(ctx, "document_save", map[string]any{"project": project, "name": name, "kind": "prompt", "text": text})
	return out
}

// promptText is the current text of a document.
func promptText(e *harness.Env, project, name string) string {
	var d struct{ Text string }
	e.Must("deck.document_get", map[string]any{"project": project, "name": name}, &d)
	return d.Text
}

// TestTheEditsOfOneWorkWaitAsOneCard: a marked work's saves of one module wait as one card, each diff in its details;
// one answer makes them all, its yes for the work lets later saves of the module go, not another's. spec: GATE-018
func TestTheEditsOfOneWorkWaitAsOneCard(t *testing.T) {
	t.Parallel()
	goOn := make(chan struct{})
	var mu sync.Mutex
	var later []string
	e := markedWork(t, func(ctx context.Context, c *harness.Call) {
		for _, n := range []string{"a.md", "b.md", "c.md"} {
			savePrompt(ctx, c, "pages", n, "New "+n)
		}
		select {
		case <-goOn:
		case <-ctx.Done():
			return
		}
		fourth := savePrompt(ctx, c, "pages", "d.md", "New d.md")
		other := savePrompt(ctx, c, "tyres", "prompt.md", "Search again.")
		mu.Lock()
		later = []string{fourth, other}
		mu.Unlock()
	})
	e.Say(0, "rewrite pages")
	var cs []workCard
	e.Until("the three saves wait as one card", func() bool {
		cs = workCards(e)
		return len(cs) == 1 && cs[0].Count == 3
	})
	for _, n := range []string{"a.md", "b.md", "c.md"} {
		if !strings.Contains(cs[0].Details, "+ New "+n) {
			t.Fatalf("each diff is under the card's details, %s's too: %q", n, cs[0].Details)
		}
	}
	answerWorkCard(t, e, cs[0], "allow_work")
	e.Until("the one answer makes the three saves", func() bool {
		return promptText(e, "pages", "a.md") == "New a.md" && promptText(e, "pages", "b.md") == "New b.md" && promptText(e, "pages", "c.md") == "New c.md"
	})
	close(goOn)
	e.Until("the work's later saves", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(later) == 2
	})
	mu.Lock()
	fourth, other := later[0], later[1]
	mu.Unlock()
	if strings.Contains(fourth, "waiting") || promptText(e, "pages", "d.md") != "New d.md" {
		t.Fatalf("the yes for the work lets its later save of the module go: %s", fourth)
	}
	if !strings.Contains(other, "waiting") || promptText(e, "tyres", "prompt.md") != "As it was." {
		t.Fatalf("a save of another module still asks: %s", other)
	}
	if cs = workCards(e); len(cs) != 1 || cs[0].Count != 0 || !strings.HasPrefix(cs[0].Headline, "tyres") {
		t.Fatalf("the other module's save waits as its own card: %+v", cs)
	}
}

// TestEditsOfTwoModulesStayTwoCards: a marked work's saves of two modules wait as two cards, each answered apart.
// spec: GATE-018
func TestEditsOfTwoModulesStayTwoCards(t *testing.T) {
	t.Parallel()
	e := markedWork(t, func(ctx context.Context, c *harness.Call) {
		savePrompt(ctx, c, "pages", "a.md", "New a.md")
		savePrompt(ctx, c, "tyres", "prompt.md", "Search again.")
	})
	e.Say(0, "rewrite both")
	var cs []workCard
	e.Until("two cards", func() bool {
		cs = workCards(e)
		return len(cs) == 2
	})
	if cs[0].Count != 0 || cs[1].Count != 0 {
		t.Fatalf("each module's save is a card of its own: %+v", cs)
	}
	answerWorkCard(t, e, cs[0], "allow")
	e.Until("the one allowed is made, the other waits", func() bool {
		return promptText(e, "pages", "a.md") == "New a.md" && len(workCards(e)) == 1
	})
	if promptText(e, "tyres", "prompt.md") != "As it was." {
		t.Fatal("the other module's save waits for its own answer")
	}
}

// TestAPlainAllowOfACardOfSavesLetsNoLaterSaveGo: Allow on one card of a work's saves makes those it stands for, once;
// a later save of the module asks again, unlike For this work. spec: GATE-018
func TestAPlainAllowOfACardOfSavesLetsNoLaterSaveGo(t *testing.T) {
	t.Parallel()
	goOn := make(chan struct{})
	fourth := make(chan string, 1)
	e := markedWork(t, func(ctx context.Context, c *harness.Call) {
		for _, n := range []string{"a.md", "b.md", "c.md"} {
			savePrompt(ctx, c, "pages", n, "New "+n)
		}
		select {
		case <-goOn:
		case <-ctx.Done():
			return
		}
		fourth <- savePrompt(ctx, c, "pages", "d.md", "New d.md")
	})
	e.Say(0, "rewrite pages")
	var cs []workCard
	e.Until("the three saves wait as one card", func() bool {
		cs = workCards(e)
		return len(cs) == 1 && cs[0].Count == 3
	})
	answerWorkCard(t, e, cs[0], "allow")
	e.Until("the one answer makes the three saves", func() bool {
		return promptText(e, "pages", "a.md") == "New a.md" && promptText(e, "pages", "b.md") == "New b.md" && promptText(e, "pages", "c.md") == "New c.md"
	})
	close(goOn)
	var out string
	e.Until("the work's later save", func() bool {
		select {
		case out = <-fourth:
			return true
		default:
			return false
		}
	})
	if !strings.Contains(out, "waiting") || promptText(e, "pages", "d.md") != "As it was." {
		t.Fatalf("a plain allow gives no yes for the module's later save: %s", out)
	}
	if cs = workCards(e); len(cs) != 1 || cs[0].Count != 0 || !strings.HasPrefix(cs[0].Headline, "pages") {
		t.Fatalf("the later save waits as a new card: %+v", cs)
	}
}
