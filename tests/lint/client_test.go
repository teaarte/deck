package lint

import (
	"slices"
	"strings"
	"testing"

	"deck2/internal/lint"
)

// TestTheClientHasOneTruth: the client calls commands only through its live read, the screen and the press, and its
// words are deck's dictionary by their English text.
func TestTheClientHasOneTruth(t *testing.T) {
	vs, err := lint.Client("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v.String())
	}
}

// TestTheClientCheckCatchesItsOwnWays: each case file of testdata/client gives its lines, the callers, the press and the
// harmless ones none, and an exception of labels or picks covers its file or is reported when it covers nothing.
func TestTheClientCheckCatchesItsOwnWays(t *testing.T) {
	const (
		called  = "a command called outside the live read, the screen and the press: read it live or press a button of the server"
		named   = "a command named by the client: its button comes from the server with the block's data"
		label   = "a label over a button of the server: its label comes from the server"
		spare   = `an exception of rule "label" that breaks nothing: take it out of the list`
		pick    = "a button picked by its command: the server names it by its role"
		relabel = "web/src/chat/relabel.tsx"
		picker  = "web/src/blocks/pick.tsx"
		formats = "a date or number formatted outside lib/format.ts: format it by a function there"
	)
	all := []string{
		"web/src/blocks/a.tsx:1: " + called,
		"web/src/blocks/a.tsx:2: words of the client's own: deck's are in internal/words",
		"web/src/blocks/a.tsx:3: a key of words that is not its English text",
		"web/src/blocks/button.tsx:1: " + named,
		"web/src/blocks/multi.tsx:1: " + called,
		"web/src/blocks/namespace.ts:1: " + called,
		picker + ":1: " + pick,
		picker + ":2: " + pick,
		"web/src/blocks/when.tsx:1: " + formats,
		"web/src/blocks/when.tsx:2: " + formats,
		"web/src/blocks/when.tsx:3: " + formats,
		relabel + ":1: " + label,
		relabel + ":2: " + label,
		"web/src/lib/rpc.ts:1: " + called,
		"web/src/lib/rpc.ts:2: " + called,
	}
	for _, c := range []struct {
		name           string
		labels, picked []string
		want           []string
	}{
		{"no exceptions", nil, nil, all},
		{"the relabels excepted", []string{relabel}, nil, slices.DeleteFunc(slices.Clone(all), func(s string) bool { return strings.HasPrefix(s, relabel) })},
		{"an exception that covers nothing", []string{"web/src/blocks/fine.tsx"}, nil, slices.Insert(slices.Clone(all), 4, "web/src/blocks/fine.tsx:1: "+spare)},
		{"the picks excepted", nil, []string{picker}, slices.DeleteFunc(slices.Clone(all), func(s string) bool { return strings.HasPrefix(s, picker) })},
		{"a pick excepted that picks nothing", nil, []string{"web/src/blocks/fine.tsx"},
			slices.Insert(slices.Clone(all), 4, "web/src/blocks/fine.tsx:1: "+`an exception of rule "pick" that breaks nothing: take it out of the list`)},
	} {
		vs, err := lint.ClientOf("testdata/client", c.labels, c.picked)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range vs {
			got = append(got, v.String())
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: got:\n%s\nwant:\n%s", c.name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}
