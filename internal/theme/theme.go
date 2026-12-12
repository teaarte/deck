// Package theme reads the themes of deck: documents of tokens, parts and limited CSS checked before they are saved.
package theme

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"deck2/schemas"
)

// Theme is a theme as its document holds it.
type Theme struct {
	Version int               `json:"version"`
	Title   map[string]string `json:"title"`
	Mood    string            `json:"mood"`
	Schemes []string          `json:"schemes,omitempty"`
	Accent  string            `json:"accent,omitempty"`
	Font    Font              `json:"font"`
	Radius  string            `json:"radius,omitempty"`
	// Roundness scales every corner of the one table; nil reads it from Radius.
	Roundness *float64                     `json:"roundness,omitempty"`
	Density   string                       `json:"density,omitempty"`
	Tokens    map[string]string            `json:"tokens,omitempty"`
	Light     map[string]string            `json:"light,omitempty"`
	Dark      map[string]string            `json:"dark,omitempty"`
	Parts     map[string]map[string]string `json:"parts,omitempty"`
	CSS       string                       `json:"css,omitempty"`
	// Retired are the names deck no longer reads that Parse left out of a theme, each with what stands for it now.
	Retired []string `json:"-"`
}

type Font struct {
	Text     string `json:"text,omitempty"`
	Headings string `json:"headings,omitempty"`
}

// Look is a theme as the client applies it: the CSS of its tokens, parts and own rules, and what Mantine takes.
type Look struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Mood    string   `json:"mood"`
	Schemes []string `json:"schemes"`
	Accent  string   `json:"accent,omitempty"`
	Font    Font     `json:"font"`
	Radius  string   `json:"radius"`
	Density string   `json:"density"`
	CSS     string   `json:"css"`
	// Images are the pictures of the theme by slot, as covers are: the backdrop and the pattern.
	Images map[string]any `json:"images"`
	// Tokens are its design tokens by scheme, named by MCP Apps' style variables, each value resolved.
	Tokens map[string]map[string]string `json:"tokens"`
	// Problems are what a check of today refuses in it; the client gets the theme without those parts.
	Problems []string `json:"problems,omitempty"`
}

type tokenDef struct {
	Var   string `json:"var"`
	Desc  string `json:"desc"`
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

type partDef struct {
	Selector string `json:"selector"`
}

// Catalog is what a theme may name: tokens, variables, classes and parts; and the standard tokens it gives. Surfaces
// are the classes the client draws, whose look is their material in the tokens; corners their radii by the theme's.
var Catalog struct {
	Standard map[string]tokenDef          `json:"standard"`
	Radii    map[string]string            `json:"radii"`
	Scales   scales                       `json:"scales"`
	Corners  map[string]map[string]string `json:"corners"`
	Tokens   map[string]tokenDef          `json:"tokens"`
	Vars     map[string]string            `json:"vars"`
	Classes  map[string]string            `json:"classes"`
	Surfaces []string                     `json:"surfaces"`
	Parts    map[string]partDef           `json:"parts"`
}

// Palette is deck's colors and the accents a device picks from.
var Palette struct {
	Colors  map[string][]string `json:"colors"`
	Accents []string            `json:"accents"`
}

var schema = func() *jsonschema.Schema {
	var raw struct {
		Catalog json.RawMessage `json:"catalog"`
	}
	if err := json.Unmarshal(schemas.Theme, &raw); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw.Catalog, &Catalog); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(schemas.Palette, &Palette); err != nil {
		panic(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemas.Theme))
	if err != nil {
		panic(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("mem://deck-theme.json", doc); err != nil {
		panic(err)
	}
	return c.MustCompile("mem://deck-theme.json")
}()

// Default is the theme a deck wears until the owner picks another.
const Default = "juce"

// CheckName refuses a name a theme cannot have.
func CheckName(name string) error {
	if !schemas.ThemeName.MatchString(name) {
		return fmt.Errorf("a theme name is lowercase letters, digits and -, up to 40: %q", name)
	}
	return nil
}

// DocName is the name of the document of a theme.
func DocName(name string) string { return "themes/" + name + ".json" }

// NameOf is the theme a document name holds, empty for another document.
func NameOf(doc string) string {
	if n, ok := strings.CutPrefix(doc, "themes/"); ok {
		if n, ok := strings.CutSuffix(n, ".json"); ok && schemas.ThemeName.MatchString(n) {
			return n
		}
	}
	return ""
}

//go:embed shipped
var shipped embed.FS

// Slots are the pictures a theme may have: the page behind and a tile repeated over it.
var Slots = []string{"backdrop", "pattern"}

// Shipped is a picture deck ships with a theme, <slot>-<scheme>.webp, nil for none.
func Shipped(name, file string) []byte {
	if schemas.ThemeName.MatchString(name) && path.Base(file) == file && strings.HasSuffix(file, ".webp") {
		if b, err := shipped.ReadFile("shipped/" + name + "/" + file); err == nil {
			return b
		}
	}
	return nil
}

// Builtin is the text of a theme deck ships, nil for none.
func Builtin(name string) []byte {
	b, err := shipped.ReadFile("shipped/" + name + ".json")
	if err != nil {
		return nil
	}
	return b
}

// Builtins are the names of the themes deck ships.
func Builtins() []string {
	es, _ := shipped.ReadDir("shipped")
	var out []string
	for _, e := range es {
		if n, ok := strings.CutSuffix(e.Name(), ".json"); ok && !e.IsDir() {
			out = append(out, n)
		}
	}
	return out
}

// Parse reads a theme by its schema; a theme that fails it cannot be worn. The names deck no longer reads are left
// out and said in Retired.
func Parse(raw []byte) (*Theme, error) {
	raw, retired := lift(raw)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("theme: %w", err)
	}
	if err := schema.Validate(doc); err != nil {
		return nil, fmt.Errorf("theme does not match its schema: %w", err)
	}
	var t Theme
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("theme: %w", err)
	}
	if len(t.Schemes) == 0 {
		t.Schemes = []string{"light", "dark"}
	}
	t.Retired = retired
	return &t, nil
}

// surfaceParts are the parts that became surfaces the client draws, each with the tokens of its material.
var surfaceParts = map[string]string{"card": "block, block-radius, block-shadow", "tile": "tile, tile-radius, tile-shadow",
	"widget": "widget-card", "dialog": "dialog, dialog-radius, dialog-shadow"}

// Paced are the durations of a theme before the motion tokens, by the token each is now.
var Paced = map[string]string{"duration-press": "motion-quick", "duration-hover": "motion-quick", "duration-chevron": "motion-base",
	"duration-grow": "motion-base", "duration-travel": "motion-move", "duration-island-grow": "motion-spring"}

// Rounded is the island's corners before one token: the calm radius it is now, the open one that follows it.
var Rounded = map[string]string{"island-calm-radius": "island-radius"}

// Unrounded are the island's corners no theme sets: they follow island-radius.
var Unrounded = []string{"island-open"}

// lift takes out of a theme the tokens deck no longer reads and the parts that are surfaces now, and names each;
// any other text as it is.
func lift(raw []byte) ([]byte, []string) {
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return raw, nil
	}
	var out []string
	edit := func(key string, f func(map[string]json.RawMessage)) {
		var m map[string]json.RawMessage
		if doc[key] == nil || json.Unmarshal(doc[key], &m) != nil {
			return
		}
		n := len(out)
		f(m)
		if len(out) > n {
			doc[key], _ = json.Marshal(m)
		}
	}
	for _, k := range []string{"tokens", "light", "dark"} {
		edit(k, func(m map[string]json.RawMessage) {
			if _, ok := m["island"]; ok {
				delete(m, "island")
				out = append(out, k+": island is the token panel now")
			}
			for _, names := range []map[string]string{Paced, Rounded} {
				for _, old := range slices.Sorted(maps.Keys(names)) {
					if v, ok := m[old]; ok {
						delete(m, old)
						if _, has := m[names[old]]; !has {
							m[names[old]] = v
						}
						out = append(out, fmt.Sprintf("%s: %s is the token %s now", k, old, names[old]))
					}
				}
			}
			for _, n := range Unrounded {
				if _, ok := m[n]; ok {
					delete(m, n)
					out = append(out, fmt.Sprintf("%s: %s is no token now: the island's open corners follow island-radius", k, n))
				}
			}
			for _, n := range []string{"tile-veil", "toast", "toast-text", "cockpit", "widget-row-gap"} {
				if _, ok := m[n]; ok {
					delete(m, n)
					out = append(out, fmt.Sprintf("%s: %s is no token now: deck draws nothing by it", k, n))
				}
			}
		})
	}
	edit("parts", func(m map[string]json.RawMessage) {
		if _, ok := m["island"]; ok {
			delete(m, "island")
			out = append(out, "parts: deck draws the island black in every theme; a theme sets nothing for it")
		}
		for _, p := range slices.Sorted(maps.Keys(surfaceParts)) {
			if _, ok := m[p]; ok {
				delete(m, p)
				out = append(out, fmt.Sprintf("parts: %s is a surface the client draws: set its material in tokens (%s)", p, surfaceParts[p]))
			}
		}
		var tabs map[string]json.RawMessage
		if m["tabs"] == nil || json.Unmarshal(m["tabs"], &tabs) != nil {
			return
		}
		n := len(out)
		for _, k := range []string{"background", "radius", "shadow"} {
			if _, ok := tabs[k]; ok {
				delete(tabs, k)
				out = append(out, fmt.Sprintf("parts: tabs.%s is the material of the tabs: set it in tokens (tabs, tabs-radius, tabs-shadow)", k))
			}
		}
		if len(out) > n {
			m["tabs"], _ = json.Marshal(tabs)
		}
	})
	if len(out) == 0 {
		return raw, nil
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return raw, nil
	}
	return b, out
}

// tokens are the tokens of a scheme: the defaults, then the theme's for both, then its own for the scheme.
func (t *Theme) tokens(scheme string) map[string]string {
	out := map[string]string{}
	for n, d := range Catalog.Tokens {
		out[n] = d.Light
		if scheme == "dark" {
			out[n] = d.Dark
		}
	}
	maps.Copy(out, t.Tokens)
	if scheme == "dark" {
		maps.Copy(out, t.Dark)
	} else {
		maps.Copy(out, t.Light)
	}
	return out
}

var partProps = map[string]string{"shadow": "box-shadow", "border": "border", "background": "background", "transform": "text-transform",
	"weight": "font-weight", "spacing": "letter-spacing"}

func radius(v string) string {
	switch v {
	case "xs", "sm", "md", "lg", "xl":
		return "var(--mantine-radius-" + v + ")"
	}
	return v
}

// Wear is the look of a theme; problems name what deck's checks refuse in it, left out of the look.
func (t *Theme) Wear(name, lang string) Look {
	l := Look{Name: name, Title: t.Title["en"], Mood: t.Mood, Schemes: t.Schemes, Accent: t.Accent, Font: t.Font,
		Radius: cmp.Or(t.Radius, "md"), Density: cmp.Or(t.Density, "default"), Images: map[string]any{}}
	if s := t.Title[lang]; s != "" {
		l.Title = s
	}
	if !slices.Contains(Palette.Accents, t.Accent) && t.Accent != "" {
		l.Problems = append(l.Problems, fmt.Sprintf("accent: no accent %s; the accents are %s", t.Accent, strings.Join(Palette.Accents, ", ")))
		l.Accent = ""
	}
	for _, f := range []*string{&l.Font.Text, &l.Font.Headings} {
		if *f == "" {
			continue
		}
		v, err := Value(*f)
		if err != nil || strings.ContainsAny(*f, "(;{}") {
			l.Problems = append(l.Problems, fmt.Sprintf("font: %q is no font stack", *f))
			*f = ""
			continue
		}
		*f = v
	}
	if t.roundness() == 0 {
		l.Radius = "0"
	}
	var b strings.Builder
	t.steps(&b)
	worn := map[string]map[string]string{}
	for _, scheme := range t.Schemes {
		toks := t.tokens(scheme)
		if len(fields(toks["shadow-offset"])) != 2 {
			l.Problems = append(l.Problems, fmt.Sprintf("%s: shadow-offset: %q is no offset: two lengths, x and y", scheme, toks["shadow-offset"]))
			toks["shadow-offset"] = Catalog.Tokens["shadow-offset"].of(scheme)
		}
		b.WriteString(roots[scheme] + " {\n")
		checked := map[string]string{}
		for _, n := range slices.Sorted(maps.Keys(toks)) {
			if toks[n] == "" {
				continue
			}
			toks[n] = inline(toks[n], toks)
			v, err := Value(toks[n])
			if err != nil {
				l.Problems = append(l.Problems, fmt.Sprintf("%s: %s: %v", scheme, n, err))
				toks[n] = inline(Catalog.Tokens[n].of(scheme), toks)
				if Catalog.Tokens[n].Var == "" {
					checked[n], _ = Value(toks[n])
				}
				continue
			}
			if strings.HasSuffix(n, "-radius") {
				v = radius(v)
			}
			if Catalog.Tokens[n].Var == "" {
				checked[n] = v
				continue
			}
			fmt.Fprintf(&b, "  %s: %s;\n", Catalog.Tokens[n].Var, v)
		}
		for _, k := range slices.Sorted(maps.Keys(Catalog.Scales.Shadows)) {
			fmt.Fprintf(&b, "  --mantine-shadow-%s: %s;\n", k, level(checked, Catalog.Scales.Shadows[k], true))
		}
		for _, s := range slices.Sorted(maps.Keys(Catalog.Corners)) {
			if toks[s+"-radius"] == "" {
				fmt.Fprintf(&b, "  --deck-%s-radius: %s;\n", s, Catalog.Corners[s][l.Radius])
			}
		}
		for _, n := range slices.Sorted(maps.Keys(Catalog.Standard)) {
			if v, err := Value(Catalog.Standard[n].of(scheme)); err == nil {
				fmt.Fprintf(&b, "  %s: %s;\n", Host(n), v)
			}
		}
		b.WriteString("}\n")
		worn[scheme] = toks
	}
	l.Problems = append(l.Problems, t.Retired...)
	for _, p := range slices.Sorted(maps.Keys(t.Parts)) {
		def := Catalog.Parts[p]
		var rules []string
		for _, k := range slices.Sorted(maps.Keys(t.Parts[p])) {
			v, err := Value(t.Parts[p][k])
			if err != nil {
				l.Problems = append(l.Problems, fmt.Sprintf("parts: %s.%s: %v", p, k, err))
				continue
			}
			if k == "radius" {
				rules = append(rules, "border-radius: "+radius(v))
			} else {
				rules = append(rules, partProps[k]+": "+v)
			}
		}
		if len(rules) > 0 {
			fmt.Fprintf(&b, "%s %s { %s; }\n", Root, def.Selector, strings.Join(rules, "; "))
		}
	}
	l.Tokens = l.resolve(t, worn)
	rules, problems := Compile(t.CSS)
	b.WriteString(rules)
	l.CSS = b.String()
	l.Problems = append(l.Problems, problems...)
	l.Problems = append(l.Problems, t.Contrast()...)
	return l
}

func (d tokenDef) of(scheme string) string {
	if scheme == "dark" {
		return d.Dark
	}
	return d.Light
}

// Host is the variable of the page that holds a standard token for the frames of custom blocks, by deck's variables.
func Host(standard string) string { return "--deck-host-" + strings.TrimPrefix(standard, "--") }

// resolve gives the standard tokens of each scheme as values: deck's tokens, the accent, the palette and the radii in
// them resolved, a color reduced to its hex. A scheme the theme lacks takes the other's.
func (l *Look) resolve(t *Theme, worn map[string]map[string]string) map[string]map[string]string {
	f := t.roundness()
	scale := func(k string) string {
		r, _ := px(Catalog.Radii[k])
		return num(r*f) + "px"
	}
	vars := map[string]string{"radius": t.corner("control", false), "font-text": l.Font.Text}
	for _, k := range []string{"xs", "sm", "md", "lg", "xl"} {
		vars["radius-"+k] = scale(k)
	}
	for role := range Catalog.Scales.Corner {
		vars["corner-"+role] = t.corner(role, false)
	}
	accent := cmp.Or(l.Accent, Palette.Accents[0])
	out := map[string]map[string]string{}
	for _, scheme := range []string{"light", "dark"} {
		toks := worn[scheme]
		if toks == nil {
			toks = worn[l.Schemes[0]]
		}
		r := &resolver{cs: colors{tokens: maps.Clone(toks), accent: accent}}
		maps.Copy(r.cs.tokens, vars)
		for _, lvl := range []string{"1", "2", "3"} {
			r.cs.tokens["shadow-"+lvl] = level(toks, lvl, false)
		}
		for s, corners := range Catalog.Corners {
			v := cmp.Or(toks[s+"-radius"], corners[l.Radius])
			if Catalog.Radii[v] != "" {
				v = scale(v)
			}
			r.cs.tokens[s+"-radius"] = v
		}
		out[scheme] = map[string]string{}
		for n, d := range Catalog.Standard {
			out[scheme][n] = r.value(d.of(scheme), 0)
		}
	}
	return out
}

// hex is the color as #rrggbb, or #rrggbbaa when it is not opaque.
func (c rgba) hex() string {
	b := func(v float64) int { return int(math.Round(min(max(v, 0), 1) * 255)) }
	if b(c.a) == 255 {
		return fmt.Sprintf("#%02x%02x%02x", b(c.r), b(c.g), b(c.b))
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", b(c.r), b(c.g), b(c.b), b(c.a))
}

// resolver puts the values a var() names in a value of one scheme.
type resolver struct{ cs colors }

func (r *resolver) value(v string, depth int) string {
	if c, err := r.cs.color(v); err == nil {
		return c.hex()
	}
	if depth > 8 {
		return v
	}
	var b strings.Builder
	for {
		i := strings.Index(v, "var(")
		if i < 0 {
			break
		}
		end, level := -1, 0
		for j := i + 3; j < len(v) && end < 0; j++ {
			switch v[j] {
			case '(':
				level++
			case ')':
				if level--; level == 0 {
					end = j
				}
			}
		}
		if end < 0 {
			break
		}
		name, fallback, _ := strings.Cut(v[i+4:end], ",")
		got := r.named(strings.TrimSpace(name))
		if got == "" {
			got = strings.TrimSpace(fallback)
		}
		b.WriteString(v[:i])
		if got == "" {
			b.WriteString(v[i : end+1])
		} else {
			b.WriteString(r.value(got, depth+1))
		}
		v = v[end+1:]
	}
	b.WriteString(v)
	return b.String()
}

// named is what a variable stands for in the scheme, empty for one deck does not know.
func (r *resolver) named(name string) string {
	if v, ok := r.cs.tokens[strings.TrimPrefix(name, "--")]; ok {
		return v
	}
	if c, err := r.cs.variable(name); err == nil {
		return c.hex()
	}
	return ""
}

// Least is the contrast text needs on its background; Dot what a dot of attention needs.
const (
	Least = 4.5
	Dot   = 3.0
)

// Contrast names the pairs of text and background that read under Least in a scheme with some accent.
func (t *Theme) Contrast() []string {
	var out []string
	for _, scheme := range t.Schemes {
		toks := t.tokens(scheme)
		worst, best := map[string]float64{}, map[string]float64{}
		with := map[string]string{}
		for _, accent := range Palette.Accents {
			cs := &colors{tokens: toks, accent: accent}
			pairs, err := cs.pairs(scheme)
			if err != nil {
				return append(out, fmt.Sprintf("%s: %v", scheme, err))
			}
			for k, r := range pairs {
				if w, ok := worst[k]; !ok || r < w {
					worst[k], with[k] = r, accent
				}
				best[k] = max(best[k], r)
			}
		}
		for _, k := range slices.Sorted(maps.Keys(worst)) {
			need, what := Least, "text"
			if strings.HasPrefix(k, "attention-") {
				need, what = Dot, "a dot"
			}
			switch {
			case worst[k] >= need:
			case best[k]-worst[k] > 0.05:
				out = append(out, fmt.Sprintf("%s: %s reads %.1f:1 with the accent %s; %s needs %.1f:1", scheme, k, worst[k], with[k], what, need))
			default:
				out = append(out, fmt.Sprintf("%s: %s reads %.1f:1; %s needs %.1f:1", scheme, k, worst[k], what, need))
			}
		}
	}
	return out
}

// pairs is the contrast of text and dimmed on each surface they sit on, of the text of a card without a cover under its
// shade, and of the running dot on body.
func (cs *colors) pairs(scheme string) (map[string]float64, error) {
	base := rgba{1, 1, 1, 1}
	if scheme == "dark" {
		base = rgba{0, 0, 0, 1}
	}
	get := func(n string) ([]rgba, error) {
		v, err := cs.stops(cs.tokens[n])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		return v, nil
	}
	canvas, err := get("canvas")
	if err != nil {
		return nil, err
	}
	surfaces := map[string][]rgba{}
	for i := range canvas {
		canvas[i] = canvas[i].over(base)
	}
	surfaces["canvas"] = canvas
	for _, n := range []string{"body", "panel", "block", "dialog", "tabs"} {
		if cs.tokens[n] == "" {
			continue
		}
		cs, err := get(n)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			for _, under := range canvas {
				surfaces[n] = append(surfaces[n], c.over(under))
			}
		}
	}
	out := map[string]float64{}
	least := func(k string, fg rgba, bgs []rgba) {
		for _, bg := range bgs {
			if r := contrast(fg, bg); out[k] == 0 || r < out[k] {
				out[k] = r
			}
		}
	}
	shade := []rgba{{}}
	if cs.tokens["tile-shade"] != "none" {
		if shade, err = get("tile-shade"); err != nil {
			return nil, err
		}
	}
	for _, pair := range [][3]string{{"tile-text", "tile", "tile-shade"}, {"text", "widget-card", ""}, {"attention-done", "body", ""}} {
		if cs.tokens[pair[1]] == "" {
			continue
		}
		fg, err := cs.color(cs.tokens[pair[0]])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pair[0], err)
		}
		bgs, err := get(pair[1])
		if err != nil {
			return nil, err
		}
		for i := range bgs {
			bgs[i] = bgs[i].over(base)
			if pair[2] != "" {
				bgs[i] = shade[len(shade)-1].over(bgs[i])
			}
		}
		least(pair[0]+" on "+pair[1], fg, bgs)
	}
	for _, fg := range []string{"text", "dimmed"} {
		c, err := cs.color(cs.tokens[fg])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fg, err)
		}
		for n, bgs := range surfaces {
			if fg == "dimmed" && n == "canvas" {
				continue
			}
			least(fg+" on "+n, c, bgs)
		}
	}
	return out, nil
}
