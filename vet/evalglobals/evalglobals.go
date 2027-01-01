// Package evalglobals defines a vet analyzer that rejects package-level
// variables used only by the Evaluate implementation of a single package type.
// Such variables can be declared locally inside Evaluate instead of at package
// level. Variables shared by the Evaluate methods of multiple package types,
// or referenced outside Evaluate, are left alone. Variables declared with a
// //go:embed directive are also ignored because go:embed requires package-level
// variables.
package evalglobals

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer checks that package-level variables are not only used by a single
// package's Evaluate implementation.
var Analyzer = &analysis.Analyzer{
	Name: "evalglobals",
	Doc:  "check that package-level variables are not only used by a single package's Evaluate implementation",
	Run:  run,
}

type globalVar struct {
	ident *ast.Ident
	uses  []varUse
}

type varUse struct {
	recv types.Object // receiver type of the enclosing method, nil outside methods
}

func run(pass *analysis.Pass) (any, error) {
	files := make([]*ast.File, 0, len(pass.Files))
	for _, file := range pass.Files {
		if isTestFile(pass, file) {
			continue
		}
		files = append(files, file)
	}

	evalTypes := make(map[types.Object]bool)
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "Evaluate" {
				continue
			}
			if recv := receiverType(pass, fn); recv != nil {
				evalTypes[recv] = true
			}
		}
	}

	globals := make(map[types.Object]*globalVar)
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || hasEmbedDirective(gen.Doc, vs.Doc) {
					continue
				}
				for _, name := range vs.Names {
					if name.Name == "_" {
						continue
					}
					obj := pass.TypesInfo.Defs[name]
					if obj == nil {
						continue
					}
					globals[obj] = &globalVar{ident: name}
				}
			}
		}
	}

	record := func(recv types.Object, id *ast.Ident) {
		obj := pass.TypesInfo.Uses[id]
		if obj == nil {
			return
		}
		gv, ok := globals[obj]
		if !ok {
			return
		}
		gv.uses = append(gv.uses, varUse{recv: recv})
	}

	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				ast.Inspect(decl, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						record(nil, id)
					}
					return true
				})
				continue
			}
			recv := receiverType(pass, fn)
			ast.Inspect(fn, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					record(recv, id)
				}
				return true
			})
		}
	}

	reported := make([]*globalVar, 0)
	for _, gv := range globals {
		if len(gv.uses) == 0 {
			continue
		}
		var recv types.Object
		singlePackage := true
		for _, use := range gv.uses {
			if use.recv == nil {
				singlePackage = false
				break
			}
			if recv == nil {
				recv = use.recv
			} else if recv != use.recv {
				singlePackage = false
				break
			}
		}
		if !singlePackage || !evalTypes[recv] {
			continue
		}
		reported = append(reported, gv)
	}

	sort.Slice(reported, func(i, j int) bool {
		return reported[i].ident.Pos() < reported[j].ident.Pos()
	})
	for _, gv := range reported {
		pass.Reportf(gv.ident.Pos(), "package-level variable %s is only used by a single package's Evaluate; declare it locally inside Evaluate", gv.ident.Name)
	}
	return nil, nil
}

func isTestFile(pass *analysis.Pass, file *ast.File) bool {
	tf := pass.Fset.File(file.Pos())
	return tf != nil && strings.HasSuffix(tf.Name(), "_test.go")
}

func receiverType(pass *analysis.Pass, fn *ast.FuncDecl) types.Object {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return nil
	}
	t := pass.TypesInfo.TypeOf(fn.Recv.List[0].Type)
	if t == nil {
		return nil
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	return named.Origin().Obj()
}

func hasEmbedDirective(groups ...*ast.CommentGroup) bool {
	for _, group := range groups {
		if group == nil {
			continue
		}
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:embed") {
				return true
			}
		}
	}
	return false
}
