package owner

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// shownForm is the value of a form cut to what the owner reads of it: its fields, the values it sends unseen and its
// button.
type shownForm struct {
	Commands []struct {
		Name  string `json:"name"`
		Input struct {
			Properties map[string]struct {
				Title string `json:"title"`
			} `json:"properties"`
		} `json:"input"`
		Action struct {
			Label string `json:"label"`
		} `json:"action"`
	} `json:"commands"`
	Fixed map[string]any `json:"fixed"`
}

// TestDecksFormsSayTitlesNotKeys: deck's own forms, in English and Russian, label fields by a title, not a key, show
// no field the screen fixes (a module's screen its module) and press a button of a verb, not Run. spec: SCR-034
func TestDecksFormsSayTitlesNotKeys(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	e.Project("notes", harness.TestManifest([]string{harness.AgentCommand("work", "")}, []string{`{"command": "work", "cron": "0 9 * * *"}`}))
	e.Must("deck.connection_set", map[string]any{"name": "gate", "api": "openai", "url": "http://127.0.0.1:9/v1", "key": "k"}, nil)
	var triggers []struct{ ID int64 }
	e.Must("deck.triggers_list", map[string]any{"project": "notes"}, &triggers)
	if len(triggers) == 0 {
		t.Fatal("the module has its trigger")
	}
	trigger := triggers[0].ID
	// params are those a dialog of each screen opens with, as its buttons give them.
	params := map[string]map[string]map[string]any{
		"settings": {
			"model":       {"tab": "Models", "connection": "gate", "kind": "tts"},
			"signin":      {"tab": "Models", "login": "claude-code", "agent": "claude-code"},
			"connections": {"tab": "Models", "name": "gate", "api": "openai", "url": "http://127.0.0.1:9/v1"},
			"key":         {"tab": "Models", "name": "gate", "api": "openai", "url": "http://127.0.0.1:9/v1"},
			"server":      {"tab": "Models", "name": "home"},
			"agent":       {"tab": "Models", "name": "mine"},
			"assign":      {"tab": "Models", "role": "text"},
		},
		"schedule": {"pause": {"trigger": trigger}},
		"notes/settings": {
			"pause-trigger": {"trigger": trigger},
			"edit-folder":   {"folder": "src", "path": "/srv/src"},
			"assign":        {"role": "text", "command": "work"},
		},
	}
	key := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	english := regexp.MustCompile(`^[A-Za-z ,]+$`)
	seen, told := map[string]bool{}, map[string]bool{}
	errorf := func(format string, args ...any) {
		if s := fmt.Sprintf(format, args...); !told[s] {
			told[s] = true
			t.Error(s)
		}
	}
	for _, lang := range []string{"en", "ru"} {
		for _, s := range []struct{ project, screen string }{{"", "settings"}, {"", "schedule"}, {"notes", "settings"}} {
			at := strings.TrimPrefix(s.project+"/"+s.screen, "/")
			for _, d := range append([]map[string]any{nil}, e.DialogsOf(s.project, s.screen)...) {
				in := map[string]any{"lang": lang}
				if d != nil {
					in["dialog"] = d["dialog"]
					if p := params[at][d["dialog"].(string)]; p != nil {
						raw, _ := json.Marshal(p)
						in["params"] = string(raw)
					}
				}
				for _, v := range e.TabViews(s.project, s.screen, in) {
					for _, b := range v.All() {
						if b.Kind != "form" || b.Data == nil {
							continue
						}
						var f shownForm
						if err := json.Unmarshal(b.Data["value"], &f); err != nil || len(f.Commands) != 1 {
							continue
						}
						c := f.Commands[0]
						where := lang + " " + at + " " + c.Name
						seen[c.Name] = true
						for name, p := range c.Input.Properties {
							if p.Title == "" || p.Title == name || key.MatchString(p.Title) {
								errorf("%s: the field %s is labelled %q, not by a title", where, name, p.Title)
							}
							if lang == "ru" && english.MatchString(p.Title) && p.Title != "API" {
								errorf("%s: the field %s is labelled %q in English", where, name, p.Title)
							}
							if _, fixed := f.Fixed[name]; fixed {
								errorf("%s: the field %s the screen fixes is shown", where, name)
							}
						}
						if fixed, _ := b.Fields["fixed"].([]any); len(fixed) > 0 {
							for _, name := range fixed {
								if _, shown := c.Input.Properties[name.(string)]; shown {
									errorf("%s: the field %s the screen fixes is shown", where, name)
								}
							}
						}
						if _, shown := c.Input.Properties["project"]; shown && s.project != "" {
							errorf("%s: the module of the module's screen is shown", where)
						}
						if c.Action.Label == "" || c.Action.Label == "Run" {
							errorf("%s: the button says %q, not a verb", where, c.Action.Label)
						}
					}
				}
			}
		}
	}
	for _, want := range []string{"deck.folder_add", "deck.secret_set", "deck.model_set", "deck.connection_set", "deck.agent_set",
		"deck.assignment_set", "deck.project_cover_set", "deck.theme_image_set", "deck.project_import", "deck.token_create",
		"deck.pair_link", "deck.device_approve", "deck.agent_login_finish", "deck.trigger_pause", "deck.project_pause"} {
		if !seen[want] {
			t.Errorf("no form of %s was read: %v", want, slices.Sorted(maps.Keys(seen)))
		}
	}
}
