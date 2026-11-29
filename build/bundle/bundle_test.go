package bundle

import (
	"reflect"
	"testing"

	"github.com/Tnze/TnzeOS/build"
)

type fakePkg struct {
	desc *build.PkgDesc
}

func (f *fakePkg) Descriptor() *build.PkgDesc        { return f.desc }
func (f *fakePkg) Evaluate(build.BuildContext) error { return nil }

func newFake(name string, deps ...build.Pkg) *fakePkg {
	return &fakePkg{desc: &build.PkgDesc{Name: name, Version: "1", RuntimeDeps: deps}}
}

func names(pkgs []build.Pkg) []string {
	out := make([]string, len(pkgs))
	for i, pkg := range pkgs {
		out[i] = pkg.Descriptor().Name
	}
	return out
}

func TestMergedPackagesOrder(t *testing.T) {
	a := newFake("a")
	b := newFake("b", a)
	c := newFake("c")

	tests := []struct {
		name    string
		members []build.Pkg
		want    []string
	}{
		{
			name:    "dependencies precede dependents",
			members: []build.Pkg{b, c},
			want:    []string{"a", "b", "c"},
		},
		{
			name:    "member order is preserved",
			members: []build.Pkg{c, b},
			want:    []string{"c", "a", "b"},
		},
		{
			name:    "shared dependencies are merged once",
			members: []build.Pkg{newFake("d", a, b)},
			want:    []string{"a", "b", "d"},
		},
		{
			name:    "explicit dependency is not merged twice",
			members: []build.Pkg{a, b},
			want:    []string{"a", "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := names((&Bundle{Packages: tt.members}).mergedPackages())
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("merged packages = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDescriptor(t *testing.T) {
	coreutils := newFake("coreutils")
	a := newFake("a")
	b := newFake("b", a)

	bundle := &Bundle{
		Name:      "test",
		Version:   "2",
		Packages:  []build.Pkg{b},
		CoreUtils: coreutils,
	}
	desc := bundle.Descriptor()

	if desc.Name != "test" || desc.Version != "2" {
		t.Fatalf("descriptor identity = %s-%s, want test-2", desc.Name, desc.Version)
	}
	if !reflect.DeepEqual(desc.InputDeps, []build.Pkg{b}) {
		t.Fatalf("input deps = %v, want [b]", names(desc.InputDeps))
	}
	if !reflect.DeepEqual(desc.BuildDeps, []build.Pkg{coreutils}) {
		t.Fatalf("build deps = %v, want [coreutils]", names(desc.BuildDeps))
	}
	if len(desc.RuntimeDeps) != 0 || len(desc.SysrootDeps) != 0 {
		t.Fatalf("bundle must not re-export its members as runtime/sysroot deps")
	}
}

func TestProvide(t *testing.T) {
	a := newFake("a")
	b := newFake("b")
	inner := &Bundle{Name: "inner", Packages: []build.Pkg{b}}
	env := &Bundle{Name: "base", Packages: []build.Pkg{a, inner}}

	if pkg, ok := env.Provide("base"); !ok || pkg != env {
		t.Fatalf("bundle did not provide itself")
	}
	if pkg, ok := env.Provide("a"); !ok || pkg != a {
		t.Fatalf("bundle did not provide direct member a")
	}
	if pkg, ok := env.Provide("b"); !ok || pkg != b {
		t.Fatalf("bundle did not search nested bundles")
	}
	if _, ok := env.Provide("missing"); ok {
		t.Fatalf("bundle provided a missing package")
	}
}

func TestFillFromBundle(t *testing.T) {
	a := newFake("a")
	env := &Bundle{Name: "base", Packages: []build.Pkg{a}}

	target := &struct {
		Base build.Pkg `dep-type:"build" dep-name:"base"`
		Dir  build.Pkg `dep-type:"build" dep-name:"a"`
	}{}
	if err := build.Fill(target, env); err != nil {
		t.Fatalf("Fill: %v", err)
	}
	if target.Base != env || target.Dir != a {
		t.Fatalf("filled base=%v dir=%v", target.Base, target.Dir)
	}
}

func TestFullNameDependsOnOrder(t *testing.T) {
	a := newFake("a")
	b := newFake("b")

	ab := build.FullName(&Bundle{Name: "test", Packages: []build.Pkg{a, b}})
	ba := build.FullName(&Bundle{Name: "test", Packages: []build.Pkg{b, a}})
	if ab == ba {
		t.Fatalf("FullName did not change when the merge order changed: %s", ab)
	}
}
