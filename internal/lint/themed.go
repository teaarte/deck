package lint

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// themeFiles are the files of the client that hold the theme's own values and the palette.
	themeFiles = []string{"web/src/theme/", "schemas/palette.json"}
	hexColor   = regexp.MustCompile(`#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b`)
	fnColor    = regexp.MustCompile(`\b(?:rgba?|hsla?)\(`)
	cssRadius  = regexp.MustCompile(`border(?:-[a-z]+)*-radius\s*:\s*([^;]+)`)
	jsxRadius  = regexp.MustCompile(`\bradius=`)
	jsRadius   = regexp.MustCompile(`borderRadius\s*:\s*['"]?\d`)
	digit      = regexp.MustCompile(`\d`)
	touchFloor = regexp.MustCompile(`min-(?:height|width)\s*:\s*44px`)
)

// Unthemed finds in *.module.css and *.tsx outside the theme's files what a theme cannot change: colors, a number of a
// border-radius, radius="…" of Mantine, and a 44px touch floor out of calc, which the Look's scale shrinks.
func Unthemed(root string) ([]Violation, error) {
	var out []Violation
	src := filepath.Join(root, "web", "src")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		css, tsx := strings.HasSuffix(rel, ".module.css"), strings.HasSuffix(rel, ".tsx")
		if (!css && !tsx) || slices.ContainsFunc(themeFiles, func(p string) bool { return strings.HasPrefix(rel, p) }) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if hexColor.MatchString(line) || fnColor.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "a color of its own, not of the theme"})
			}
			if m := cssRadius.FindStringSubmatch(line); css && m != nil && digit.MatchString(m[1]) && !strings.Contains(m[1], "var(") && strings.TrimSpace(m[1]) != "0" {
				out = append(out, Violation{rel, i + 1, "a border-radius of its own, not of the theme"})
			}
			if css && touchFloor.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "a touch floor the Look's small font shrinks: write calc(44px)"})
			}
			if tsx && (jsxRadius.MatchString(line) || jsRadius.MatchString(line)) {
				out = append(out, Violation{rel, i + 1, "a radius of its own, not of the theme"})
			}
		}
		return nil
	})
	return out, err
}

var (
	dataAttr = regexp.MustCompile(`\[(data-[a-z0-9-]+)`)
	deckVar  = regexp.MustCompile(`^--deck-[a-z0-9-]+$`)
)

// Undrawn finds in schemas/theme.json a part, class or token the client draws nothing by: an attribute of its selector
// or a --deck-* variable that no file of web/src reads.
func Undrawn(root string) ([]Violation, error) {
	raw, err := os.ReadFile(filepath.Join(root, "schemas", "theme.json"))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Catalog struct {
			Tokens  map[string]struct{ Var string }      `json:"tokens"`
			Classes map[string]string                    `json:"classes"`
			Parts   map[string]struct{ Selector string } `json:"parts"`
		} `json:"catalog"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var client strings.Builder
	err = filepath.WalkDir(filepath.Join(root, "web", "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.ContainsFunc([]string{".ts", ".tsx", ".css"}, func(x string) bool { return strings.HasSuffix(path, x) }) {
			return err
		}
		b, err := os.ReadFile(path)
		client.Write(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	text := client.String()
	var out []Violation
	// line is the line of the catalog's entry that starts with key.
	line := func(key string) int {
		return strings.Count(string(raw[:max(strings.Index(string(raw), key), 0)]), "\n") + 1
	}
	attr := func(what, name, sel, key string) {
		for _, m := range dataAttr.FindAllStringSubmatch(sel, -1) {
			if !strings.Contains(text, m[1]) {
				out = append(out, Violation{"schemas/theme.json", line(key), fmt.Sprintf("the %s %s names %s, which no client file draws", what, name, m[1])})
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(doc.Catalog.Classes)) {
		attr("class", n, doc.Catalog.Classes[n], fmt.Sprintf("%q: %q", n, doc.Catalog.Classes[n]))
	}
	for _, n := range slices.Sorted(maps.Keys(doc.Catalog.Parts)) {
		attr("part", n, doc.Catalog.Parts[n].Selector, fmt.Sprintf(`%q: {"selector"`, n))
	}
	for _, n := range slices.Sorted(maps.Keys(doc.Catalog.Tokens)) {
		v := doc.Catalog.Tokens[n].Var
		if deckVar.MatchString(v) && !regexp.MustCompile(regexp.QuoteMeta(v)+`([^a-z0-9:-]|$)`).MatchString(text) {
			out = append(out, Violation{"schemas/theme.json", line(fmt.Sprintf(`%q: {"var"`, n)), fmt.Sprintf("the token %s sets %s, which no client file reads", n, v)})
		}
	}
	return out, nil
}
