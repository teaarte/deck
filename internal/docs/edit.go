package docs

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/registry"
	"deck2/internal/untrusted"
)

// Loose says an old part not found as it is may be looked for again: in prose and the manifest, not where
// indentation is meaning, as in scripts, custom blocks and other files.
func Loose(kind, name string) bool { return kind == KindManifest || Editable(kind, name) }

// Edit replaces each old part once in the text, as it is or, when loose, by JSON tokens in a JSON object and with
// runs of spaces as one elsewhere; the parts may not overlap. spec: MOD-027, DMOD-020
func Edit(text string, old, new []string, loose bool) (string, error) {
	if len(old) != len(new) {
		return "", registry.Invalid("%d old texts and %d new ones; give one new text for each old one", len(old), len(new))
	}
	type part struct {
		at, end, i int
		new        string
	}
	parts := make([]part, 0, len(old))
	var flat, tokens *spaced
	var inString []bool
	isJSON := loose && strings.HasPrefix(strings.TrimSpace(text), "{") && json.Valid([]byte(text))
	for i, o := range old {
		if o == "" {
			return "", registry.Invalid("old text %d is empty", i+1)
		}
		switch at := places(text, o, nil); {
		case len(at) == 1:
			parts = append(parts, part{at[0], at[0] + len(o), i, new[i]})
			continue
		case len(at) > 1:
			return "", registry.Invalid("old text %d occurs %d times; take more of its surroundings so it occurs once: %q", i+1, len(at), untrusted.Cut(o, 80))
		}
		if isJSON {
			if tokens == nil {
				tokens, inString = tokensOf(text, false)
			}
			type found struct{ k, n int }
			var at []found
			var span [2]int
			var f string
			for _, in := range []bool{false, true} {
				ot, _ := tokensOf(o, in)
				if ot.text == "" {
					continue
				}
				if !in {
					f = ot.text
				}
				for _, k := range places(tokens.text, ot.text, func(k int) bool { return inString[k] == in }) {
					at, span = append(at, found{k, len(ot.text)}), [2]int{ot.at[0], ot.at[len(ot.at)-1] + 1}
				}
			}
			switch len(at) {
			case 1:
				nw := strings.TrimSuffix(strings.TrimPrefix(new[i], o[:span[0]]), o[span[1]:])
				parts = append(parts, part{tokens.at[at[0].k], tokens.at[at[0].k+at[0].n-1] + 1, i, nw})
				continue
			case 0:
				return "", registry.Invalid("old text %d is not in the current text, not even with spaces and line breaks outside strings taken as none: %q%s",
					i+1, untrusted.Cut(o, 80), tokens.closest(text, f))
			default:
				return "", registry.Invalid("old text %d occurs %d times by its JSON; take more of its surroundings so it occurs once: %q", i+1, len(at), untrusted.Cut(o, 80))
			}
		}
		if flat == nil {
			flat = spacedOf(text)
		}
		if !loose {
			return "", registry.Invalid("old text %d is not in the current text as it is, spaces and line breaks too, which mean something here: %q%s",
				i+1, untrusted.Cut(o, 80), flat.closest(text, spacedOf(strings.Trim(o, " \t\n\r")).text))
		}
		core := strings.Trim(o, " \t\n\r")
		lead, trail := o[:strings.Index(o, core)], o[strings.Index(o, core)+len(core):]
		f := spacedOf(core).text
		var at []int
		if core != "" {
			at = places(flat.text, f, func(k int) bool {
				end := k + len(f)
				return (lead == "" || k == 0 || flat.text[k-1] == ' ') && (trail == "" || end == len(flat.text) || flat.text[end] == ' ')
			})
		}
		switch len(at) {
		case 1:
			k := at[0]
			nw := strings.TrimSuffix(strings.TrimPrefix(new[i], lead), trail)
			parts = append(parts, part{flat.at[k], flat.at[k+len(f)-1] + 1, i, nw})
		case 0:
			return "", registry.Invalid("old text %d is not in the current text, not even with spaces and line breaks taken as one: %q%s",
				i+1, untrusted.Cut(o, 80), flat.closest(text, f))
		default:
			return "", registry.Invalid("old text %d occurs %d times with spaces and line breaks taken as one; take more of its surroundings so it occurs once: %q", i+1, len(at), untrusted.Cut(o, 80))
		}
	}
	slices.SortFunc(parts, func(a, b part) int { return a.at - b.at })
	var b strings.Builder
	last, prev := 0, 0
	for _, p := range parts {
		if p.at < last {
			a, b := min(p.i, prev), max(p.i, prev)
			return "", registry.Invalid("old text %d overlaps old text %d (%q); give the two as one old text", b+1, a+1, untrusted.Cut(old[a], 80))
		}
		prev = p.i
		b.WriteString(text[last:p.at])
		b.WriteString(p.new)
		last = p.end
	}
	b.WriteString(text[last:])
	return b.String(), nil
}

// places are where part starts in s, overlapping ones too, those ok takes when it is given.
func places(s, part string, ok func(int) bool) []int {
	var out []int
	for from := 0; ; {
		k := strings.Index(s[from:], part)
		if k < 0 {
			return out
		}
		if ok == nil || ok(from+k) {
			out = append(out, from+k)
		}
		from += k + 1
	}
}

// spaced is a text with each run of spaces, tabs and line breaks as one space, and where each byte of it is in the
// text.
type spaced struct {
	text string
	at   []int
}

func spacedOf(s string) *spaced {
	var b strings.Builder
	at := make([]int, 0, len(s))
	for i := 0; i < len(s); i++ {
		if !isSpace(s[i]) {
			b.WriteByte(s[i])
			at = append(at, i)
			continue
		}
		b.WriteByte(' ')
		at = append(at, i)
		for i+1 < len(s) && isSpace(s[i+1]) {
			i++
		}
	}
	return &spaced{b.String(), at}
}

// tokensOf is a JSON text without the spaces and line breaks outside its strings, and whether each of its bytes is
// inside a string; in says whether the text starts inside one.
func tokensOf(s string, in bool) (*spaced, []bool) {
	var b strings.Builder
	at, ins := make([]int, 0, len(s)), make([]bool, 0, len(s))
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !in && isSpace(c) {
			continue
		}
		b.WriteByte(c)
		at, ins = append(at, i), append(ins, in)
		switch {
		case escaped:
			escaped = false
		case in && c == '\\':
			escaped = true
		case c == '"':
			in = !in
		}
	}
	return &spaced{b.String(), at}, ins
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// closest names the line of the text where the longest start or end of a part is found, and the text there.
func (sp *spaced) closest(text, part string) string {
	longest := func(cut func(n int) string) (int, int) {
		lo, hi, at := 0, len(part), -1
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if k := strings.Index(sp.text, cut(mid)); k >= 0 {
				lo, at = mid, k
			} else {
				hi = mid - 1
			}
		}
		return lo, at
	}
	n, at := longest(func(n int) string { return part[:n] })
	if m, k := longest(func(n int) string { return part[len(part)-n:] }); m > n {
		n, at = m, max(0, k-(len(part)-m))
	}
	if n < 8 || at < 0 {
		return ""
	}
	from := sp.at[at]
	from = strings.LastIndexByte(text[:from], '\n') + 1
	to := min(len(text), sp.at[at]+len(part)+40)
	return fmt.Sprintf("; the closest is at line %d: %s", strings.Count(text[:from], "\n")+1, untrusted.Line(text[from:to], len(part)+80))
}
