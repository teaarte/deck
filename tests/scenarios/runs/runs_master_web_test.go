package runs

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// TestTheMasterReadsMarkedPagesByItsGrant: a marked master asks for each page until its grant holds marked, then reads;
// a module's grant without it asks; the old setting master_web=always migrates to it. spec: GATE-018, DGATE-011
func TestTheMasterReadsMarkedPagesByItsGrant(t *testing.T) {
	t.Parallel()
	page := injected(t, "https://example.com")
	named := strings.Replace(page.URL, "127.0.0.1", "localhost", 1)
	var mu sync.Mutex
	said := map[string]string{}
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		switch c.Command() {
		case "read":
			return readPage(ctx, c, page.URL+"/a")
		case "wide":
			c.Tool(ctx, "web_fetch", map[string]any{"url": page.URL + "/b"})
			got, _ := c.Tool(ctx, "web_fetch", map[string]any{"url": named + "/wide"})
			mu.Lock()
			said["module"] = got
			mu.Unlock()
			return provider.Result{Structured: json.RawMessage(`{"n": 1}`)}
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
	heard := func(key string) string {
		mu.Lock()
		defer mu.Unlock()
		return said[key]
	}
	// The master's network is any name and a test's page is on loopback: a read made stops at the door of egress.
	made := func(key string) bool {
		var n int
		// The journal of the gateway, which shows the read made and not the one that waits.
		e.SQLRow(`SELECT count(*) FROM tool_call WHERE tool = 'deck.web_fetch' AND params LIKE ? AND outcome IN ('done', 'rejected') AND error NOT LIKE '%right%'`, "%/"+key+"%").Scan(&n)
		return n == 1
	}

	e.MasterSaid(e.Say(0, "first topic: what is in pages?"), 1)
	if got := heard("first"); !strings.Contains(got, `"waiting"`) || len(e.Asks()) != 1 || made("first") {
		t.Fatalf("a marked master asks for a page while its grant does not hold on a marked turn: %q %+v", got, e.Asks())
	}
	// The owner's answer, which only 2.15b's row of the Rights screen gives.
	e.SQL(`UPDATE right_grant SET marked = 1 WHERE name = 'network' AND project_id = (SELECT id FROM project WHERE name = 'master')`)
	e.MasterSaid(e.Say(0, "second topic: what is in pages?"), 1)
	e.Until("the marked master's read by its grant", func() bool { return made("second") })
	if got := heard("second"); strings.Contains(got, `"waiting"`) || len(e.Asks()) != 1 {
		t.Fatalf("a marked master reads by its grant that holds on a marked turn, asking nothing: %q %+v", got, e.Asks())
	}

	wide := harness.Manifest(`{"rights": [{"right": "network", "what": ["127.0.0.1", "*"], "why": "reads pages"}],
  "commands": [` + harness.AgentCommand("wide", "") + `]}`)
	e.Project("wide", wide)
	e.Grant("wide", "network", "*")
	id := e.Start("wide", "wide", nil)
	e.WaitState(id, "waiting:answer", "done")
	if got := heard("module"); !strings.Contains(got, `"waiting"`) || len(e.Asks()) != 2 {
		t.Fatalf("a module's marked turn asks for a page its grant of any name does not hold marked: %q %+v", got, e.Asks())
	}

	// A base of an older deck, whose owner let the master read marked pages by the setting.
	e.SQL(`ALTER TABLE right_grant DROP COLUMN marked`)
	// Its setting, which the migration turns into the grant's answer.
	e.SQL(`INSERT OR REPLACE INTO setting (workspace_id, key, value) VALUES (1, 'master_web', 'always')`)
	// The migration of the base, which deck shows nowhere.
	e.SQL(`DELETE FROM goose_db_version WHERE version_id >= 97`)
	e = e.Restart()
	var marked, settings int
	// The grant's answer and the setting it replaced, which the Rights screen does not show yet.
	e.SQLRow(`SELECT count(*) FROM right_grant WHERE name = 'network' AND marked = 1 AND project_id = (SELECT id FROM project WHERE name = 'master')`).Scan(&marked)
	// The setting the migration took away.
	e.SQLRow(`SELECT count(*) FROM setting WHERE key = 'master_web'`).Scan(&settings)
	if marked == 0 || settings != 0 {
		t.Fatalf("the old setting becomes the master's network grant that holds on a marked turn: %d %d", marked, settings)
	}
	var others int
	// No grant of a module took the master's answer.
	e.SQLRow(`SELECT count(*) FROM right_grant WHERE marked = 1 AND project_id != (SELECT id FROM project WHERE name = 'master')`).Scan(&others)
	if others != 0 {
		t.Fatalf("only the master's grant migrates: %d", others)
	}
}
