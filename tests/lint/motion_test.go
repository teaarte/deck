package lint

import (
	"strings"
	"testing"

	"deck2/internal/lint"
)

// TestTheClientMovesByTheThemesMotion: no duration or easing of the client stands outside the theme's motion tokens,
// so the theme drives the one system of motion.
func TestTheClientMovesByTheThemesMotion(t *testing.T) {
	vs, err := lint.Motion("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v.String())
	}
}

func TestTheMotionCheckCatchesItsOwnDurations(t *testing.T) {
	vs, err := lint.Motion("testdata/motion")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	want := []string{
		"web/src/app/a.module.css:2: a duration of its own, not the theme's motion token",
		"web/src/app/a.module.css:3: an easing of its own, not the theme's motion token",
		"web/src/app/a.module.css:4: a duration of its own, not the theme's motion token",
		"web/src/app/a.module.css:4: an easing of its own, not the theme's motion token",
		"web/src/app/b.tsx:2: a duration of its own, not the theme's motion token",
		"web/src/app/b.tsx:2: an easing of its own, not the theme's motion token",
		"web/src/app/b.tsx:3: a duration of its own, not the theme's motion token",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
