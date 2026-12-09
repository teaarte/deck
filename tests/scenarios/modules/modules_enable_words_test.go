package modules

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"deck2/internal/manifest"
	"deck2/internal/words"
	"deck2/tests/harness"
)

// TestEnablingAModuleOpensItAndSaysWhatTheKeyConfirms: the passkey's ask names the action and the module, not a
// command; once enabled, the draft's page says so and opens the module; the gear names the master's entry by its name.
func TestEnablingAModuleOpensItAndSaysWhatTheKeyConfirms(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	_, tok := e.Token("terminal", "deck.project_create")
	notes := strings.Replace(harness.WebNotes, `"collections": [`, `"title": "Morning notes", "collections": [`, 1)
	if code, out := e.As(tok).Call("deck.project_create", map[string]any{"name": "notes", "manifest": notes}); code != 200 {
		t.Fatalf("a token makes a draft: %d %s", code, out)
	}
	rev := e.ManifestRevision("notes")
	params := map[string]any{"params": fmt.Sprintf(`{"project": "notes", "revision": "%d"}`, rev)}
	card := func() (string, []map[string]any) {
		b := e.Read("", "draft", params).Block("Before you enable it")
		return string(b.Data["items"]) + string(b.Data["value"]) + string(b.Data["fields"]), b.Actions()
	}
	labels := func(acts []map[string]any) []string {
		var out []string
		for _, a := range acts {
			out = append(out, fmt.Sprint(a["label"]))
		}
		return out
	}
	if text, acts := card(); !e.Read("", "draft", params).Shows("A draft: only its trials run") ||
		!strings.Contains(fmt.Sprint(labels(acts)), "Enable module") || strings.Contains(fmt.Sprint(labels(acts)), "Open") {
		t.Fatalf("a draft's page says it is a draft and offers Enable module, not Open: %s %v", text, labels(acts))
	}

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
	e.Clock.Add(time.Hour)
	in := map[string]any{"project": "notes", "revision": rev}
	code, out := e.Signed(cookie).Call("deck.project_enable", in)
	said := strings.TrimSpace(string(out))
	if code != http.StatusPreconditionRequired || !strings.Contains(said, `Enable the module "Morning notes"`) ||
		strings.Contains(said, "project_enable") {
		t.Fatalf("the passkey's ask names the action and the module in words: %d %s", code, out)
	}
	ru := manifest.TrText(words.In("ru"), said)
	if want := strings.Replace(words.In("ru")["Enable the module %s"], "%s", `"Morning notes"`, 1); !strings.Contains(ru, want) {
		t.Fatalf("the ask reads in Russian with the module's title: %q, want %q in it", ru, want)
	}
	again, err := phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	if code, out := e.Signed(again).Call("deck.project_enable", in); code != 200 {
		t.Fatalf("a new touch enables it: %d %s", code, out)
	}

	_, acts := card()
	var open map[string]any
	for _, a := range acts {
		if a["label"] == "Open" {
			open = a
		}
	}
	if !e.Read("", "draft", params).Shows("Enabled: it works, open it") || open == nil || open["screen"] != "main" ||
		open["project"] != "notes" || strings.Contains(fmt.Sprint(labels(acts)), "Enable module") {
		t.Fatalf("once enabled, the page says so and its button opens the module's screen: %v", acts)
	}

	var m struct {
		System []struct {
			Key, Title string
			Links      []struct{ Project, Name, Title string }
		}
	}
	e.Must("deck.menu_get", nil, &m)
	settings, deki := 0, ""
	for _, g := range m.System {
		for _, l := range g.Links {
			if l.Title == "Settings" {
				settings++
			}
		}
		if g.Key == "master" && len(g.Links) == 1 && g.Title == "" {
			deki = g.Links[0].Title
		}
	}
	if settings != 1 || deki != "Deki" {
		t.Fatalf("the gear holds one Settings and names the master's entry Deki, with no heading: %+v", m.System)
	}
}
