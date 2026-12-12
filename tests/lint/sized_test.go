package lint

import (
	"strings"
	"testing"

	"deck2/internal/lint"
)

// TestTheClientKeepsToTheThemesScales: no size of the client stands outside the theme's scales and tokens, but in the
// files the exceptions still list.
func TestTheClientKeepsToTheThemesScales(t *testing.T) {
	vs, err := lint.Sized("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v.String())
	}
}

// TestTheSizeCheckCatchesItsOwnSizes: an own size in CSS, a prop, a style, a template, a named number, an icon's share or
// a theme's component is caught; scale keys, tokens, resets, 1px/2px edges, theme stylesheets and art pass.
func TestTheSizeCheckCatchesItsOwnSizes(t *testing.T) {
	vs, err := lint.SizedOf("testdata/sized", []string{"web/src/app/kept.module.css", "web/src/app/clean.tsx", "web/src/app/gone.tsx",
		"web/src/app/b.tsx#ART", "web/src/app/b.tsx#GONE"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	const (
		length = "a length of its own: take a step of the theme's scales"
		prop   = "a size prop of its own: take a key of the theme's scale"
		icon   = "an icon sized by a share of its box: take glyph(step) of the theme's scales"
	)
	want := []string{
		"web/src/app/a.module.css:2: " + length,
		"web/src/app/a.module.css:3: " + length,
		"web/src/app/a.module.css:4: a font size of its own: take a step of the theme's type scale",
		"web/src/app/a.module.css:5: a line height of its own: take one of the theme's type scale",
		"web/src/app/a.module.css:6: a weight of its own: take one of the theme's weights",
		"web/src/app/a.module.css:7: a z-index of its own: name a layer of web/src/theme/base.css",
		"web/src/app/a.module.css:8: a shadow of its own: take a level of the theme",
		"web/src/app/a.module.css:9: an opacity of its own: name one of web/src/theme/base.css",
		"web/src/app/a.module.css:10: " + length,
		"web/src/app/a.module.css:11: " + length,
		"web/src/app/a.module.css:12: " + length,
		"web/src/app/a.module.css:13: " + length,
		"web/src/app/a.module.css:37: " + length,
		"web/src/app/a.module.css:38: " + length,
		"web/src/app/b.tsx:1: " + prop,
		"web/src/app/b.tsx:1: " + prop,
		`web/src/app/b.tsx:1: an exception of rule "sized" whose symbol is gone: take it out of the list`,
		"web/src/app/b.tsx:2: " + prop,
		"web/src/app/b.tsx:2: " + prop,
		"web/src/app/b.tsx:2: " + prop,
		"web/src/app/b.tsx:2: " + prop,
		"web/src/app/b.tsx:2: " + prop,
		"web/src/app/b.tsx:3: " + length,
		"web/src/app/b.tsx:3: " + length,
		"web/src/app/b.tsx:3: a z-index of its own: name a layer of web/src/theme/base.css",
		"web/src/app/b.tsx:3: an opacity of its own: name one of web/src/theme/base.css",
		"web/src/app/b.tsx:4: a line height of its own: take one of the theme's type scale",
		"web/src/app/b.tsx:7: " + prop,
		"web/src/app/b.tsx:7: " + prop,
		"web/src/app/b.tsx:8: " + prop,
		"web/src/app/b.tsx:8: " + prop,
		"web/src/app/b.tsx:8: " + prop,
		"web/src/app/b.tsx:8: " + prop,
		"web/src/app/b.tsx:8: " + prop,
		"web/src/app/b.tsx:8: " + prop,
		"web/src/app/b.tsx:8: " + length,
		"web/src/app/b.tsx:10: " + prop,
		"web/src/app/b.tsx:10: " + prop,
		"web/src/app/b.tsx:10: " + prop,
		"web/src/app/b.tsx:11: " + length,
		"web/src/app/b.tsx:15: " + prop,
		"web/src/app/b.tsx:15: " + length,
		"web/src/app/b.tsx:17: " + icon,
		"web/src/app/b.tsx:18: " + icon,
		`web/src/app/clean.tsx:1: an exception of rule "sized" that breaks nothing: take it out of the list`,
		`web/src/app/gone.tsx:1: an exception of rule "sized" whose symbol is gone: take it out of the list`,
		"web/src/theme/p.tsx:1: " + prop,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
