//go:build ignore

// Resolve static packet paths for opcode-matrix.py. Run from SOURCE/SERVER.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type flow map[string]string
type summary struct {
	result, sent flow
	extra        map[int]flow
}
type function struct {
	pkg  string
	decl *ast.FuncDecl
}

var files = token.NewFileSet()
var known = map[string]summary{}
var builders = flow{}
var unresolved = flow{}

func site(n ast.Node) string {
	p := files.Position(n.Pos())
	return fmt.Sprintf("%s:%d", filepath.ToSlash(p.Filename), p.Line)
}
func (f flow) add(k, v string) {
	if old, ok := f[k]; !ok || len(v) < len(old) || len(v) == len(old) && v < old {
		f[k] = v
	}
}
func (f flow) merge(other flow) {
	for k, v := range other {
		f.add(k, v)
	}
}

func analyze(fn function) summary {
	vars := map[*ast.Object]flow{}
	result, sent := flow{}, flow{}
	num := 0
	for _, field := range fn.decl.Type.Params.List {
		for _, id := range field.Names {
			vars[id.Obj] = flow{fmt.Sprint("$", num): ""}
			num++
		}
	}
	extra := map[int]flow{}
	var exprAt func(ast.Expr, int) flow
	expr := func(e ast.Expr) flow { return exprAt(e, 0) }
	var scan func(*ast.BlockStmt) flow
	exprAt = func(e ast.Expr, index int) flow {
		out := flow{}
		switch x := e.(type) {
		case *ast.Ident:
			if fn.pkg == "wire" && strings.HasPrefix(x.Name, "Op") {
				out.add(x.Name, site(x))
			}
			out.merge(vars[x.Obj])
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "wire" && strings.HasPrefix(x.Sel.Name, "Op") {
				out.add(x.Sel.Name, site(x))
			}
		case *ast.SliceExpr:
			return expr(x.X)
		case *ast.ParenExpr:
			return exprAt(x.X, index)
		case *ast.FuncLit:
			return scan(x.Body)
		case *ast.CallExpr:
			pkg, name := fn.pkg, ""
			switch f := x.Fun.(type) {
			case *ast.SelectorExpr:
				name = f.Sel.Name
				if id, ok := f.X.(*ast.Ident); ok && id.Name == "wire" {
					pkg = "wire"
				}
			case *ast.Ident:
				name = f.Name
				if v := vars[f.Obj]; v != nil {
					return v
				}
			}
			if name == "uint16" && len(x.Args) == 1 {
				return expr(x.Args[0])
			}
			if pkg == "wire" && name == "Build" && len(x.Args) > 0 {
				v := expr(x.Args[0])
				if n, ok := x.Args[0].(*ast.BasicLit); ok {
					v.add(n.Value, site(x))
				}
				builders.merge(v)
				return v
			}
			switch name {
			case "Send", "TrySend", "TrySendFinal", "TrySendOptional", "SendTransition":
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || fn.pkg != "game" {
					return out
				}
				switch r := sel.X.(type) {
				case *ast.Ident:
					if r.Name != "s" {
						return out
					}
				case *ast.SelectorExpr:
					if r.Sel.Name != "Session" && r.Sel.Name != "session" {
						return out
					}
				default:
					return out
				}
				for j, a := range x.Args {
					if name == "TrySendOptional" && j == 0 || name != "TrySendOptional" && j > 0 {
						continue
					}
					v := expr(a)
					if len(v) == 0 {
						unresolved[site(x)] = name
					}
					for k, path := range v {
						sent.add(k, path+" -> "+site(x)+"."+name)
					}
				}
				return out
			}
			if name == "Packet" && pkg == "game" && known["wire.Packet"].result != nil && known["game.Packet"].result == nil {
				pkg = "wire"
			}
			callee, ok := known[pkg+"."+name]
			if !ok {
				return out
			}
			apply := func(dst, src flow) {
				for k, path := range src {
					if !strings.HasPrefix(k, "$") {
						continue
					}
					var j int
					fmt.Sscanf(k, "$%d", &j)
					if j >= len(x.Args) {
						continue
					}
					arg := expr(x.Args[j])
					if j == 0 && pkg == "wire" && (name == "StandardParm" || name == "StandardParm2") {
						if literal, ok := x.Args[j].(*ast.BasicLit); ok {
							arg.add(literal.Value, site(literal))
						}
					}
					for op, v := range arg {
						dst.add(op, v+" -> "+site(x)+"."+name+path)
					}
				}
			}
			returned := callee.result
			if index > 0 {
				returned = callee.extra[index]
			}
			apply(out, returned)
			apply(sent, callee.sent)
			for k, v := range returned {
				// SkillHits selects the envelope by the maximum target count.
				if name == "SkillHits" && len(x.Args) == 12 {
					if l, ok := x.Args[10].(*ast.BasicLit); ok {
						limit, err := strconv.Atoi(l.Value)
						if err != nil {
							continue
						}
						expected := "OpAttackOne"
						if limit == 2 {
							expected = "OpAttackTwo"
						} else if limit > 2 {
							expected = "OpAttackMulti"
						}
						if k != expected {
							continue
						}
					}
				}
				if !strings.HasPrefix(k, "$") {
					out.add(k, v+" -> "+site(x)+"."+name)
				}
			}
		}
		return out
	}
	scan = func(body *ast.BlockStmt) flow {
		ret := flow{}
		ast.Inspect(body, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncLit:
				scan(n.Body)
				return false
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) || len(n.Rhs) == 1 {
					for j, e := range n.Lhs {
						if id, ok := e.(*ast.Ident); ok && id.Obj != nil {
							if vars[id.Obj] == nil {
								vars[id.Obj] = flow{}
							}
							if len(n.Rhs) == 1 {
								vars[id.Obj].merge(exprAt(n.Rhs[0], j))
							} else {
								vars[id.Obj].merge(expr(n.Rhs[j]))
							}
						}
					}
				}
			case *ast.ReturnStmt:
				if len(n.Results) > 0 {
					ret.merge(expr(n.Results[0]))
					if body == fn.decl.Body {
						for j := 1; j < len(n.Results); j++ {
							if extra[j] == nil {
								extra[j] = flow{}
							}
							extra[j].merge(expr(n.Results[j]))
						}
					}
				}
			case *ast.CallExpr:
				expr(n)
			}
			return true
		})
		return ret
	}
	result.merge(scan(fn.decl.Body))
	if fn.pkg == "wire" && fn.decl.Type.Results != nil {
		builders.merge(result)
	}
	return summary{result, sent, extra}
}

func main() {
	var funcs []function
	seen := map[string]int{}
	for _, pkg := range []string{"wire", "game"} {
		paths, err := filepath.Glob("internal/" + pkg + "/*.go")
		if err != nil || len(paths) == 0 {
			panic("missing server source")
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(files, path, nil, 0)
			if err != nil {
				panic(err)
			}
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
					funcs = append(funcs, function{pkg, fn})
					seen[pkg+"."+fn.Name.Name]++
				}
			}
		}
	}
	delivered := flow{}
	for pass := 0; ; pass++ {
		if pass > 32 {
			fmt.Fprintln(os.Stderr, "packet summaries did not converge")
			os.Exit(1)
		}
		changed := false
		unresolved = flow{}
		for _, fn := range funcs {
			key := fn.pkg + "." + fn.decl.Name.Name
			s := analyze(fn)
			delivered.merge(s.sent)
			if seen[key] != 1 {
				continue
			}
			old := known[key]
			for j, r := range s.extra {
				if len(old.extra[j]) != len(r) {
					changed = true
				}
			}
			if len(old.result) != len(s.result) || len(old.sent) != len(s.sent) {
				changed = true
			}
			known[key] = s
		}
		if !changed {
			break
		}
	}
	var lines []string
	for k, v := range delivered {
		if !strings.HasPrefix(k, "$") {
			lines = append(lines, "send\t"+k+"\t"+v)
		}
	}
	for k, v := range builders {
		if _, ok := delivered[k]; !ok && !strings.HasPrefix(k, "$") {
			lines = append(lines, "builder\t"+k+"\t"+v)
		}
	}
	for k, v := range unresolved {
		lines = append(lines, "unresolved\t-\t"+k+"."+v)
	}
	sort.Strings(lines)
	for _, line := range lines {
		fmt.Println(line)
	}
}
