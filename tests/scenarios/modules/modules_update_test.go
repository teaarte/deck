package modules

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"deck2/internal/egress"
	"deck2/tests/harness"
)

// TestAnUpdateWaitsForTheOwnersYes: an update of an enabled module is a draft with its diff that changes nothing until
// the owner's yes; a no keeps the old version with the owner's edits, and a right it adds waits. spec: MOD-030, DMOD-023
func TestAnUpdateWaitsForTheOwnersYes(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	var mu sync.Mutex
	var index string
	var zipped []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/index.json" {
			_, _ = w.Write([]byte(index))
			return
		}
		_, _ = w.Write(zipped)
	}))
	t.Cleanup(srv.Close)
	egress.AsPublic(t, srv.Listener.Addr().String())
	link := srv.URL + "/tool.zip"
	offer := func(version, m, prompt, script string) {
		mu.Lock()
		defer mu.Unlock()
		zipped = moduleZip(t, map[string]string{"tool/manifest.json": m, "tool/prompt.md": prompt, "tool/scripts/main.py": script})
		s := sha256.Sum256(zipped)
		index = `[{"name": "tool", "link": "` + link + `", "version": "` + version + `", "sha256": "` + hex.EncodeToString(s[:]) + `", "author": "someone"}]`
	}
	v1 := harness.ScriptManifest("run", "", "")
	offer("1.0.0", v1, "Run the tool.", "print('{}')\n")
	e.Must("deck.setting_set", map[string]any{"name": "module_library", "value": srv.URL + "/index.json"}, nil)
	e.Must("deck.project_import", map[string]any{"link": link}, nil)
	e.Must("deck.project_enable", map[string]any{"project": "tool", "revision": e.ProjectRow("tool").Revision}, nil)
	e.Must("deck.manifest_save", map[string]any{"project": "tool", "old": []string{`"Publishes outside."`}, "new": []string{`"Publishes it outside."`}}, nil)
	textOf := func(name string) string {
		var d struct{ Text string }
		e.Must("deck.document_get", map[string]any{"project": "tool", "name": name}, &d)
		return d.Text
	}
	manifestOf := func() string {
		var m struct{ Manifest string }
		e.Must("deck.manifest_get", map[string]any{"project": "tool"}, &m)
		return m.Manifest
	}
	before := manifestOf()

	v2 := strings.Replace(v1, `"why": "publishes outside"}]`, `"why": "publishes outside"}, {"right": "network", "what": ["example.com"], "why": "reads it"}]`, 1)
	offer("2.0.0", v2, "Run the tool twice.", "print('{\"n\": 2}')\n")
	var up struct {
		Version string
		Changed []string
		Waiting int64
		Text    string
	}
	update := func() {
		e.Must("deck.project_update", map[string]any{"project": "tool"}, &up)
		if up.Waiting == 0 || up.Version != "2.0.0" || !slices.Contains(up.Changed, "prompt.md") || !slices.Contains(up.Changed, "scripts/main.py") ||
			!slices.Contains(up.Changed, "manifest.json") {
			t.Fatalf("the update of an enabled module waits as a draft that names what it changes: %+v", up)
		}
	}
	unchanged := func(when string) {
		if textOf("prompt.md") != "Run the tool." || textOf("scripts/main.py") != "print('{}')\n" || manifestOf() != before {
			t.Fatalf("%s no document changed: %q %q\n%s", when, textOf("prompt.md"), textOf("scripts/main.py"), manifestOf())
		}
	}
	update()
	unchanged("before the owner's yes")
	var a harness.Ask
	for _, x := range e.Asks() {
		if x.ID == up.Waiting {
			a = x
		}
	}
	for _, want := range []string{"prompt.md:", "+ Run the tool twice.", "scripts/main.py:", `+ print('{"n": 2}')`, "manifest.json:", "example.com"} {
		if !strings.Contains(a.Diff, want) {
			t.Fatalf("the draft's diff has %q:\n%+v", want, a)
		}
	}
	if strings.Contains(a.Diff, "Publishes outside.") {
		t.Fatalf("the diff is against the owner's merged text, the edit kept:\n%s", a.Diff)
	}

	e.Answer(up.Waiting, "deny")
	unchanged("after the owner's no")
	if !strings.Contains(manifestOf(), "Publishes it outside.") {
		t.Fatalf("a no keeps version 1 with the owner's edit:\n%s", manifestOf())
	}

	update()
	e.Answer(up.Waiting, "allow")
	if textOf("prompt.md") != "Run the tool twice." || textOf("scripts/main.py") != "print('{\"n\": 2}')\n" {
		t.Fatalf("the owner's yes saves the update: %q %q", textOf("prompt.md"), textOf("scripts/main.py"))
	}
	m := manifestOf()
	if !strings.Contains(m, "Publishes it outside.") || !strings.Contains(m, `"example.com"`) {
		t.Fatalf("the saved update keeps the owner's edit and brings the new right:\n%s", m)
	}
	if p := e.ProjectRow("tool"); p.Status != "enabled" {
		t.Fatalf("the module stays enabled: %+v", p)
	}
	if answer, ok := answerOf(rightsOf(e, "tool"), "network", "example.com"); !ok || answer != "" {
		t.Fatalf("the right the update adds waits for its own answer: %q %v %+v", answer, ok, rightsOf(e, "tool"))
	}
}
