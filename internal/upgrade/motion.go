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
var motion = goose.NewGoMigration(112, &goose.GoFunc{RunTx: toMotion}, nil)

func toMotion(ctx context.Context, tx *sql.Tx) error {
	themes, err := themeRevisions(ctx, tx)
	if err != nil {
		return err
	}
	return renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if !themes[id] {
			return v
		}
		return raiseMotion(v)
	})
}

var pacedVar = regexp.MustCompile(`var\(\s*--(duration-(?:press|hover|chevron|grow|travel|island-grow))\b`)

// raiseMotion is a stored theme with its durations as the motion tokens, in their place, and its CSS reading them;
// any other text as it is.
func raiseMotion(text string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	d, ok := readTheme(top)
	if !ok {
		return text
	}
	for _, s := range d.schemes {
		for _, old := range slices.Sorted(maps.Keys(theme.Paced)) {
			v, ok := s.vals[old]
			if !ok {
				continue
			}
			d.changed = true
			delete(s.vals, old)
			i := slices.Index(s.keys, old)
			if _, has := s.vals[theme.Paced[old]]; has {
				s.keys = slices.Delete(s.keys, i, i+1)
				continue
			}
			s.keys[i] = theme.Paced[old]
			s.vals[theme.Paced[old]] = v
		}
	}
	if css := pacedVar.ReplaceAllStringFunc(d.css, func(m string) string {
		old := pacedVar.FindStringSubmatch(m)[1]
		return "var(--" + theme.Paced[old]
	}); css != d.css {
		d.css, d.changed = css, true
	}
	if !d.changed {
		return text
	}
	return d.write(top, text)
}
