package modules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// sitesManifest is a module of the services the owner uses: a row opens its site, a button a fixed one.
const sitesManifest = `{"collections": [{"name": "sites", "description": "A site.", "key": "name", "display": "name",
    "schema": {"type": "object", "properties": {"name": {"type": "string"}, "url": {"type": "string"}}, "required": ["name"]}}],
  "screens": [{"name": "main", "title": "Sites", "blocks": [
      {"type": "table", "title": "All", "source": {"collection": "sites"}, "columns": [{"label": "Name", "bind": "name"}],
        "actions": [{"label": "Visit", "url": "=url", "primary": true}]},
      {"type": "actions", "actions": [{"label": "Docs", "url": "https://example.com/docs"}]}]}],
  "widget": {"name": "card", "sizes": ["1x1"], "blocks": [
      {"type": "list", "title": "Sites", "source": {"collection": "sites"}, "item": {"title": "name"},
        "actions": [{"label": "Visit", "url": "=url", "primary": true}]}]}}`

// TestAnActionMayOpenAnOutsideSite: a url of http or https on any host, a LAN one too, saves and reaches the client
// with no call in it; another scheme warns on read, is refused on save and draws no button. spec: SCR-043, DSCR-038
func TestAnActionMayOpenAnOutsideSite(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	good := harness.Manifest(sitesManifest)
	e.Project("sites", good)
	var read struct{ Warnings []string }
	e.Must("deck.manifest_get", map[string]any{"project": "sites"}, &read)
	if len(read.Warnings) > 0 {
		t.Fatalf("a site of http or https reads with no warning: %v", read.Warnings)
	}
	for _, s := range []map[string]any{{"name": "mail", "url": "https://mail.example.com/"}, {"name": "bad", "url": "javascript:alert(1)"},
		{"name": "photos", "url": "http://192.168.1.10:2283/"}} {
		e.Must("deck.record_upsert", map[string]any{"project": "sites", "collection": "sites", "records": harness.Jsonl(s)}, nil)
	}
	// opened are the urls of the buttons a block gives, each with no command or params: the press calls nothing.
	opened := func(acts []map[string]any) []string {
		var out []string
		for _, a := range acts {
			if a["command"] != nil || a["params"] != nil || a["screen"] != nil {
				t.Fatalf("a button of an outside site carries no call to deck: %v", a)
			}
			out = append(out, a["url"].(string))
		}
		return out
	}
	// buttons are the buttons of the screen's actions block.
	buttons := func() []map[string]any {
		var out []map[string]any
		_ = json.Unmarshal(e.View("sites", "main", nil).Kind("actions")[0].Data["value"], &out)
		return out
	}
	v := e.View("sites", "main", nil)
	if got := opened(v.Block("All").Actions()); !slices.Equal(got, []string{"https://mail.example.com/", "http://192.168.1.10:2283/"}) {
		t.Fatalf("a row opens its own site, of the owner's network too; a row of another scheme has no button: %v", got)
	}
	if got := opened(buttons()); !slices.Equal(got, []string{"https://example.com/docs"}) {
		t.Fatalf("a button opens its fixed site: %v", got)
	}
	var w struct {
		Data map[string]struct {
			Items []struct {
				Title   string
				Actions []map[string]any
			}
		}
	}
	e.Must("deck.widget_get", map[string]any{"project": "sites", "widget": "card"}, &w)
	rows := 0
	for _, d := range w.Data {
		for _, it := range d.Items {
			want := map[string][]string{"mail": {"https://mail.example.com/"}, "photos": {"http://192.168.1.10:2283/"}}[it.Title]
			if got := opened(it.Actions); !slices.Equal(got, want) {
				t.Fatalf("a widget's row opens its site, a row of another scheme nothing: %s %v", it.Title, got)
			}
			rows++
		}
	}
	if rows != 3 {
		t.Fatalf("the widget lists the sites: %+v", w.Data)
	}

	// A site of the owner's own network saves as one on the internet does.
	for _, lan := range []string{"http://192.168.1.10:2283/", "http://nas.local/", "http://localhost:8080/"} {
		e.Must("deck.manifest_save", map[string]any{"project": "sites", "manifest": strings.Replace(good, "https://example.com/docs", lan, 1)}, nil)
		if got := opened(buttons()); !slices.Equal(got, []string{lan}) {
			t.Fatalf("a button opens a site of the owner's network: %v", got)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "data:text/html,hi", "ftp://example.com/"} {
		m := strings.Replace(good, "https://example.com/docs", bad, 1)
		e.Refused("deck.manifest_save", map[string]any{"project": "sites", "manifest": m}, 422, "an address of http or https")
		// A manifest an older deck saved with such a url.
		e.PlantRevision("sites", "manifest.json", m)
		e.Must("deck.manifest_get", map[string]any{"project": "sites"}, &read)
		if !slices.ContainsFunc(read.Warnings, func(w string) bool {
			return strings.Contains(w, "an address of http or https") && strings.Contains(w, bad)
		}) {
			t.Fatalf("a stored url %s is a warning on read: %v", bad, read.Warnings)
		}
		if acts := buttons(); len(acts) > 0 {
			t.Fatalf("a stored url %s of another scheme draws no button: %v", bad, acts)
		}
	}
	e.Refused("deck.manifest_save", map[string]any{"project": "sites",
		"manifest": strings.Replace(good, `"url": "https://example.com/docs"`, `"url": "https://example.com/docs", "screen": "main"`, 1)}, 422, "a command, a screen or a url")
}
