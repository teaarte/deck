package screens

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/words"
)

// shippedFiles are deck's screens (project-<name> for every project), its widgets (of kind widget) and the menu.
//
//go:embed shipped/*.json
var shippedFiles embed.FS

// Ship loads into d the screens and widgets deck ships: the cockpit, the schedule, settings and the page of a process,
// checked against the reads of d.
func Ship(d *manifest.Deck) error {
	var all struct {
		Menu    json.RawMessage   `json:"menu"`
		Screens []json.RawMessage `json:"screens"`
		Project []json.RawMessage `json:"project"`
		Widgets []json.RawMessage `json:"widgets"`
	}
	files, err := fs.Glob(shippedFiles, "shipped/*.json")
	if err != nil {
		return err
	}
	for _, f := range files {
		raw, err := shippedFiles.ReadFile(f)
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(path.Base(f), ".json")
		switch {
		case name == "menu":
			all.Menu = raw
		default:
			var sc struct{ Name, Kind string }
			if json.Unmarshal(raw, &sc) != nil || sc.Name != strings.TrimPrefix(name, "project-") {
				return fmt.Errorf("%s: a screen file is named by its screen, not %q", f, sc.Name)
			}
			switch {
			case sc.Kind == "widget":
				all.Widgets = append(all.Widgets, raw)
			case strings.HasPrefix(name, "project-"):
				all.Project = append(all.Project, raw)
			default:
				all.Screens = append(all.Screens, raw)
			}
		}
	}
	joined, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return d.LoadScreens(joined)
}

// wordsOf are the translations into a language of deck's screens and then of the manifest, which wins.
func wordsOf(lang string, m *manifest.Manifest) map[string]string {
	if lang == "" {
		return nil
	}
	out := maps.Clone(words.In(lang))
	if m != nil {
		if out == nil {
			out = map[string]string{}
		}
		maps.Copy(out, m.I18n[lang])
	}
	return out
}

// projectScreen is a screen deck adds to every project whose manifest has none of that name.
func (s *Service) projectScreen(name string) *manifest.Screen {
	for i := range s.Deck.Project {
		if s.Deck.Project[i].Name == name {
			return &s.Deck.Project[i]
		}
	}
	return nil
}
