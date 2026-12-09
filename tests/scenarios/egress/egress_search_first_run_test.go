package egress

import (
	"strings"
	"testing"

	"deck2/tests/harness"
)

// searchSetUp is the connection, the model and the search assignment named searxng of workspace 1, as rows.
func searchSetUp(e *harness.Env) (connections, models int, url, assigned string) {
	e.T.Helper()
	// How many rows of one name, which deck shows nowhere.
	e.SQLRow(`SELECT count(*), COALESCE(max(url), '') FROM connection WHERE workspace_id = 1 AND name = 'searxng'`).Scan(&connections, &url)
	// How many models of one name, which deck shows nowhere.
	e.SQLRow(`SELECT count(*) FROM model WHERE workspace_id = 1 AND name = 'searxng' AND kind = 'search'`).Scan(&models)
	// The search assignment of the workspace as stored, which deck shows nowhere.
	e.SQLRow(`SELECT COALESCE(max(models), '') FROM assignment WHERE workspace_id = 1 AND project_id IS NULL AND command = '' AND role = 'search'`).Scan(&assigned)
	return
}

// TestTheFirstRunSearchesThroughSearXNGBesideDeck: a fresh deck has the connection, model and search assignment of
// the SearXNG beside it in compose.yaml, once; no health warns that search is missing.
func TestTheFirstRunSearchesThroughSearXNGBesideDeck(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	c, m, url, assigned := searchSetUp(e)
	if c != 1 || m != 1 || url != "http://searxng:8080" || assigned != `["searxng"]` {
		t.Fatalf("a first run sets up the search of SearXNG beside deck: %d connections, %d models, %q, %q", c, m, url, assigned)
	}
	for _, h := range e.Health() {
		if h.Subject == "search" {
			t.Fatalf("a deck with its search does not warn of none: %+v", h)
		}
	}
}

// TestASearchBesideDeckThatIsNotThereSaysHowToGetIt: a deck without SearXNG beside it, as the binary or an older
// compose.yaml, has its search assigned with nothing at the address; once it fails, health says how to get one.
func TestASearchBesideDeckThatIsNotThereSaysHowToGetIt(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "searxng", "api": "raw", "url": "http://127.0.0.1:1", "local": true}, nil)
	if code, out := e.Call("deck.web_search", map[string]any{"query": "deck"}); code < 400 {
		t.Fatalf("a search with nothing at its address fails: %d %s", code, out)
	}
	row := e.WaitHealth("model:searxng", "error")
	if !strings.Contains(row.Error, "did not answer") || !strings.Contains(row.Error, "compose.yaml") || !strings.Contains(row.Error, "models skill") {
		t.Fatalf("health says how to get the search that does not answer: %s", row.Error)
	}
}
