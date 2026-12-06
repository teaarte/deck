package lint

import (
	"go/ast"
	"go/token"
)

// span is a symbol of a file and the lines it covers.
type span struct {
	name       string
	from, upto int
}

// symbols are the top-level declarations of a file with a name: Func, Type.Method, a type, var or const.
func symbols(f *ast.File, fset *token.FileSet) []span {
	var out []span
	add := func(name string, n ast.Node) {
		if name != "" && name != "_" {
			out = append(out, span{name, fset.Position(n.Pos()).Line, fset.Position(n.End()).Line})
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = receiver(d.Recv.List[0].Type) + "." + name
			}
			add(name, d)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					add(s.Name.Name, s)
				case *ast.ValueSpec:
					add(s.Names[0].Name, s)
				}
			}
		}
	}
	return out
}

// receiver is the name of the type of a method's receiver, without its pointer and type parameters.
func receiver(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return receiver(t.X)
	case *ast.IndexExpr:
		return receiver(t.X)
	case *ast.IndexListExpr:
		return receiver(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

// symbolAt is the symbol a line of a file sits in, "" for a line outside any.
func symbolAt(spans []span, line int) string {
	for _, s := range spans {
		if s.from <= line && line <= s.upto {
			return s.name
		}
	}
	return ""
}
