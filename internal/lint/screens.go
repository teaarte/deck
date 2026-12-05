package lint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

var (
	// mechanicNames are the fields of a read that hold deck's inner mechanics. spec: SCR-034
	mechanicNames = []string{"payload", "diff", "command", "marks", "opens"}
	processNumber = regexp.MustCompile(`'#'\s*\+\s*string\(`)
	// mechanicsLeft are the places of deck's screens that still show mechanics, by file, block and field; a list that
	// only shrinks.
	mechanicsLeft = []string{
		"cockpit.json/Running/title",
		"process.json//Continues",
		"process.json//Continued by",
		"project-settings.json/Model calls/Command",
		"schedule.json/History/What",
		"settings.json/Lessons/meta",
		"settings.json/Repeated failures/Command",
	}
)

// Mechanics finds in deck's shipped screens a title, text or meta of an item or a bind of a column or field that shows
// a field of mechanics or a process number; details, a collapsed block and a dialog may. spec: SCR-034
func Mechanics(root string) ([]Violation, error) { return MechanicsOf(root, mechanicsLeft) }

// MechanicsOf is Mechanics with the places left given; a place left that shows none is a violation too.
func MechanicsOf(root string, left []string) ([]Violation, error) {
	files, err := filepath.Glob(filepath.Join(root, "internal/app/screens/shipped/*.json"))
	if err != nil {
		return nil, err
	}
	var out []Violation
	seen := map[string]bool{}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var screen any
		if err := json.Unmarshal(raw, &screen); err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(root, path)
		rel, name := filepath.ToSlash(rel), filepath.Base(path)
		mechanicsIn(screen, "", func(block, field, src string) {
			named := mechanicsOf(src)
			if len(named) == 0 {
				return
			}
			key := name + "/" + block + "/" + field
			if slices.Contains(left, key) {
				seen[key] = true
				return
			}
			out = append(out, Violation{rel, exprLine(raw, src), fmt.Sprintf("mechanics: %s of block %q shows %s; put it under details, a collapsed block or a dialog (SCR-034)", field, block, strings.Join(named, ", "))})
		})
	}
	if len(files) > 0 {
		for _, key := range left {
			if !seen[key] {
				out = append(out, Violation{"internal/lint/screens.go", 1, fmt.Sprintf("mechanics: %q shows no mechanics now; take it out of mechanicsLeft", key)})
			}
		}
	}
	return out, nil
}

// mechanicsIn calls check for each expression of a screen the owner sees unfolded, with its block's title and field.
func mechanicsIn(n any, block string, check func(block, field, src string)) {
	switch x := n.(type) {
	case []any:
		for _, v := range x {
			mechanicsIn(v, block, check)
		}
	case map[string]any:
		if x["collapsed"] == true || x["type"] == "dialog" {
			return
		}
		if t, ok := x["title"].(string); ok && x["type"] != nil {
			block = t
		}
		if item, ok := x["item"].(map[string]any); ok {
			for _, f := range []string{"title", "text", "meta"} {
				if src, ok := item[f].(string); ok {
					check(block, f, src)
				}
			}
		}
		for _, k := range []string{"columns", "fields"} {
			cols, _ := x[k].([]any)
			for _, c := range cols {
				col, _ := c.(map[string]any)
				if src, ok := col["bind"].(string); ok {
					label, _ := col["label"].(string)
					check(block, label, src)
				}
			}
		}
		for k, v := range x {
			if k != "item" && k != "columns" && k != "fields" {
				mechanicsIn(v, block, check)
			}
		}
	}
}

// mechanicsOf are the fields of mechanics an expression shows, a condition's fields left out, and "#" for a process
// number.
func mechanicsOf(src string) []string {
	var named []string
	if processNumber.MatchString(src) {
		named = append(named, "a process number")
	}
	tree, err := parser.Parse(src)
	if err != nil {
		return named
	}
	var shown []string
	shownBy(tree.Node, &shown)
	for _, m := range mechanicNames {
		if slices.Contains(shown, m) {
			named = append(named, m)
		}
	}
	return named
}

// shownBy collects the names whose value an expression may show: not those it only tests, counts or compares.
func shownBy(n ast.Node, out *[]string) {
	switch x := n.(type) {
	case *ast.IdentifierNode:
		*out = append(*out, x.Value)
	case *ast.MemberNode:
		if p, ok := x.Property.(*ast.StringNode); ok {
			*out = append(*out, p.Value)
		}
		shownBy(x.Node, out)
	case *ast.ChainNode:
		shownBy(x.Node, out)
	case *ast.SliceNode:
		shownBy(x.Node, out)
	case *ast.ConditionalNode:
		shownBy(x.Exp1, out)
		shownBy(x.Exp2, out)
	case *ast.BinaryNode:
		if x.Operator == "??" || x.Operator == "+" {
			shownBy(x.Left, out)
			shownBy(x.Right, out)
		}
	case *ast.UnaryNode:
		if x.Operator != "!" && x.Operator != "not" {
			shownBy(x.Node, out)
		}
	case *ast.CallNode:
		for _, a := range x.Arguments {
			shownBy(a, out)
		}
	case *ast.BuiltinNode:
		switch {
		case slices.Contains([]string{"len", "count", "all", "any", "none", "one", "findIndex", "findLastIndex"}, x.Name):
		case slices.Contains([]string{"filter", "find", "findLast", "sortBy", "groupBy"}, x.Name) && len(x.Arguments) > 0:
			shownBy(x.Arguments[0], out)
		default:
			for _, a := range x.Arguments {
				shownBy(a, out)
			}
		}
	case *ast.PredicateNode:
		shownBy(x.Node, out)
	case *ast.ArrayNode:
		for _, e := range x.Nodes {
			shownBy(e, out)
		}
	case *ast.MapNode:
		for _, p := range x.Pairs {
			if pair, ok := p.(*ast.PairNode); ok {
				shownBy(pair.Value, out)
			}
		}
	case *ast.SequenceNode:
		if len(x.Nodes) > 0 {
			shownBy(x.Nodes[len(x.Nodes)-1], out)
		}
	case *ast.VariableDeclaratorNode:
		shownBy(x.Value, out)
		shownBy(x.Expr, out)
	}
}

// exprLine is the line of a file where an expression stands, 1 when it is not found as written.
func exprLine(raw []byte, src string) int {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(src)
	if i := bytes.Index(raw, bytes.TrimSpace(b.Bytes())); i >= 0 {
		return bytes.Count(raw[:i], []byte("\n")) + 1
	}
	return 1
}
