package owner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"deck2/tests/harness"
)

// allowed are the only places an owner text may say master: text in backticks, a command id, the module's folder
// and its id as a value of an expression.
var allowed = regexp.MustCompile("`[^`]*`|\\bmaster\\.[a-z_]+|\\bmaster/|'master'|^master$")

// TestOwnerTextsSayDeki: no owner text of deck's shipped screens, of the client's words or of deck's sentences says
// master, in English or Russian, where Deki is meant; a block under details or collapsed may.
func TestOwnerTextsSayDeki(t *testing.T) {
	t.Parallel()
	en, ru := regexp.MustCompile(`(?i)\bmaster\b`), regexp.MustCompile(`(?i)\x{043c}\x{0430}\x{0441}\x{0442}\x{0435}\x{0440}`)
	says := func(where, text string, word *regexp.Regexp) {
		t.Helper()
		if word.MatchString(allowed.ReplaceAllString(text, "")) {
			t.Errorf("%s says master where Deki is meant: %q", where, text)
		}
	}
	quoted := regexp.MustCompile(`'([^']*)'`)
	texts := map[string]bool{"title": true, "label": true, "description": true, "empty": true, "why": true, "text": true, "placeholder": true}
	var walk func(where string, v any)
	walk = func(where string, v any) {
		switch v := v.(type) {
		case map[string]any:
			if v["collapsed"] == true {
				return
			}
			for k, x := range v {
				if k == "details" || k == "i18n" {
					continue
				}
				s, ok := x.(string)
				switch {
				case !ok:
					walk(where, x)
				case texts[k]:
					says(where, s, en)
				default:
					// Another field is an expression or an id: only its quoted texts are said.
					for _, m := range quoted.FindAllStringSubmatch(s, -1) {
						says(where, m[1], en)
					}
				}
			}
		case []any:
			for _, x := range v {
				walk(where, x)
			}
		}
	}
	files, err := filepath.Glob(filepath.Join(harness.Root, "internal/app/screens/shipped/*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no screens of deck: %v", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		var screen any
		if err != nil || json.Unmarshal(raw, &screen) != nil {
			t.Fatalf("screen %s does not read: %v", f, err)
		}
		walk(filepath.Base(f), screen)
	}
	// The client's words and deck's sentences are ru.json's, by their English text.
	var words map[string]string
	raw, err := os.ReadFile(filepath.Join(harness.Root, "internal/words/ru.json"))
	if err != nil || json.Unmarshal(raw, &words) != nil {
		t.Fatalf("no ru of deck: %v", err)
	}
	for k, v := range words {
		says("ru.json", k, en)
		says("ru.json", v, ru)
	}
}
