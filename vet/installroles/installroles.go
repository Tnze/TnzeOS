// Package installroles defines a vet analyzer that rejects passing the same
// package to both InstallBuild and InstallSysroot in one function. The two
// roles live on different platforms (the build machine and the target), so a
// package cannot be both.
package installroles

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const buildPkgPath = "github.com/Tnze/TnzeOS/build"

// Analyzer checks that a package is not used as both InstallBuild and
// InstallSysroot argument.
var Analyzer = &analysis.Analyzer{
	Name: "installroles",
	Doc:  "check that a package is not used as both InstallBuild and InstallSysroot argument",
	Run:  run,
}

type depCall struct {
	kind string
	pos  token.Pos
	expr ast.Expr
	key  string
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			checkFunc(pass, fn)
		}
	}
	return nil, nil
}

func checkFunc(pass *analysis.Pass, fn *ast.FuncDecl) {
	// rangeKeys maps a range loop variable to a key shared by loops over the
	// same expression, so that two loops over the same slice are recognized
	// as passing the same packages even though the iteration variables are
	// distinct objects.
	rangeKeys := make(map[types.Object]string)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		rs, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}
		key := "range:" + exprKey(pass, rs.X, rangeKeys)
		recordRangeVar(pass, rs.Key, key, rangeKeys)
		recordRangeVar(pass, rs.Value, key, rangeKeys)
		return true
	})

	var calls []depCall
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		obj := calledMethod(pass, sel)
		if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != buildPkgPath {
			return true
		}
		name := obj.Name()
		if name != "InstallBuild" && name != "InstallSysroot" {
			return true
		}
		arg := call.Args[0]
		calls = append(calls, depCall{
			kind: name,
			pos:  call.Pos(),
			expr: arg,
			key:  exprKey(pass, arg, rangeKeys),
		})
		return true
	})

	first := make(map[string]depCall)
	reported := make(map[string]bool)
	for _, call := range calls {
		prev, ok := first[call.key]
		if !ok {
			first[call.key] = call
			continue
		}
		if prev.kind == call.kind || reported[call.key] {
			continue
		}
		reported[call.key] = true
		pass.Report(analysis.Diagnostic{
			Pos: call.pos,
			Message: fmt.Sprintf(
				"package %s is passed to both %s and %s; build-time dependencies and runtime dependencies must be distinct",
				exprString(pass, call.expr), prev.kind, call.kind,
			),
		})
	}
}

func calledMethod(pass *analysis.Pass, sel *ast.SelectorExpr) types.Object {
	if selection, ok := pass.TypesInfo.Selections[sel]; ok {
		return selection.Obj()
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		if pkgName, ok := pass.TypesInfo.Uses[id].(*types.PkgName); ok {
			return pkgName.Imported().Scope().Lookup(sel.Sel.Name)
		}
	}
	return nil
}

func recordRangeVar(pass *analysis.Pass, expr ast.Expr, key string, rangeKeys map[types.Object]string) {
	id, ok := expr.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
		rangeKeys[obj] = key
	}
}

func exprKey(pass *analysis.Pass, expr ast.Expr, rangeKeys map[types.Object]string) string {
	switch e := expr.(type) {
	case *ast.Ident:
		if obj := pass.TypesInfo.ObjectOf(e); obj != nil {
			if key, ok := rangeKeys[obj]; ok {
				return key
			}
			return fmt.Sprintf("obj@%d", obj.Pos())
		}
		return "ident:" + e.Name
	case *ast.ParenExpr:
		return exprKey(pass, e.X, rangeKeys)
	case *ast.SelectorExpr:
		return exprKey(pass, e.X, rangeKeys) + "." + e.Sel.Name
	case *ast.StarExpr:
		return "*" + exprKey(pass, e.X, rangeKeys)
	case *ast.IndexExpr:
		return exprKey(pass, e.X, rangeKeys) + "[" + exprString(pass, e.Index) + "]"
	default:
		return "expr:" + exprString(pass, expr)
	}
}

func exprString(pass *analysis.Pass, expr ast.Expr) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, pass.Fset, expr); err != nil {
		return fmt.Sprintf("%T", expr)
	}
	return buf.String()
}
