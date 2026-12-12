package theme

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// scales are the steps of every size of the client on one grid, the one table of corners and how the one shadow
// recipe of a theme becomes its levels. spec: SCR-028, DSCR-024
type scales struct {
	Unit    float64            `json:"unit"`
	Spacing map[string]float64 `json:"spacing"`
	Control map[string]float64 `json:"control"`
	Icon    map[string]float64 `json:"icon"`
	Stroke  float64            `json:"stroke"`
	Line    map[string]float64 `json:"line"`
	Heading map[string]float64 `json:"heading-line"`
	Weight  map[string]float64 `json:"weight"`
	Corner  map[string]float64 `json:"corner"`
	Levels  map[string]float64 `json:"levels"`
	Shadows map[string]string  `json:"shadows"`
	Sizes   map[string][]any   `json:"sizes"`
}

var mantineScale = regexp.MustCompile(`^--mantine-(?:font-weight-([a-z]+)|line-height-([a-z]+)|(h\d)-line-height)$`)

// scaled is the value of a scale a variable of Mantine's stands for: a weight, a line height of text or of a heading.
func (s scales) scaled(v string) (string, bool) {
	g := mantineScale.FindStringSubmatch(v)
	if g == nil {
		return "", false
	}
	for i, m := range []map[string]float64{s.Weight, s.Line, s.Heading} {
		if n, ok := m[g[i+1]]; ok {
			return num(n), true
		}
	}
	return "", false
}

// num is a number as CSS writes it.
func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// rem is a length of px on the grid as the client scales it by the Look's font.
func rem(px float64) string {
	if px == 0 {
		return "0"
	}
	return "calc(" + num(px/16) + "rem * var(--mantine-scale))"
}

// px is the number of a length in px, false for any other value.
func px(v string) (float64, bool) {
	n, ok := strings.CutSuffix(strings.TrimSpace(v), "px")
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(n, 64)
	return f, err == nil
}

// size is a part's size: the sum of the steps and lengths its catalog entry names.
func (s scales) size(part string) float64 {
	var sum float64
	for _, e := range s.Sizes[part] {
		switch e := e.(type) {
		case float64:
			sum += e
		case string:
			kind, step, _ := strings.Cut(e, ".")
			sum += map[string]map[string]float64{"control": s.Control, "spacing": s.Spacing, "icon": s.Icon}[kind][step]
		}
	}
	return sum
}

// roundness is the factor of the theme's corners: its own, else 1.
func (t *Theme) roundness() float64 {
	if t.Roundness != nil {
		return *t.Roundness
	}
	return 1
}

// corner is a role's radius in a theme; round parts stay round until its roundness is 0. In CSS it is a length, which
// calc takes at 0 too.
func (t *Theme) corner(role string, css bool) string {
	f := t.roundness()
	v := Catalog.Scales.Corner[role] * f
	switch {
	case f == 0 && css:
		return "0px"
	case f == 0:
		return "0"
	case role == "pill":
		return num(Catalog.Scales.Corner[role]) + "px"
	case css:
		return rem(v)
	}
	return num(v) + "px"
}

// steps writes the scales a theme does not set and the corners its roundness gives, the same in both schemes.
func (t *Theme) steps(b *strings.Builder) {
	s, f := Catalog.Scales, t.roundness()
	b.WriteString(Root + " {\n")
	for _, kind := range []struct {
		name  string
		steps map[string]float64
	}{{"control", s.Control}, {"icon", s.Icon}} {
		for _, k := range slices.Sorted(maps.Keys(kind.steps)) {
			fmt.Fprintf(b, "  --deck-%s-%s: %s;\n", kind.name, k, rem(kind.steps[k]))
		}
	}
	fmt.Fprintf(b, "  --deck-icon-stroke: %s;\n", num(s.Stroke))
	for _, p := range slices.Sorted(maps.Keys(s.Sizes)) {
		fmt.Fprintf(b, "  --deck-size-%s: %s;\n", p, rem(s.size(p)))
	}
	for _, role := range slices.Sorted(maps.Keys(s.Corner)) {
		fmt.Fprintf(b, "  --deck-corner-%s: %s;\n", role, t.corner(role, true))
	}
	for _, k := range []string{"xs", "sm", "md", "lg", "xl"} {
		r, _ := px(Catalog.Radii[k])
		fmt.Fprintf(b, "  --mantine-radius-%s: %s;\n", k, rem(r*f))
	}
	b.WriteString("  --mantine-radius-default: var(--deck-corner-control);\n}\n")
}

// times is a length of the recipe at a level: a length in px scaled on the grid, any other in calc.
func times(v string, m float64, css bool) string {
	n, ok := px(v)
	switch {
	case v == "0":
		return "0"
	case ok && css:
		return rem(n * m)
	case ok:
		return num(n*m) + "px"
	case css:
		return "calc(" + v + " * " + num(m) + " * var(--mantine-scale))"
	}
	return "calc(" + v + " * " + num(m) + ")"
}

// level is the shadow of a level, 1 to 3, drawn from the recipe: its offset, blur and spread grow by the level.
func level(toks map[string]string, lvl string, css bool) string {
	m := Catalog.Scales.Levels[lvl]
	var parts []string
	for _, v := range fields(toks["shadow-offset"]) {
		parts = append(parts, times(v, m, css))
	}
	for _, n := range []string{"shadow-blur", "shadow-spread"} {
		parts = append(parts, times(toks[n], m, css))
	}
	return strings.Join(append(parts, toks["shadow-color"]), " ")
}

// fields are the words of a value, a function with its spaces one word.
func fields(v string) []string {
	var out []string
	depth, start := 0, -1
	for i, r := range v + " " {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ' ' && depth == 0:
			if start >= 0 {
				out = append(out, v[start:i])
			}
			start = -1
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return out
}

// inputVar is a var() a token may name: an input of deck's shadows has no variable and stands in by its value.
var inputVar = regexp.MustCompile(`var\(\s*--([a-z0-9-]+)\s*\)`)

// inline puts in a token's value the inputs of the recipe it names.
func inline(v string, toks map[string]string) string {
	return inputVar.ReplaceAllStringFunc(v, func(m string) string {
		n := inputVar.FindStringSubmatch(m)[1]
		if d, ok := Catalog.Tokens[n]; ok && d.Var == "" {
			return toks[n]
		}
		return m
	})
}
