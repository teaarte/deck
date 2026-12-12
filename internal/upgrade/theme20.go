package upgrade

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/pressly/goose/v3"

	"deck2/internal/theme"
)

// theme20 raises the stored themes to the shadow recipe, the edge and the roundness: the shadows, corners, radius and
// sizes of surfaces and parts go, the CSS reads the levels and corner roles.
var theme20 = goose.NewGoMigration(117, &goose.GoFunc{RunTx: themesBy(raiseTheme20)}, nil)

// raiseTheme20 is a stored theme raised by theme.Elevate and theme.Relevel, its members in their order and the
// roundness its corners and radius stood for where its radius was; any other text as it is.
func raiseTheme20(text string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	d, ok := readTheme(top)
	if !ok {
		return text
	}
	var radius string
	rounded := false
	for _, m := range top {
		switch m.key {
		case "radius":
			_ = json.Unmarshal(m.val, &radius)
		case "roundness":
			rounded = true
		}
	}
	schemes := map[string]map[string]string{}
	for k, s := range d.schemes {
		schemes[k] = s.vals
	}
	lines, round := theme.Elevate(schemes, radius)
	if len(lines) > 0 {
		d.changed = true
		for _, s := range d.schemes {
			s.keys = slices.DeleteFunc(s.keys, func(k string) bool { _, ok := s.vals[k]; return !ok })
			for _, k := range slices.Sorted(maps.Keys(s.vals)) {
				if !slices.Contains(s.keys, k) {
					s.keys = append(s.keys, k)
				}
			}
		}
	}
	if css, said := theme.Relevel(d.css); len(said) > 0 {
		d.css, d.changed = css, true
	}
	if !d.changed {
		return text
	}
	if round != nil && !rounded {
		top = roundness(top, *round)
	}
	top = slices.DeleteFunc(top, func(m member) bool { return m.key == "radius" })
	return d.write(top, text)
}

// roundness is a theme's members with its roundness after its radius, else before its density or tokens.
func roundness(top []member, f float64) []member {
	v, _ := json.Marshal(f)
	at := slices.IndexFunc(top, func(m member) bool { return m.key == "radius" }) + 1
	if at == 0 {
		at = slices.IndexFunc(top, func(m member) bool {
			return slices.Contains([]string{"density", "tokens", "light", "dark", "parts", "css"}, m.key)
		})
	}
	if at < 0 {
		at = len(top)
	}
	return slices.Insert(top, at, member{"roundness", v})
}
