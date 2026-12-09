package upgrade

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/pressly/goose/v3"
	"github.com/tdewolff/parse/v2/css"
)

// theme19 raises the stored themes to the design system's tokens: the Today card's token and the parts the client
// draws no more go, and the running dot's color becomes the token attention-done.
var theme19 = goose.NewGoMigration(105, &goose.GoFunc{RunTx: toTheme19}, nil)

func toTheme19(ctx context.Context, tx *sql.Tx) error {
	themes, err := themeRevisions(ctx, tx)
	if err != nil {
		return err
	}
	return renameColumn(ctx, tx, "document_revision", "text", func(id int64, v string) string {
		if !themes[id] {
			return v
		}
		return raiseTheme19(v)
	})
}

var (
	// tokensGone19 are the tokens no client draws by; classesGone19 the classes of the catalog that name nothing now.
	tokensGone19  = []string{"cockpit", "widget-row-gap"}
	classesGone19 = []string{"today", "hero", "turn-step", "left-out", "toast"}
	// waits19 are the classes whose color is the attention's now: the dock's count and its running dot.
	waits19 = []string{"asks", "running"}
	color19 = []string{"color", "background", "background-color"}
)

// raiseTheme19 is a stored theme without the names the client draws nothing by, its CSS's color of the dock's count
// and running dot gone, the latter kept as attention-done; any other text as it is.
func raiseTheme19(text string) string {
	top, ok := members([]byte(text))
	if !ok {
		return text
	}
	d, ok := readTheme(top)
	if !ok {
		return text
	}
	for _, s := range d.schemes {
		for _, k := range tokensGone19 {
			if _, ok := s.vals[k]; ok {
				delete(s.vals, k)
				s.keys = slices.DeleteFunc(s.keys, func(x string) bool { return x == k })
				d.changed = true
			}
		}
	}
	if strings.TrimSpace(d.css) != "" {
		if root, _, ok := tree18(d.css); ok {
			if css := d.retire19(root.kids, false); d.changed {
				d.css = css
			}
		}
	}
	if !d.changed {
		return text
	}
	return d.write(top, text)
}

// retire19 writes the rules without the pieces of a selector that name a class gone or [data-big], and the color of
// the dock's count and dot; a plain rule's background of the dot goes to the token attention-done of its scheme.
func (d *theme18Doc) retire19(ns []*css18, nested bool) string {
	var b strings.Builder
	for _, n := range ns {
		if n.at != "" {
			if in := d.retire19(n.kids, true); in != "" {
				b.WriteString(n.at + " {\n" + in + "}\n")
			} else {
				d.changed = true
			}
			continue
		}
		var plain, waits []string
		dot := map[string]bool{}
		for _, piece := range n.pieces {
			cs := classes18(piece)
			if slices.ContainsFunc(cs, func(c string) bool { return slices.Contains(classesGone19, c) }) || big19(piece) {
				d.changed = true
				continue
			}
			sel := text18(piece, false)
			if len(cs) == 0 || !slices.Contains(waits19, cs[len(cs)-1]) {
				plain = append(plain, sel)
				continue
			}
			waits = append(waits, sel)
			if cs[len(cs)-1] == "running" && !nested {
				scheme := "tokens"
				if cs[0] == "light" || cs[0] == "dark" {
					scheme = cs[0]
				}
				dot[scheme] = true
			}
		}
		var all, rest []string
		for _, dc := range n.decls {
			decl := "  " + dc[0] + ": " + dc[1] + ";\n"
			all = append(all, decl)
			if !slices.Contains(color19, dc[0]) {
				rest = append(rest, decl)
				continue
			}
			d.changed = true
			if dc[0] != "color" {
				for scheme := range dot {
					d.scheme(scheme).set("attention-done", strings.TrimSpace(strings.TrimSuffix(dc[1], "!important")))
				}
			}
		}
		if len(plain) > 0 && len(all) > 0 {
			b.WriteString(strings.Join(plain, ", ") + " {\n" + strings.Join(all, "") + "}\n")
		}
		if len(waits) > 0 && len(rest) > 0 {
			b.WriteString(strings.Join(waits, ", ") + " {\n" + strings.Join(rest, "") + "}\n")
		}
	}
	return b.String()
}

// big19 says a piece of a selector reads [data-big], the state of the Today card.
func big19(piece []css.Token) bool {
	return slices.ContainsFunc(piece, func(t css.Token) bool { return t.TokenType == css.IdentToken && string(t.Data) == "data-big" })
}
