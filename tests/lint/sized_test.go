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

// TestTheSizeCheckCatchesItsOwnSizes: each size of its own in a fixture's CSS, size props and inline styles is caught;
// scale keys, tokens, resets, edges of 1px and 2px but no corner, the theme's files and the excepted ones pass.
func TestTheSizeCheckCatchesItsOwnSizes(t *testing.T) {
	vs, err := lint.SizedOf("testdata/sized", []string{"web/src/app/kept.module.css", "web/src/app/clean.tsx", "web/src/app/gone.tsx"})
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
		`web/src/app/clean.tsx:1: an exception of rule "sized" that breaks nothing: take it out of the list`,
		`web/src/app/gone.tsx:1: an exception of rule "sized" whose symbol is gone: take it out of the list`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
