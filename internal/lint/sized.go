package lint

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// themeDir holds the client's one home of sizes: the scales, the layers and the opacities; its components are checked.
const themeDir = "web/src/theme/"

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	// atRule is the prelude of a query, whose breakpoints CSS lets no variable name.
	atRule  = regexp.MustCompile(`@(?:media|container|supports)[^{]*`)
	cssDecl = regexp.MustCompile(`([a-z-]+)\s*:\s*([^;{}]*)`)
	// plainVar is a token read with no fallback of its own.
	plainVar = regexp.MustCompile(`var\(\s*--[\w-]+\s*\)`)
	length   = regexp.MustCompile(`(?:^|[^\w.#-])-?(\d*\.?\d+)(px|rem|em|pt)\b`)
	number   = regexp.MustCompile(`(?:^|[^\w.#-])-?(\d*\.?\d+)\b`)
	jsxSize  = regexp.MustCompile(`(?:^|\s)(size|stroke|strokeWidth|radius|bdrs|offset|width|height|gap|rowGap|columnGap|p|px|py|pt|pb|pl|pr|ps|pe|m|mx|my|mt|mb|ml|mr|ms|me|w|h|miw|mih|maw|mah|fz|fw|lh|zIndex|[a-z]\w*(?:Size|Width|Height))=(\{\{[^{}]*\}\}|\{[^{}]*\}|"[^"]*"|'[^']*')`)
	jsxStyle = regexp.MustCompile(`\bstyles?=\{\{`)
	jsKey    = regexp.MustCompile(`\b([a-zA-Z]+)\s*:\s*(-?\d*\.?\d+\b|'[^']*'|"[^"]*"|` + "`[^`]*`" + `|[A-Za-z_$][\w$]*\b)`)
	// numConst is a named number of a file, which a size prop or a style may stand for; art names its own.
	numConst = regexp.MustCompile(`(?m)^(?:export\s+)?const\s+([A-Za-z_$][\w$]*)\s*=\s*(-?\d*\.?\d+)\s*;`)
	ident    = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	// arithmetic is a value of names, numbers and operators alone, braced or not.
	arithmetic = regexp.MustCompile(`^\{?[\w$\s+\-*/().]*\}?$`)
	// templated is the expression in a template literal, not a size of its own.
	templated = regexp.MustCompile(`\$\{[^}]*\}`)
	// iconShare is a Tabler icon sized by a share of its box, by its size or its style's width or height.
	iconShare = regexp.MustCompile(`<Icon[A-Z]\w*\b[^<>]*?(?:\bsize=["'{][^"'{}]*%|style=\{\{[^{}]*\b(?:width|height)\s*:\s*['"][^'"]*%)`)
)

// shadowFn takes the call of a filter's shadow off its arguments.
var shadowFn = strings.NewReplacer("drop-shadow(", "", ")", "")

// sizedKeys are the style keys whose number is a size, by their CSS name.
var sizedKeys = []string{
	"gap", "row-gap", "column-gap", "padding", "margin", "inset", "top", "left", "right", "bottom", "width", "height",
	"min-width", "min-height", "max-width", "max-height", "flex-basis", "font-size", "line-height", "font-weight",
	"z-index", "opacity", "letter-spacing", "outline-offset", "border-radius",
}

// unitless are the style keys whose number React writes with no px.
var unitless = []string{"opacity", "z-index", "font-weight", "line-height"}

// sizedKey says a style key's number is a size: one of sizedKeys or the width of an edge.
func sizedKey(prop string) bool {
	edge := (strings.HasPrefix(prop, "border") || strings.HasPrefix(prop, "outline")) && strings.HasSuffix(prop, "width")
	return edge || slices.ContainsFunc(sizedKeys, func(s string) bool { return strings.HasPrefix(prop, s) })
}

// Sized finds in web/src, but the stylesheets and scripts of web/src/theme, a length, font size, line height, weight,
// z-index, shadow, opacity or icon share of its own; files of the exceptions pass. spec: SCR-028, DSCR-024
func Sized(root string) ([]Violation, error) {
	return SizedOf(root, exceptions["sized"])
}

// SizedOf is Sized by other exceptions, for the check of the check.
func SizedOf(root string, excepted []string) ([]Violation, error) {
	var found []place
	files := map[string][]span{}
	err := filepath.WalkDir(filepath.Join(root, "web", "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		css := strings.HasSuffix(rel, ".css")
		tsx := strings.HasSuffix(rel, ".tsx")
		ts := strings.HasSuffix(rel, ".ts") && !strings.HasSuffix(rel, ".gen.ts")
		if (!css && !tsx && !ts) || !tsx && strings.HasPrefix(rel, themeDir) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(b)
		files[rel] = nil
		line := func(at int) int { return 1 + strings.Count(text[:at], "\n") }
		named := map[string]string{}
		for _, m := range numConst.FindAllStringSubmatchIndex(text, -1) {
			named[text[m[2]:m[3]]] = text[m[4]:m[5]]
			files[rel] = append(files[rel], span{name: text[m[2]:m[3]], from: line(m[0]), upto: line(m[1])})
		}
		add := func(at int, symbol, why string) {
			found = append(found, place{file: rel, symbol: symbol, line: line(at), text: why})
		}
		if css {
			sizedCSS(text, func(at int, why string) { add(at, "", why) })
		} else {
			sizedJS(text, tsx, named, add)
		}
		return nil
	})
	out := outside("sized", found, excepted, files)
	slices.SortStableFunc(out, func(a, b Violation) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out, err
}

// blank replaces each match of re in text by spaces, keeping its newlines.
func blank(text string, re *regexp.Regexp) string {
	return re.ReplaceAllStringFunc(text, func(m string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return r
			}
			return ' '
		}, m)
	})
}

// sizedCSS adds the declarations of a stylesheet that set a size of their own.
func sizedCSS(text string, add func(int, string)) {
	text = blank(blank(text, cssComment), atRule)
	for _, m := range cssDecl.FindAllStringSubmatchIndex(text, -1) {
		prop, value := text[m[2]:m[3]], blank(text[m[4]:m[5]], plainVar)
		if why := sizedValue(prop, value); why != "" {
			at := m[4]
			if l := length.FindStringIndex(value); l != nil {
				at += l[0]
			}
			add(at, why)
		}
	}
}

// sizedValue says why a value of a property is a size of its own, or "" when it is not.
func sizedValue(prop, value string) string {
	edge := (strings.HasPrefix(prop, "border") || strings.HasPrefix(prop, "outline")) && !strings.HasSuffix(prop, "radius")
	switch {
	case strings.HasSuffix(prop, "shadow") || strings.Contains(value, "drop-shadow("):
		if v := strings.Trim(shadowFn.Replace(value), " \t\n,"); v != "" && v != "none" {
			return "a shadow of its own: take a level of the theme"
		}
		return ""
	case prop == "z-index":
		if nonZero(value) {
			return "a z-index of its own: name a layer of web/src/theme/base.css"
		}
		return ""
	case prop == "opacity":
		if v := strings.TrimSpace(value); v != "" && v != "0" && v != "1" && number.MatchString(v) {
			return "an opacity of its own: name one of web/src/theme/base.css"
		}
		return ""
	case prop == "font-weight":
		if number.MatchString(value) || strings.Contains(value, "bold") {
			return "a weight of its own: take one of the theme's weights"
		}
		return ""
	case prop == "line-height":
		if v := strings.TrimSpace(value); v != "1" && nonZero(v) {
			return "a line height of its own: take one of the theme's type scale"
		}
		return ""
	}
	switch {
	case !ownLength(value, edge):
		return ""
	case prop == "font-size":
		return "a font size of its own: take a step of the theme's type scale"
	}
	return "a length of its own: take a step of the theme's scales"
}

// ownLength says a value holds a length other than 0 and 1em, the text's own size; 1px and 2px pass on an edge,
// a width of a border or an outline, not its corners.
func ownLength(value string, edge bool) bool {
	for _, l := range length.FindAllStringSubmatch(" "+value, -1) {
		n, unit := l[1], l[2]
		if zero(n) || n == "1" && unit == "em" || edge && unit == "px" && (n == "1" || n == "2") {
			continue
		}
		return true
	}
	return false
}

// nonZero says a value holds a number other than 0.
func nonZero(value string) bool {
	for _, n := range number.FindAllStringSubmatch(value, -1) {
		if !zero(n[1]) {
			return true
		}
	}
	return false
}

func zero(n string) bool { return strings.Trim(n, "0.") == "" }

// resolved is a sum of names and numbers with the named numbers of its file put for their names, and the first name
// it put; another value stays as it is.
func resolved(value string, named map[string]string) (string, string) {
	first := ""
	if !arithmetic.MatchString(value) {
		return value, ""
	}
	return ident.ReplaceAllStringFunc(value, func(id string) string {
		n, ok := named[id]
		if !ok {
			return id
		}
		first = cmp.Or(first, id)
		return n
	}), first
}

// sizedJS adds the numeric size props of a component and the sizes of its inline style, a named number of the file
// standing for its number; a size by a name carries the name, so an exception of art may name it.
func sizedJS(text string, tsx bool, named map[string]string, add func(int, string, string)) {
	if tsx {
		for _, m := range iconShare.FindAllStringIndex(text, -1) {
			add(m[0], "", "an icon sized by a share of its box: take glyph(step) of the theme's scales")
		}
		for _, m := range jsxSize.FindAllStringSubmatchIndex(text, -1) {
			value, symbol := resolved(text[m[4]:m[5]], named)
			own := nonZero(blank(value, strLiteral)) || ownLength(value, false)
			if !strings.HasPrefix(value, "{") {
				s := strings.Trim(value, `"'`)
				own = ownLength(s, false) || strings.Trim(s, "0123456789.") == "" && !zero(s)
			}
			if own {
				add(m[2], symbol, "a size prop of its own: take a key of the theme's scale")
			}
		}
	}
	for _, m := range jsxStyle.FindAllStringIndex(text, -1) {
		from, depth := m[1]-1, 0
		end := from
		for i := from; i < len(text); i++ {
			if text[i] == '{' {
				depth++
			} else if text[i] == '}' {
				if depth--; depth == 0 {
					end = i
					break
				}
			}
		}
		for _, k := range jsKey.FindAllStringSubmatchIndex(text[from:end], -1) {
			key, value := text[from+k[2]:from+k[3]], text[from+k[4]:from+k[5]]
			prop, symbol := kebab(key), ""
			if ident.MatchString(value[:1]) {
				if value, symbol = resolved(value, named); symbol == "" {
					continue
				}
			}
			switch {
			case strings.ContainsAny(value[:1], "'\"`"):
				value = blank(blank(strings.Trim(value, "'\"`"), templated), plainVar)
			case !sizedKey(prop):
				continue
			case !slices.Contains(unitless, prop):
				value += "px"
			}
			if why := sizedValue(prop, value); why != "" {
				add(from+k[0], symbol, why)
			}
		}
	}
}

// strLiteral is a string literal in an expression: a key of a scale, not a number.
var strLiteral = regexp.MustCompile(`'[^']*'|"[^"]*"|` + "`[^`]*`")

var upper = regexp.MustCompile(`[A-Z]`)

// kebab is the CSS name of a style key.
func kebab(key string) string {
	return upper.ReplaceAllStringFunc(key, func(s string) string { return "-" + strings.ToLower(s) })
}
