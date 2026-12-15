package owner

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"deck2/internal/provider"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestAsksAndRightsSayTitlesNotIds: an ask and a right name the module and the command by their titles in the owner's
// words, never ids, and the asks and rights of deck's own master stand under Deki. spec: SCR-034, GATE-019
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

	// A question of deck's own master, which Today names by Deki.
	e.SQL(`INSERT INTO ask (workspace_id, project_id, kind, text, payload, state, created_at, expires_at)
		SELECT workspace_id, id, 'question', 'Which one?', '{"questions": [{"question": "Which one?"}]}', 'open', '2026-01-01T00:00:00.000Z', '2999-01-01T00:00:00.000Z'
		FROM project WHERE name = 'master'`)
	deki := words.In("ru")["Deki"]
	for lang, title := range map[string][2]string{"en": {"Mail sender", "Deki"}, "ru": {inRu, deki}} {
		var as []struct {
			oneAsk
			Project      string
			ProjectTitle string `json:"project_title"`
		}
		e.In(lang).Must("deck.asks_list", nil, &as)
		if len(as) != 2 {
			t.Fatalf("two asks: %+v", as)
		}
		for _, a := range as {
			if a.Project == "master" {
				if a.ProjectTitle != title[1] {
					t.Fatalf("the master's ask in %s is Deki's: %+v", lang, a)
				}
				continue
			}
			// The command keeps its title's case after the module's, so it reads as a name, not an id.
			named := strings.HasPrefix(a.Headline, title[0]+": ") && (lang != "en" || strings.Contains(a.Headline, ": Post a note"))
			if !named || a.ProjectTitle != title[0] || strings.Contains(a.Headline+a.Change+a.What, "mailer") {
				t.Fatalf("the ask in %s names the module %q, never its id: %+v", lang, title[0], a)
			}
		}
	}
	var metas []string
	for _, it := range harness.BlockData[[]harness.ListItem](t, e.View("", "cockpit", nil).Block("Decisions").Data["items"]) {
		metas = append(metas, it.Meta)
	}
	if slices.ContainsFunc(metas, func(m string) bool { return strings.Contains(m, "mailer") || strings.Contains(m, "master") }) ||
		!slices.ContainsFunc(metas, func(m string) bool { return strings.HasPrefix(m, "Deki") }) {
		t.Fatalf("Today names the module of each ask by its title, Deki for deck's own: %q", metas)
	}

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
