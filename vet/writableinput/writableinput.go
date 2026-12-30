// Package writableinput defines a vet analyzer that rejects recipes that mount
// an input read-only with ctx.Input* and then copy it with cp to a writable
// location. If a package needs a writable input during its build, it must use
// the corresponding ctx.WritableInput* method so the executor mounts a
// per-package writable view instead of building from a manual copy.
package writableinput

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path"

	"golang.org/x/tools/go/analysis"
)

const buildPkgPath = "github.com/Tnze/TnzeOS/build"

// Analyzer checks that read-only inputs are not copied with cp instead of
// using WritableInput*.
var Analyzer = &analysis.Analyzer{
	Name: "writableinput",
	Doc:  "check that read-only inputs are not copied with cp instead of using WritableInput",
	Run:  run,
}

type inputUse struct {
	method string
}

type subject struct {
	input  *inputUse
	output bool
}

type state struct {
	inputs  map[types.Object]inputUse
	outputs map[types.Object]bool
}

func newState() *state {
	return &state{
		inputs:  make(map[types.Object]inputUse),
		outputs: make(map[types.Object]bool),
	}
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
	st := newState()
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			applyAssign(pass, n.Lhs, n.Rhs, st)
		case *ast.ValueSpec:
			if len(n.Values) == 0 {
				return true
			}
			lhs := make([]ast.Expr, len(n.Names))
			for i, name := range n.Names {
				lhs[i] = name
			}
			applyAssign(pass, lhs, n.Values, st)
		case *ast.CallExpr:
			checkCall(pass, n, st)
		}
		return true
	})
}

func applyAssign(pass *analysis.Pass, lhs, rhs []ast.Expr, st *state) {
	if len(rhs) == 0 {
		return
	}
	if len(rhs) == 1 {
		if call, ok := unparen(rhs[0]).(*ast.CallExpr); ok {
			if method, ok := buildMethod(pass, call); ok && isInputMethod(method) && len(lhs) > 0 {
				setSubject(pass, lhs[0], subject{input: &inputUse{method: method}}, st)
				for _, l := range lhs[1:] {
					setSubject(pass, l, subject{}, st)
				}
				return
			}
		}
	}
	if len(lhs) != len(rhs) {
		for _, l := range lhs {
			setSubject(pass, l, subject{}, st)
		}
		return
	}
	subjects := make([]subject, len(rhs))
	for i := range rhs {
		subjects[i] = classifyExpr(pass, rhs[i], st)
	}
	for i, l := range lhs {
		setSubject(pass, l, subjects[i], st)
	}
}

func setSubject(pass *analysis.Pass, expr ast.Expr, subj subject, st *state) {
	id, ok := expr.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	obj := pass.TypesInfo.ObjectOf(id)
	if obj == nil {
		return
	}
	if subj.input != nil {
		st.inputs[obj] = *subj.input
	} else {
		delete(st.inputs, obj)
	}
	if subj.output {
		st.outputs[obj] = true
	} else {
		delete(st.outputs, obj)
	}
}

func classifyExpr(pass *analysis.Pass, expr ast.Expr, st *state) subject {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return classifyExpr(pass, e.X, st)
	case *ast.Ident:
		if obj := pass.TypesInfo.ObjectOf(e); obj != nil {
			if use, ok := st.inputs[obj]; ok {
				return subject{input: &use}
			}
			if st.outputs[obj] {
				return subject{output: true}
			}
		}
		return subject{}
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return subject{}
		}
		return merge(classifyExpr(pass, e.X, st), classifyExpr(pass, e.Y, st))
	case *ast.CallExpr:
		if name, ok := buildMethod(pass, e); ok && name == "Output" {
			return subject{output: true}
		}
		// Path strings built from an input or the output directory keep their
		// provenance (filepath.Join, string concatenation, ...). Calls with
		// unrelated result types such as ctx.Run's error are not propagated.
		if !isStringType(pass.TypesInfo.TypeOf(e)) {
			return subject{}
		}
		var subj subject
		for _, arg := range e.Args {
			subj = merge(subj, classifyExpr(pass, arg, st))
		}
		return subj
	default:
		return subject{}
	}
}

func merge(a, b subject) subject {
	if a.input == nil {
		a.input = b.input
	}
	a.output = a.output || b.output
	return a
}

func isStringType(t types.Type) bool {
	if t == nil {
		return false
	}
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic.Kind() == types.String
}

func checkCall(pass *analysis.Pass, call *ast.CallExpr, st *state) {
	name, ok := buildMethod(pass, call)
	if !ok {
		return
	}
	var cmdStart int
	switch name {
	case "Run":
		cmdStart = 1
	case "RunAt":
		cmdStart = 2
	default:
		return
	}
	args, ok := cpArgs(pass, call, cmdStart)
	if !ok {
		return
	}
	var use *inputUse
	hasOutput := false
	for _, arg := range args {
		subj := classifyExpr(pass, arg, st)
		if subj.input != nil && use == nil {
			u := *subj.input
			use = &u
		}
		if subj.output {
			hasOutput = true
		}
	}
	if use != nil && !hasOutput {
		pass.Reportf(call.Pos(), "input mounted with ctx.%s is copied with cp; use ctx.Writable%s so the input is writable in place", use.method, use.method)
	}
}

func cpArgs(pass *analysis.Pass, call *ast.CallExpr, cmdStart int) ([]ast.Expr, bool) {
	if len(call.Args) <= cmdStart {
		return nil, false
	}
	if call.Ellipsis.IsValid() && len(call.Args) == cmdStart+1 {
		elts := sliceLiteralElems(call.Args[cmdStart])
		if len(elts) == 0 {
			return nil, false
		}
		cmd, ok := stringConst(pass, elts[0])
		if !ok || path.Base(cmd) != "cp" {
			return nil, false
		}
		return elts[1:], true
	}
	cmd, ok := stringConst(pass, call.Args[cmdStart])
	if !ok || path.Base(cmd) != "cp" {
		return nil, false
	}
	return call.Args[cmdStart+1:], true
}

func sliceLiteralElems(expr ast.Expr) []ast.Expr {
	switch e := unparen(expr).(type) {
	case *ast.CompositeLit:
		return e.Elts
	case *ast.CallExpr:
		if id, ok := unparen(e.Fun).(*ast.Ident); ok && id.Name == "append" && len(e.Args) > 0 {
			if elts := sliceLiteralElems(e.Args[0]); len(elts) > 0 {
				out := make([]ast.Expr, 0, len(elts)+len(e.Args)-1)
				out = append(out, elts...)
				out = append(out, e.Args[1:]...)
				return out
			}
		}
	}
	return nil
}

func stringConst(pass *analysis.Pass, expr ast.Expr) (string, bool) {
	tv, ok := pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func buildMethod(pass *analysis.Pass, call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	obj := calledMethod(pass, sel)
	if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != buildPkgPath {
		return "", false
	}
	return obj.Name(), true
}

func isInputMethod(name string) bool {
	switch name {
	case "InputPkg", "InputString", "InputBlob", "InputFile", "InputFS":
		return true
	}
	return false
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		p, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = p.X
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
