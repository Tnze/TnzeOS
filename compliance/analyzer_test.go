package compliance

import (
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
)

type fakePkg struct {
	name, version string
	category      build.PkgCategory
	eval          func(build.BuildContext) error
	components    []license.Component
}

func (p *fakePkg) Name() string                { return p.name }
func (p *fakePkg) Version() string             { return p.version }
func (p *fakePkg) Category() build.PkgCategory { return p.category }
func (p *fakePkg) Evaluate(ctx build.BuildContext) error {
	if p.eval != nil {
		return p.eval(ctx)
	}
	return nil
}
func (p *fakePkg) Components() []license.Component {
	if p.components != nil {
		return p.components
	}
	if p.category == build.CategoryPrebuilt {
		return nil
	}
	return []license.Component{{Name: p.name, Version: p.version, Expression: "MIT"}}
}

type fakePayloadPkg struct {
	*fakePkg
	payloads []build.Pkg
}

func (p *fakePayloadPkg) Payloads() []build.Pkg { return p.payloads }

type fakeBarePkg struct{}

func (fakeBarePkg) Name() string                          { return "bare" }
func (fakeBarePkg) Version() string                       { return "1" }
func (fakeBarePkg) Category() build.PkgCategory           { return build.CategoryDefault }
func (fakeBarePkg) Evaluate(ctx build.BuildContext) error { return ctx.Run("true", "true") }

func newTestAnalyzer(t *testing.T) *Analyzer {
	t.Helper()
	a, err := NewAnalyzer(Options{TargetDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func componentNames(comps []license.Component) []string {
	out := make([]string, 0, len(comps))
	for _, c := range comps {
		out = append(out, c.Name)
	}
	return out
}

func hasComponentName(comps []license.Component, name string) bool {
	for _, c := range comps {
		if c.Name == name {
			return true
		}
	}
	return false
}

func TestUnresolvedSourceComponentFailsEvaluate(t *testing.T) {
	src := &fakePkg{
		name: "bad", version: "1", category: build.CategorySourceCode,
		components: []license.Component{{Name: "bad", Version: "1"}},
	}
	app := &fakePkg{name: "app", version: "1", eval: func(ctx build.BuildContext) error {
		_, err := ctx.InputPkg(src, "src")
		return err
	}}

	if _, err := newTestAnalyzer(t).resolve(src); err == nil || !strings.Contains(err.Error(), "unresolved license") {
		t.Fatalf("resolving unresolved source package: err = %v", err)
	}
	if _, err := newTestAnalyzer(t).resolve(app); err == nil || !strings.Contains(err.Error(), "unresolved license") {
		t.Fatalf("resolving package using unresolved source: err = %v", err)
	}
}

func TestPrebuiltBuildToolAllowed(t *testing.T) {
	prebuilt := &fakePkg{name: "prebuilt-tool", version: "1", category: build.CategoryPrebuilt}
	app := &fakePkg{name: "app", version: "1", eval: func(ctx build.BuildContext) error {
		ctx.InstallBuild(prebuilt)
		return ctx.Run("make", "make")
	}}
	a := newTestAnalyzer(t)
	st, err := a.resolve(app)
	if err != nil {
		t.Fatal(err)
	}
	if hasComponentName(st.installed, "prebuilt-tool") {
		t.Fatalf("build tool leaked into artifact components: %v", componentNames(st.installed))
	}
}

func TestUnlicensedPrebuiltAsContentFails(t *testing.T) {
	prebuilt := &fakePkg{name: "prebuilt-lib", version: "1", category: build.CategoryPrebuilt}
	derived := &fakePkg{
		name: "derived", version: "1", components: []license.Component{},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(prebuilt, "lib")
			return err
		},
	}
	if _, err := newTestAnalyzer(t).resolve(derived); err != nil {
		t.Fatalf("prebuilt-derived build tool resolved unexpectedly: %v", err)
	}
	a := newTestAnalyzer(t)
	if err := a.Validate(derived); err == nil || !strings.Contains(err.Error(), "prebuilt-lib") || !strings.Contains(err.Error(), "unresolved license") {
		t.Fatalf("artifact with prebuilt content error = %v", err)
	}

	agg := &fakePayloadPkg{
		fakePkg: &fakePkg{
			name: "image", version: "1", components: []license.Component{},
			eval: func(ctx build.BuildContext) error {
				ctx.InstallSysroot(derived)
				return nil
			},
		},
		payloads: []build.Pkg{derived},
	}
	if _, err := newTestAnalyzer(t).resolve(agg); err == nil || !strings.Contains(err.Error(), "prebuilt-lib") || !strings.Contains(err.Error(), "unresolved license") {
		t.Fatalf("payload prebuilt error = %v", err)
	}
}

func TestComponentClosureArtifactContents(t *testing.T) {
	src := &fakePkg{
		name: "src", version: "1", category: build.CategorySourceCode,
		components: []license.Component{{Name: "srcpkg", Version: "1", Expression: "MIT"}},
	}
	lib := &fakePkg{
		name: "lib", version: "1",
		components: []license.Component{{Name: "libpkg", Version: "1", Expression: "BSD-3-Clause"}},
	}
	tool := &fakePkg{
		name: "tool", version: "1",
		components: []license.Component{{Name: "toolpkg", Version: "1", Expression: "ISC"}},
	}
	app := &fakePkg{
		name: "app", version: "1",
		components: []license.Component{{Name: "apppkg", Version: "1", Expression: "Apache-2.0"}},
		eval: func(ctx build.BuildContext) error {
			ctx.InstallBuild(tool)
			ctx.InstallSysroot(lib)
			if _, err := ctx.InputPkg(src, "source"); err != nil {
				return err
			}
			return nil
		},
	}
	agg := &fakePayloadPkg{
		fakePkg: &fakePkg{
			name: "image", version: "1", components: []license.Component{},
			eval: func(ctx build.BuildContext) error {
				ctx.InstallBuild(tool)
				ctx.InstallSysroot(app)
				return nil
			},
		},
		payloads: []build.Pkg{app},
	}

	a := newTestAnalyzer(t)
	st, err := a.resolve(agg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"apppkg", "libpkg", "srcpkg"} {
		if !hasComponentName(st.installed, want) {
			t.Errorf("artifact components %v missing %s", componentNames(st.installed), want)
		}
	}
	if hasComponentName(st.installed, "toolpkg") {
		t.Fatalf("build-time tool leaked into artifact components: %v", componentNames(st.installed))
	}
	if len(st.installed) != 3 {
		t.Fatalf("unexpected duplicate components: %v", componentNames(st.installed))
	}
	if st.installed[0].Name != "apppkg" || st.installed[1].Name != "libpkg" || st.installed[2].Name != "srcpkg" {
		t.Fatalf("components not sorted: %v", componentNames(st.installed))
	}
}

func TestPackageWithoutComponentDeclarationFails(t *testing.T) {
	if _, err := newTestAnalyzer(t).resolve(fakeBarePkg{}); err == nil || !strings.Contains(err.Error(), "has no license components") {
		t.Fatalf("bare package error = %v", err)
	}
}

func TestPayloadMustBeDeclaredDependency(t *testing.T) {
	undeclared := &fakePkg{name: "undeclared", version: "1"}
	agg := &fakePayloadPkg{
		fakePkg:  &fakePkg{name: "agg", version: "1", components: []license.Component{}},
		payloads: []build.Pkg{undeclared},
	}
	if _, err := newTestAnalyzer(t).resolve(agg); err == nil || !strings.Contains(err.Error(), "not a dependency declared in Evaluate") {
		t.Fatalf("undeclared payload error = %v", err)
	}
}
