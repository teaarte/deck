package upgrade

import (
	"context"
	"database/sql"
	"maps"
	"regexp"
	"slices"

	"github.com/pressly/goose/v3"

	"deck2/internal/theme"
)

// motion raises the stored themes to the motion tokens: each duration of before is the token that stands for it.
var motion = goose.NewGoMigration(112, &goose.GoFunc{RunTx: themesBy(raiseMotion)}, nil)

// island raises the stored themes to the island's one radius: the calm one is island-radius, the open one goes.
var island = goose.NewGoMigration(114, &goose.GoFunc{RunTx: themesBy(raiseIsland)}, nil)

// themesBy is a migration that rewrites each stored theme's text by raise.
func themesBy(raise func(string) string) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, tx *sql.Tx) error {
		themes, err := themeRevisions(ctx, tx)
		if err != nil {
			return err
		}
		return renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
			if !themes[id] {
				return v
			}
			return raise(v)
		})
	}
}

var pacedVar = regexp.MustCompile(`var\(\s*--(duration-(?:press|hover|chevron|grow|travel|island-grow))\b`)

// raiseMotion is a stored theme with its durations as the motion tokens, in their place, and its CSS reading them;
// any other text as it is.
func raiseMotion(text string) string {
	return renameTokens(text, theme.Paced, nil, pacedVar, func(old string) string { return "var(--" + theme.Paced[old] })
}

var roundedVar = regexp.MustCompile(`var\(\s*--(island-calm-radius|island-open)\b\s*\)`)

// raiseIsland is a stored theme with its calm island's corners as island-radius and the open ones gone, its CSS
// reading the open corners in proportion; any other text as it is.
func raiseIsland(text string) string {
	return renameTokens(text, theme.Rounded, theme.Unrounded, roundedVar, func(old string) string {
		if old == "island-open" {
			return "calc(var(--island-radius) * 26 / 18)"
		}
		return "var(--" + theme.Rounded[old] + ")"
	})
}

// renameTokens is a stored theme with each token of renamed by its new name in its place (one set by both keeps the
// new), those of gone dropped, and each match of css in its CSS by to of the name it captured.
func renameTokens(text string, renamed map[string]string, gone []string, css *regexp.Regexp, to func(string) string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	d, ok := readTheme(top)
	if !ok {
		return text
	}
	for _, s := range d.schemes {
		for _, old := range slices.Sorted(maps.Keys(renamed)) {
			v, ok := s.vals[old]
			if !ok {
				continue
			}
			d.changed = true
			delete(s.vals, old)
			i := slices.Index(s.keys, old)
			if _, has := s.vals[renamed[old]]; has {
				s.keys = slices.Delete(s.keys, i, i+1)
				continue
			}
			s.keys[i] = renamed[old]
			s.vals[renamed[old]] = v
		}
		for _, old := range gone {
			if _, ok := s.vals[old]; ok {
				d.changed = true
				delete(s.vals, old)
				s.keys = slices.DeleteFunc(s.keys, func(x string) bool { return x == old })
			}
		}
	}
	if out := css.ReplaceAllStringFunc(d.css, func(m string) string { return to(css.FindStringSubmatch(m)[1]) }); out != d.css {
		d.css, d.changed = out, true
	}
	if !d.changed {
		return text
	}
	return d.write(top, text)
}
