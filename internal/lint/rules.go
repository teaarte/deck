package lint

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// rule is a convention of the Go code: what it finds in a file and where it looks.
type rule struct {
	name string
	text string
	// in are the folders it looks in, out those of them it leaves.
	in, out []string
	find    func(f *ast.File, fset *token.FileSet) []int
}

var rules = []rule{
	{"now", "the wall clock outside the clock of deck: take Store.Now, store.Wall for the world outside or store.Start for a wait or a meter",
		[]string{"internal/", "cmd/"}, []string{"internal/store/clock.go"}, timeNow},
	{"port", "an interface of more than 6 methods: a port names what its consumer needs, split it", []string{"internal/", "cmd/"},
		[]string{"internal/provider/codex/gen/"}, bigPort},
	{"go", "a bare go statement in a domain: run it through Go of the background", []string{"internal/app/"}, nil, goStmt},
	// fault names its types deck.<kind> and home its files deck.db, neither a command; deck.localhost is a host.
	{"deck", "a name of deck's command written out: take registry.Deck or registry.IsBuiltin", []string{"internal/", "cmd/"},
		[]string{"internal/registry/", "internal/fault/", "internal/home/", "internal/lint/"}, deckName},
	{"refusal", "a refusal built by hand or read by its kind: take a constructor of registry, read it by fault.Status or fault.Refusal",
		[]string{"internal/", "cmd/"}, []string{"internal/registry/", "internal/fault/", "internal/lint/"}, refusalLit},
	{"secret", "a reference to a secret written out: take manifest.SecretRef or SecretPrefix", []string{"internal/", "cmd/"},
		[]string{"internal/manifest/", "internal/lint/"}, secretLit},
	{"exec", "a process started or a program looked up outside the sandbox: os/exec, LookPath and Setpgid are internal/sandbox's (sandbox.Find)", []string{"internal/", "cmd/"},
		[]string{"internal/sandbox/"}, execUse},
	{"client", "an HTTP client or transport built outside internal/egress: take one of egress", []string{"internal/", "cmd/"},
		[]string{"internal/egress/"}, clientLit},
	{"lookup", "a name looked up outside internal/egress: take egress.Lookup, the one resolver of deck", []string{"internal/", "cmd/"},
		[]string{"internal/egress/"}, lookupUse},
	{"write", "a file written by hand: take home.WriteFile, home.Create or home.Fresh", []string{"internal/", "cmd/"},
		[]string{"internal/home/"}, fileWrite},
	{"read", "a file opened by its path outside home: a file of a folder a box writes is read by home.ReadIn or home.OpenRegular under a root",
		[]string{"internal/", "cmd/"}, []string{"internal/home/", "internal/lint/"}, fileRead},
	{"env", "the environment of deck read outside cmd/deck: take it from the config", []string{"internal/", "cmd/"},
		[]string{"cmd/deck/"}, envRead},
	{"failure", "an error that calls itself deck's by its text: take fault.New with its type, or a constructor of registry", []string{"internal/"},
		[]string{"internal/fault/", "internal/registry/", "internal/lint/"}, deckErr},
	{"topic", "a topic of events written out: take its constant of internal/events", []string{"internal/", "cmd/"},
		[]string{"internal/events/"}, topicLit},
	{"actor", "an actor made by hand: take a constructor of registry (OwnerIn, ProcessOf, TokenOf, TriggerOf, ModuleOf, …)",
		[]string{"internal/", "cmd/"}, []string{"internal/registry/", "internal/auth/"}, actorLit},
	{"handler", "a command's handler run by hand: call it through the gateway (Gateway.Call), whose run stage runs it",
		[]string{"internal/", "cmd/"}, []string{"internal/gateway/", "internal/registry/"}, handlerCall},
	{"dropped", "the error of a transaction thrown away: return it, or say it where the owner sees it", []string{"internal/", "cmd/"},
		nil, droppedTx},
	{"processrow", "the mark or the ceiling of a process written outside internal/process: the runner of processes is their one writer (gateway.Rows)",
		[]string{"internal/", "cmd/"}, []string{"internal/process/"}, processRow},
	{"mark", "the mark of a process written beside its one writer (process/mark.go): what deck puts into a turn is a process.Text, which its door marks",
		[]string{"internal/", "cmd/"}, []string{"internal/process/mark.go"}, markWrite},
	// spec: OPS-003, DOPS-003
	{"goos", "the OS named outside its adapters (runtime.GOOS, an OS file suffix or build tag): ask a function of internal/sandbox",
		[]string{"internal/", "cmd/"}, []string{"internal/sandbox/", "internal/node/", "cmd/deck/"}, osUse},
	// spec: SCR-035, DSCR-004
	{"press", "a button built as a map with the key \"verb\": build a manifest.Press", []string{"internal/", "cmd/"},
		[]string{"internal/manifest/", "internal/lint/"}, verbMap},
	// spec: CMD-033, DCMD-001
	{"brief", "a list read a process may call without its brief rows: chain Brief with the id, title and state of a row",
		[]string{"internal/"}, []string{"internal/registry/", "internal/lint/"}, briefless},
	// spec: DSCR-008
	{"blockdata", "a block's data built as a map literal: build it by the types of internal/protocol; a keyed map literal goes only as a call's argument or a struct's field",
		dataBuilders, nil, blockData},
}

// dataBuilders are the files of internal/screen that build the data of blocks.
var dataBuilders = []string{"internal/screen/data.go", "internal/screen/chart.go", "internal/screen/forms.go", "internal/screen/items.go",
	"internal/screen/media.go", "internal/screen/document.go", "internal/screen/side.go"}

// sqlRules are the conventions of the SQL of the store, by line.
var sqlRules = []struct {
	name, text string
	in         []string
	find       func(src string) []int
}{
	{"sql_now", "'now' outside the DEFAULT of a column: pass the time of deck's clock as sqlc.arg(now)",
		[]string{"internal/store/queries/", "internal/store/migrations/"}, sqlNow},
}

// topics are the topics of events, read from internal/events/topics.go of the root the rules check.
var topics []string

// Rules finds what breaks the conventions of the Go code and the SQL of the store under root outside the
// exceptions, and the exceptions that break nothing any more or whose symbol is gone.
func Rules(root string) ([]Violation, error) {
	return RulesOf(root, exceptions)
}

// RulesOf is Rules by other exceptions, for the check of the check.
func RulesOf(root string, excepted map[string][]string) ([]Violation, error) {
	var err error
	if topics, err = readTopics(filepath.Join(root, "internal", "events", "topics.go")); err != nil {
		return nil, err
	}
	found := map[string][]place{}
	spans := map[string][]span{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && slices.Contains(append(skipDirs, "tests"), d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if filepath.Ext(path) == ".sql" {
			spans[rel] = nil
			return findSQL(path, rel, found)
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil || isGenerated(string(src)) {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		if err != nil {
			return err
		}
		spans[rel] = symbols(f, fset)
		for _, r := range rules {
			under := func(p string) bool { return strings.HasPrefix(rel, p) }
			if !slices.ContainsFunc(r.in, under) || slices.ContainsFunc(r.out, under) {
				continue
			}
			for _, line := range r.find(f, fset) {
				found[r.name] = append(found[r.name], place{file: rel, line: line, symbol: symbolAt(spans[rel], line)})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	named := map[string]string{}
	for _, r := range rules {
		named[r.name] = r.text
	}
	for _, r := range sqlRules {
		named[r.name] = r.text
	}
	var out []Violation
	for _, name := range slices.Sorted(maps.Keys(named)) {
		for i := range found[name] {
			found[name][i].text = named[name]
		}
		out = append(out, outside(name, found[name], excepted[name], spans)...)
	}
	return out, nil
}

// place is where a rule is broken: a file, a line, the symbol the line sits in and what breaks there.
type place struct {
	file, symbol, text string
	line               int
}

// within says an exception covers a place: it names the place's file and symbol, or the file alone.
func (p place) within(exception string) bool {
	file, symbol, has := strings.Cut(exception, "#")
	return file == p.file && (!has || symbol == p.symbol && symbol != "")
}

// outside are the places a rule found that no exception covers, the exceptions that cover none and those whose
// file or symbol is gone.
func outside(name string, found []place, excepted []string, spans map[string][]span) []Violation {
	var out []Violation
	for _, p := range found {
		if !slices.ContainsFunc(excepted, p.within) {
			out = append(out, Violation{p.file, p.line, p.text})
		}
	}
	for _, e := range excepted {
		if slices.ContainsFunc(found, func(p place) bool { return p.within(e) }) {
			continue
		}
		file, symbol, has := strings.Cut(e, "#")
		at, ok := spans[file]
		line := 1
		if ok && has {
			i := slices.IndexFunc(at, func(s span) bool { return s.name == symbol })
			if ok = i >= 0; ok {
				line = at[i].from
			}
		}
		if !ok {
			out = append(out, Violation{file, line, fmt.Sprintf("an exception of rule %q whose symbol is gone: take it out of the list", name)})
		} else {
			out = append(out, Violation{file, line, fmt.Sprintf("an exception of rule %q that breaks nothing: take it out of the list", name)})
		}
	}
	return out
}

// findSQL adds to found what the rules of SQL find in a file.
func findSQL(path, rel string, found map[string][]place) error {
	var src []byte
	for _, r := range sqlRules {
		if !slices.ContainsFunc(r.in, func(p string) bool { return strings.HasPrefix(rel, p) }) {
			continue
		}
		if src == nil {
			var err error
			if src, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		for _, line := range r.find(string(src)) {
			found[r.name] = append(found[r.name], place{file: rel, line: line})
		}
	}
	return nil
}

var defaultNow = regexp.MustCompile(`DEFAULT \(strftime\('[^']*', 'now'\)\)`)

// sqlNow are the lines that read 'now' anywhere but in the DEFAULT of a column.
func sqlNow(src string) []int {
	var out []int
	for i, line := range strings.Split(src, "\n") {
		line, _, _ = strings.Cut(line, "--")
		if strings.Contains(defaultNow.ReplaceAllString(line, ""), "'now'") {
			out = append(out, i+1)
		}
	}
	return out
}

// timeNow are the lines that read the wall clock: time.Now, time.Since and time.Until.
func timeNow(f *ast.File, fset *token.FileSet) []int {
	name := importName(f, "time")
	if name == "" {
		return nil
	}
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"Now", "Since", "Until"}, s.Sel.Name) {
			if x, ok := s.X.(*ast.Ident); ok && x.Name == name && x.Obj == nil {
				out = append(out, fset.Position(s.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// goStmt are the lines of go statements.
// bigPort are the lines of the interfaces that declare more than 6 methods.
func bigPort(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if it, ok := n.(*ast.InterfaceType); ok && it.Methods != nil {
			methods := 0
			for _, m := range it.Methods.List {
				if _, ok := m.Type.(*ast.FuncType); ok {
					methods += len(m.Names)
				}
			}
			if methods > 6 {
				out = append(out, fset.Position(it.Pos()).Line)
			}
		}
		return true
	})
	return out
}

func goStmt(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok {
			out = append(out, fset.Position(g.Pos()).Line)
		}
		return true
	})
	return out
}

// droppedTx are the lines of a call of Tx or TxGet whose error nobody reads: its error assigned to _, a bare
// statement, go or defer.
func droppedTx(f *ast.File, fset *token.FileSet) []int {
	var out []int
	add := func(e ast.Expr) {
		if c, ok := e.(*ast.CallExpr); ok && isTx(c.Fun) {
			out = append(out, fset.Position(c.Pos()).Line)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			last, ok := n.Lhs[len(n.Lhs)-1].(*ast.Ident)
			if len(n.Rhs) == 1 && ok && last.Name == "_" {
				add(n.Rhs[0])
			}
		case *ast.ExprStmt:
			add(n.X)
		case *ast.GoStmt:
			add(n.Call)
		case *ast.DeferStmt:
			add(n.Call)
		}
		return true
	})
	return out
}

// isTx says a called function is Tx of a store or TxGet.
func isTx(fun ast.Expr) bool {
	if ix, ok := fun.(*ast.IndexExpr); ok {
		fun = ix.X
	}
	switch fn := fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name == "Tx" || fn.Sel.Name == "TxGet"
	case *ast.Ident:
		return fn.Name == "TxGet"
	}
	return false
}

// importName is the name a file imports a package by, "" when it does not.
func importName(f *ast.File, path string) string {
	for _, im := range f.Imports {
		if p, _ := strconv.Unquote(im.Path.Value); p == path {
			if im.Name != nil {
				return im.Name.Name
			}
			return filepath.Base(path)
		}
	}
	return ""
}

// deckName are the lines of string literals that begin with deck's prefix of commands.
func deckName(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
			if v, err := strconv.Unquote(l.Value); err == nil && strings.HasPrefix(v, "deck.") && v != "deck.localhost" {
				out = append(out, fset.Position(l.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// verbMap are the lines of map literals with the key "verb", a button built beside manifest.Press.
func verbMap(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if _, isMap := c.Type.(*ast.MapType); !isMap && c.Type != nil {
			return true
		}
		for _, e := range c.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if l, lit := kv.Key.(*ast.BasicLit); lit && l.Kind == token.STRING && l.Value == `"verb"` {
					out = append(out, fset.Position(kv.Pos()).Line)
				}
			}
		}
		return true
	})
	return out
}

// blockData are the lines of a keyed map[string]any literal, or a protocol.Data one, that is no argument of a call
// outside protocol and no field of a struct literal.
func blockData(f *ast.File, fset *token.FileSet) []int {
	pkg := importName(f, "deck2/internal/protocol")
	isMap := func(t ast.Expr) bool {
		m, ok := t.(*ast.MapType)
		if !ok {
			return false
		}
		k, _ := m.Key.(*ast.Ident)
		switch v := m.Value.(type) {
		case *ast.Ident:
			return k != nil && k.Name == "string" && v.Name == "any"
		case *ast.InterfaceType:
			return k != nil && k.Name == "string" && len(v.Methods.List) == 0
		}
		return false
	}
	ofProtocol := func(e ast.Expr) bool {
		s, ok := e.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		x, ok := s.X.(*ast.Ident)
		return ok && pkg != "" && x.Name == pkg
	}
	var out []int
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		defer func() { stack = append(stack, n) }()
		c, ok := n.(*ast.CompositeLit)
		if !ok || len(c.Elts) == 0 {
			return true
		}
		var parent, grand ast.Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		if len(stack) > 1 {
			grand = stack[len(stack)-2]
		}
		typ := c.Type
		if p, ok := parent.(*ast.CompositeLit); ok && typ == nil {
			if a, ok := p.Type.(*ast.ArrayType); ok {
				typ = a.Elt
			}
		}
		if s, ok := typ.(*ast.SelectorExpr); ok && ofProtocol(s) && s.Sel.Name == "Data" {
			out = append(out, fset.Position(c.Pos()).Line)
			return true
		}
		if !isMap(typ) {
			return true
		}
		switch p := parent.(type) {
		case *ast.CallExpr:
			if !ofProtocol(p.Fun) && slices.Contains(p.Args, ast.Expr(c)) {
				return true
			}
		case *ast.KeyValueExpr:
			if g, ok := grand.(*ast.CompositeLit); ok && p.Value == c {
				switch g.Type.(type) {
				case *ast.Ident, *ast.SelectorExpr:
					return true
				}
			}
		}
		out = append(out, fset.Position(c.Pos()).Line)
		return true
	})
	return out
}

// refusalLit are the lines that name a kind of refusal of fault: its constant (fault.Call…) or its text ("call.…").
func refusalLit(f *ast.File, fset *token.FileSet) []int {
	name := importName(f, "deck2/internal/fault")
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			if x, ok := v.X.(*ast.Ident); ok && name != "" && x.Name == name && strings.HasPrefix(v.Sel.Name, "Call") {
				out = append(out, fset.Position(v.Pos()).Line)
			}
		case *ast.BasicLit:
			if s, err := strconv.Unquote(v.Value); v.Kind == token.STRING && err == nil && strings.HasPrefix(s, "call.") {
				out = append(out, fset.Position(v.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// secretLit are the lines of string literals, not tags, that hold a reference to a secret.
func secretLit(f *ast.File, fset *token.FileSet) []int {
	tags := map[*ast.BasicLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if fl, ok := n.(*ast.Field); ok && fl.Tag != nil {
			tags[fl.Tag] = true
		}
		return true
	})
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING && !tags[l] && strings.Contains(l.Value, "$secret.") {
			out = append(out, fset.Position(l.Pos()).Line)
		}
		return true
	})
	return out
}

// execUse are the lines that import os/exec, call exec.LookPath or set Setpgid.
func execUse(f *ast.File, fset *token.FileSet) []int {
	var out []int
	for _, im := range f.Imports {
		if p, _ := strconv.Unquote(im.Path.Value); p == "os/exec" {
			out = append(out, fset.Position(im.Pos()).Line)
		}
	}
	out = append(out, calls(f, fset, "os/exec", "LookPath")...)
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "Setpgid" {
			out = append(out, fset.Position(id.Pos()).Line)
		}
		return true
	})
	return out
}

// clientLit are the lines of composite literals of http.Client and http.Transport, and of the default client of
// net/http.
func clientLit(f *ast.File, fset *token.FileSet) []int {
	return append(composite(f, fset, "net/http", "Client", "Transport"),
		calls(f, fset, "net/http", "DefaultClient", "DefaultTransport", "Get", "Post", "Head", "PostForm")...)
}

// lookupUse are the lines that name the resolver of net or its lookups, or make a net.Resolver.
func lookupUse(f *ast.File, fset *token.FileSet) []int {
	return append(composite(f, fset, "net", "Resolver"), calls(f, fset, "net", "DefaultResolver", "LookupAddr", "LookupCNAME",
		"LookupHost", "LookupIP", "LookupMX", "LookupNS", "LookupPort", "LookupSRV", "LookupTXT")...)
}

// actorLit are the lines that make a registry.Actor by a literal.
func actorLit(f *ast.File, fset *token.FileSet) []int {
	return composite(f, fset, "deck2/internal/registry", "Actor")
}

// briefless are the lines of a call of registry.Read of a list, a name ending _list that not only the owner calls,
// that no Brief chained to it follows.
func briefless(f *ast.File, fset *token.FileSet) []int {
	pkg := importName(f, "deck2/internal/registry")
	if pkg == "" {
		return nil
	}
	briefed := map[*ast.CallExpr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Brief" {
				for x := s.X; ; {
					inner, ok := x.(*ast.CallExpr)
					if !ok {
						break
					}
					briefed[inner] = true
					sel, ok := inner.Fun.(*ast.SelectorExpr)
					if !ok {
						break
					}
					x = sel.X
				}
			}
		}
		return true
	})
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || briefed[c] || len(c.Args) < 4 || !isPkgName(c.Fun, pkg, "Read") || isPkgName(c.Args[3], pkg, "OwnerOnly") {
			return true
		}
		if lit, ok := c.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.HasSuffix(lit.Value, `_list"`) {
			out = append(out, fset.Position(c.Pos()).Line)
		}
		return true
	})
	return out
}

// isPkgName says e names pkg.name, with type arguments too.
func isPkgName(e ast.Expr, pkg, name string) bool {
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = x.X
	case *ast.IndexListExpr:
		e = x.X
	}
	s, ok := e.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != name {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// handlerCall are the lines that call the Handler of a command with its three arguments.
func handlerCall(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && len(c.Args) == 3 {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Handler" {
				out = append(out, fset.Position(c.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// processRow are the lines that call a query writing the mark or the ceiling of the row of a process.
func processRow(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && slices.Contains(rowWrites, s.Sel.Name) {
				out = append(out, fset.Position(c.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// markWrite are the lines that write the mark of a process.
func markWrite(f *ast.File, fset *token.FileSet) []int {
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "MarkProcessRead" {
				out = append(out, fset.Position(c.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// knownOS are the values of GOOS and the tag unix.
var knownOS = []string{"aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "js", "linux",
	"nacl", "netbsd", "openbsd", "plan9", "solaris", "unix", "wasip1", "windows", "zos"}

// osUse are the lines that name the OS: runtime.GOOS, an OS suffix of the file's name (line 1) and a build
// constraint with an OS tag.
func osUse(f *ast.File, fset *token.FileSet) []int {
	out := calls(f, fset, "runtime", "GOOS")
	parts := strings.Split(strings.TrimSuffix(filepath.Base(fset.Position(f.Pos()).Filename), ".go"), "_")
	if n := len(parts); n > 1 && (slices.Contains(knownOS, parts[n-1]) ||
		n > 2 && slices.Contains(knownArch, parts[n-1]) && slices.Contains(knownOS, parts[n-2])) {
		out = append(out, 1)
	}
	for _, g := range f.Comments {
		if g.Pos() > f.Package {
			break
		}
		for _, c := range g.List {
			if e, err := constraint.Parse(c.Text); err == nil && namesOS(e) {
				out = append(out, fset.Position(c.Pos()).Line)
			}
		}
	}
	return out
}

// knownArch are the values of GOARCH a file's name may end with.
var knownArch = []string{"386", "amd64", "arm", "arm64", "loong64", "mips", "mipsle", "mips64", "mips64le", "ppc64",
	"ppc64le", "riscv64", "s390x", "wasm"}

// namesOS says a build constraint holds a tag of an OS.
func namesOS(e constraint.Expr) bool {
	switch x := e.(type) {
	case *constraint.TagExpr:
		return slices.Contains(knownOS, x.Tag)
	case *constraint.NotExpr:
		return namesOS(x.X)
	case *constraint.AndExpr:
		return namesOS(x.X) || namesOS(x.Y)
	case *constraint.OrExpr:
		return namesOS(x.X) || namesOS(x.Y)
	}
	return false
}

// rowWrites are the queries that write the mark or the ceiling of the row of a process.
var rowWrites = []string{"MarkProcessRead", "MarkProcessWrote", "StartCeiling", "PauseCeiling", "PauseCeilingAtLastOutput"}

// fileWrite are the lines that call os.Rename, os.CreateTemp or os.WriteFile.
func fileWrite(f *ast.File, fset *token.FileSet) []int {
	return calls(f, fset, "os", "Rename", "CreateTemp", "WriteFile")
}

// fileRead are the lines that open a file by its path to read it: os.ReadFile, os.Open, os.OpenFile with no flag
// of writing.
func fileRead(f *ast.File, fset *token.FileSet) []int {
	out := calls(f, fset, "os", "ReadFile", "Open")
	pkg := importName(f, "os")
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || len(c.Args) < 2 {
			return true
		}
		if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "OpenFile" {
			if x, ok := s.X.(*ast.Ident); ok && pkg != "" && x.Name == pkg && x.Obj == nil {
				writes := false
				ast.Inspect(c.Args[1], func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && slices.Contains([]string{"O_WRONLY", "O_RDWR", "O_CREATE", "O_APPEND"}, id.Name) {
						writes = true
					}
					return true
				})
				if !writes {
					out = append(out, fset.Position(c.Pos()).Line)
				}
			}
		}
		return true
	})
	return out
}

// envRead are the lines that read the environment of deck.
func envRead(f *ast.File, fset *token.FileSet) []int {
	return calls(f, fset, "os", "Getenv", "LookupEnv", "Environ")
}

// deckErr are the lines of fmt.Errorf and errors.New whose text begins "deck: ".
func deckErr(f *ast.File, fset *token.FileSet) []int {
	fmtName, errName := importName(f, "fmt"), importName(f, "errors")
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || len(c.Args) == 0 {
			return true
		}
		s, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := s.X.(*ast.Ident)
		if !ok || !(x.Name == fmtName && s.Sel.Name == "Errorf" || x.Name == errName && s.Sel.Name == "New") {
			return true
		}
		if l, ok := c.Args[0].(*ast.BasicLit); ok && l.Kind == token.STRING {
			if v, err := strconv.Unquote(l.Value); err == nil && strings.HasPrefix(v, "deck: ") {
				out = append(out, fset.Position(c.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// composite are the lines of composite literals of the named types of the package at path.
func composite(f *ast.File, fset *token.FileSet, path string, names ...string) []int {
	pkg := importName(f, path)
	if pkg == "" {
		return nil
	}
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CompositeLit); ok {
			if s, ok := c.Type.(*ast.SelectorExpr); ok && slices.Contains(names, s.Sel.Name) {
				if x, ok := s.X.(*ast.Ident); ok && x.Name == pkg {
					out = append(out, fset.Position(c.Pos()).Line)
				}
			}
		}
		return true
	})
	return out
}

// calls are the lines that name the functions of the package at path.
func calls(f *ast.File, fset *token.FileSet, path string, names ...string) []int {
	pkg := importName(f, path)
	if pkg == "" {
		return nil
	}
	var out []int
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok && slices.Contains(names, s.Sel.Name) {
			if x, ok := s.X.(*ast.Ident); ok && x.Name == pkg && x.Obj == nil {
				out = append(out, fset.Position(s.Pos()).Line)
			}
		}
		return true
	})
	return out
}

// readTopics are the values of the string constants of the file of topics.
func readTopics(path string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
			for _, sp := range g.Specs {
				for _, v := range sp.(*ast.ValueSpec).Values {
					if v, ok := topicOf(v); ok {
						out = append(out, v)
					}
				}
			}
		}
	}
	return out, nil
}

// topicOf is the value of a string literal.
func topicOf(e ast.Expr) (string, bool) {
	l, ok := e.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(l.Value)
	return v, err == nil
}

// topicLit are the lines of topics written out where a topic goes: the topics of a read, the topic of an event, the
// topics a follower follows, a comparison with a topic and a list of topics.
func topicLit(f *ast.File, fset *token.FileSet) []int {
	var out []int
	add := func(e ast.Expr) {
		if v, ok := topicOf(e); ok && slices.Contains(topics, v) {
			out = append(out, fset.Position(e.Pos()).Line)
		}
	}
	isTopic := func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			return x.Sel.Name == "Topic"
		case *ast.Ident:
			return x.Name == "topic"
		}
		return false
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			name := ""
			switch fn := x.Fun.(type) {
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			case *ast.Ident:
				name = fn.Name
			}
			if slices.Contains([]string{"On", "Follow", "Emit"}, name) {
				for _, a := range x.Args {
					ast.Inspect(a, func(n ast.Node) bool {
						if e, ok := n.(ast.Expr); ok {
							add(e)
						}
						return true
					})
				}
				return false
			}
		case *ast.KeyValueExpr:
			if k, ok := x.Key.(*ast.Ident); ok && k.Name == "Topic" {
				add(x.Value)
			}
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				if isTopic(l) && i < len(x.Rhs) {
					add(x.Rhs[i])
				}
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				if isTopic(x.X) {
					add(x.Y)
				} else if isTopic(x.Y) {
					add(x.X)
				}
			}
		case *ast.SwitchStmt:
			if x.Tag != nil && isTopic(x.Tag) {
				for _, c := range x.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						add(e)
					}
				}
			}
		case *ast.CompositeLit:
			if len(x.Elts) > 1 && !slices.ContainsFunc(x.Elts, func(e ast.Expr) bool {
				v, ok := topicOf(e)
				return !ok || !slices.Contains(topics, v)
			}) {
				for _, e := range x.Elts {
					add(e)
				}
			}
		}
		return true
	})
	return out
}
