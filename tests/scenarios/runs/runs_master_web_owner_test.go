package runs

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheOwnerLetsTheMasterReadMarkedPages: the owner's press with a fresh passkey on the master's network row, never a
// module's, sets its marked answer; a marked master then reads pages without asking. spec: GATE-018, DGATE-011
func TestTheOwnerLetsTheMasterReadMarkedPages(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	named := strings.Replace(page.URL, "127.0.0.1", "localhost", 1)
	var mu sync.Mutex
	said := map[string]string{}
	e := harness.New(t, harness.WithClock(), harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			return readPage(ctx, c, page.URL+"/a")
		case "reply":
			key := "first"
			if strings.Contains(c.Req.Prompt, "second topic") {
				key = "second"
			}
			c.Tool(ctx, "records_list", map[string]any{"project": "pages", "collection": "ideas"})
			got, _ := c.Tool(ctx, "web_fetch", map[string]any{"url": named + "/" + key})
			mu.Lock()
			said[key] = got
			mu.Unlock()
			return provider.Result{Text: "done"}
		}
		return provider.Result{Text: "ok"}
	}))
	e.Project("pages", pagesManifest)
	e.WaitState(e.Start("pages", "read", nil), "done")
	e.Project("wide", harness.Declare(harness.PlainManifest, `{"right": "network", "what": ["*"], "why": "reads pages"}`))
	e.Grant("wide", "network", "*")
	heard := func(key string) string {
		mu.Lock()
		defer mu.Unlock()
		return said[key]
	}
	made := func(key string) bool {
		var n int
		// The journal of the gateway, which shows the read made and not the one that waits.
		e.SQLRow(`SELECT count(*) FROM tool_call WHERE tool = 'deck.web_fetch' AND params LIKE ? AND outcome IN ('done', 'rejected') AND error NOT LIKE '%right%'`, "%/"+key+"%").Scan(&n)
		return n == 1
	}
	marked := func() int {
		var n int
		// The owner's answer on the master's grant, which the row's state shows.
		e.SQLRow(`SELECT count(*) FROM right_grant WHERE name = 'network' AND marked = 1 AND project_id = (SELECT id FROM project WHERE name = 'master')`).Scan(&n)
		return n
	}

	e.MasterSaid(e.Say(0, "first topic: what is in pages?"), 1)
	if got := heard("first"); !strings.Contains(got, `"waiting"`) || made("first") {
		t.Fatalf("a marked master asks for a page before the owner's answer: %q", got)
	}

	network := map[string]any{"tab": "Rights", "dialog": "right", "params": `{"right": "network"}`}
	press := func(title string) map[string]any {
		var found map[string]any
		for _, it := range harness.BlockData[[]harness.ListItem](t, e.Read("", "settings", network).Find(title).Data["items"]) {
			for _, a := range it.Actions {
				if params, _ := a["params"].(map[string]any); params["marked"] != nil {
					if found != nil {
						t.Fatalf("one row offers the master's pages: %+v", it)
					}
					found = params
				}
			}
		}
		return found
	}
	if p := press("By module"); p != nil {
		t.Fatalf("no module's row offers to read pages after text from outside: %+v", p)
	}
	in := press("deck's own")
	if in == nil || in["project"] != "master" || in["marked"] != "yes" {
		t.Fatalf("the master's network row offers to read pages by its right: %+v", in)
	}
	e.Refused("deck.right_set", map[string]any{"project": "wide", "right": "network", "subject": "*", "answer": "always", "marked": "yes"}, 422, "master")

	var link struct{ Code string }
	e.Must("deck.pair_link", map[string]any{"name": "phone"}, &link)
	phone := harness.NewPasskey()
	if _, err := phone.Pair(e.URL, e.Https(), link.Code, "phone"); err != nil {
		t.Fatal(err)
	}
	cookie, err := phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	e.Clock.Add(5*time.Minute + time.Second)
	if code, out := e.Signed(cookie).Call("deck.right_set", in); code != http.StatusPreconditionRequired || !strings.Contains(string(out), "passkey") || marked() != 0 {
		t.Fatalf("the press without a passkey touched within five minutes is refused: %d %s %d", code, out, marked())
	}
	cookie, err = phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	if code, out := e.Signed(cookie).Call("deck.right_set", in); code != 200 || marked() == 0 {
		t.Fatalf("the press with a fresh passkey sets the master's marked answer: %d %s %d", code, out, marked())
	}
	if back := press("deck's own"); back == nil || back["marked"] != "no" {
		t.Fatalf("the master's network row then offers to ask for each page again: %+v", back)
	}

	asks := len(e.Asks())
	e.MasterSaid(e.Say(0, "second topic: what is in pages?"), 1)
	e.Until("the marked master's read by its grant", func() bool { return made("second") })
	if got := heard("second"); strings.Contains(got, `"waiting"`) || len(e.Asks()) != asks {
		t.Fatalf("a marked master reads pages by the owner's answer, asking nothing: %q %+v", got, e.Asks())
	}
}
