package owner

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestAsksAndRightsSayTitlesNotIds: an ask and a right name the module and the command by their titles in the owner's
// words, never ids, and the rights of deck's own master stand under Deki. spec: SCR-034, GATE-019
func TestAsksAndRightsSayTitlesNotIds(t *testing.T) {
	t.Parallel()
	const inRu = "Mail sender in ru"
	svc := harness.NewService(t, func(w http.ResponseWriter, r *http.Request, n int) { harness.JsonReply(w, `{"id": "sent"}`) })
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		c.Tool(ctx, "mailer__post", map[string]any{"id": "a", "text": "hi"})
		return provider.Result{Structured: json.RawMessage(`{"ok": true}`)}
	}))
	p := e.Project("mailer", harness.ManifestWith(harness.PostManifest(svc.URL, `, "title": "Post a note"`),
		`"title": "Mail sender", "i18n": {"ru": {"Mail sender": "`+inRu+`"}}`))
	e.Secret("mailer", "svc", "k")
	e.WaitState(e.Run(p, "work"), "waiting:answer")

	for lang, title := range map[string]string{"en": "Mail sender", "ru": inRu} {
		var as []oneAsk
		e.In(lang).Must("deck.asks_list", nil, &as)
		if len(as) != 1 {
			t.Fatalf("one ask: %+v", as)
		}
		a := as[0]
		named := strings.HasPrefix(a.Headline, title+": ") && (lang != "en" || strings.Contains(a.Headline, "post a note"))
		if !named || strings.Contains(a.Headline+a.Change+a.What, "mailer") {
			t.Fatalf("the ask in %s names the module %q, never its id: %+v", lang, title, a)
		}
	}

	deki := words.In("ru")["Deki"]
	for lang, want := range map[string][2]string{"en": {"Mail sender", "Deki"}, "ru": {inRu, deki}} {
		var rows []struct{ Project, Module, Says string }
		e.In(lang).Must("deck.rights_list", nil, &rows)
		mailer, master := 0, 0
		for _, r := range rows {
			switch r.Project {
			case "mailer":
				mailer++
				if r.Module != want[0] || strings.Contains(r.Says, "mailer") {
					t.Fatalf("a right of the module in %s names it %q: %+v", lang, want[0], r)
				}
			case "master":
				master++
				if r.Module != want[1] {
					t.Fatalf("the master's rights in %s stand under %q: %+v", lang, want[1], r)
				}
			}
		}
		if mailer == 0 || master == 0 {
			t.Fatalf("the rights of the module and the master: %+v", rows)
		}
	}
	var groups []struct{ Project, Title string }
	e.Must("deck.right_groups_list", map[string]any{"by": "module"}, &groups)
	if len(groups) != 1 || groups[0].Title != "Mail sender" {
		t.Fatalf("the card of the module's rights is titled: %+v", groups)
	}
}
