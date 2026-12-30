// Package nolibpath defines a vet analyzer that rejects setting LD_LIBRARY_PATH
// in package recipes. Build-time libraries must be declared as build
// dependencies and merged into the build root instead of pointing the dynamic
// loader at /sysroot during a native build.
package nolibpath

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const buildPkgPath = "github.com/Tnze/TnzeOS/build"

// Analyzer checks that a recipe does not set LD_LIBRARY_PATH.
var Analyzer = &analysis.Analyzer{
	Name: "nolibpath",
	Doc:  "check that a recipe does not set LD_LIBRARY_PATH",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			obj := calledMethod(pass, sel)
			if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != buildPkgPath || obj.Name() != "SetEnv" {
				return true
			}
			tv, ok := pass.TypesInfo.Types[call.Args[0]]
			if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
				return true
			}
			if constant.StringVal(tv.Value) == "LD_LIBRARY_PATH" {
				pass.Reportf(call.Pos(), "setting LD_LIBRARY_PATH in a recipe is forbidden; declare the build-time library dependency with InstallBuild instead")
			}
			return true
		})
	}
	return nil, nil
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
