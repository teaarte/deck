package owner

import (
	"fmt"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestKeepingTermsAreTheWorkspacesOnly: the update removes a term of keeping a module had of its own and keeps the
// workspace's and a module's budget; setting_set refuses a module's term. spec: OPS-018, DOPS-017
func TestKeepingTermsAreTheWorkspacesOnly(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	id := e.Project("ideas", harness.IdeasManifest)
	var ws int64
	// The workspace of the module, which deck shows nowhere.
	e.SQLRow(`SELECT workspace_id FROM project WHERE id = ?`, id).Scan(&ws)
	own := fmt.Sprintf("setting:keep_runs_days@%d", id)
	// A term the module kept of its own before this update, beside the workspace's term and the module's budget.
	e.SQL(`INSERT INTO setting (workspace_id, key, value) VALUES (?, ?, '1'), (?, 'setting:keep_runs_days', '90'), (?, ?, '5')`,
		ws, own, ws, ws, fmt.Sprintf("setting:budget_usd@%d", id))
	// The base as the deck before this update left it.
	e.SQL(`DELETE FROM goose_db_version WHERE version_id >= 119`)
	e = e.Restart()

	if !e.NoRow(`SELECT 1 FROM setting WHERE key = ?`, own) {
		t.Fatal("the update removes the module's own term of keeping")
	}
	var terms []struct {
		Name  string
		Value any
	}
	e.Must("deck.settings_list", map[string]any{}, &terms)
	runs := ""
	for _, r := range terms {
		if r.Name == "keep_runs_days" {
			runs = fmt.Sprint(r.Value)
		}
	}
	if runs != "90" {
		t.Fatalf("the workspace's term stays: %q in %+v", runs, terms)
	}
	e.Must("deck.settings_list", map[string]any{"project": "ideas"}, &terms)
	budget := false
	for _, r := range terms {
		if strings.HasPrefix(r.Name, "keep_") {
			t.Fatalf("a module lists no term of keeping: %+v", terms)
		}
		budget = budget || r.Name == "budget_usd" && fmt.Sprint(r.Value) == "5"
	}
	if !budget {
		t.Fatalf("the module's budget stays: %+v", terms)
	}

	e.Refused("deck.setting_set", map[string]any{"name": "keep_runs_days", "value": "7", "project": "ideas"}, 422, "term of keeping of every module")
	if !e.NoRow(`SELECT 1 FROM setting WHERE key = ?`, own) {
		t.Fatal("a refused term is not stored")
	}
}
