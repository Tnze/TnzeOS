package exec

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Tnze/TnzeOS/build"
)

type fakePkg struct {
	name, version string
	category      build.PkgCategory
	eval          func(build.BuildContext) error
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

func resolveForTest(t *testing.T, pkg build.Pkg) *resolvedPlan {
	t.Helper()
	r := newResolver(t.TempDir())
	rp, err := r.resolve(pkg)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return rp
}

func TestPlanDeterministicHash(t *testing.T) {
	eval := func(content string, desc string) func(build.BuildContext) error {
		return func(ctx build.BuildContext) error {
			ctx.SetEnv("PATH", "/bin")
			if _, err := ctx.InputString(content, "config"); err != nil {
				return err
			}
			return ctx.Run(desc, "true")
		}
	}

	a := resolveForTest(t, &fakePkg{name: "x", version: "1", eval: eval("abc", "configure")})
	b := resolveForTest(t, &fakePkg{name: "x", version: "1", eval: eval("abc", "configure")})
	if a.fullDigest != b.fullDigest {
		t.Fatal("same plan produced different digests")
	}
	if a.outputPath != b.outputPath {
		t.Fatal("same plan produced different output paths")
	}

	// desc is only a log hint and must not affect the hash.
	c := resolveForTest(t, &fakePkg{name: "x", version: "1", eval: eval("abc", "different-desc")})
	if a.fullDigest != c.fullDigest {
		t.Fatal("run description affected plan digest")
	}

	// Input content affects the hash.
	d := resolveForTest(t, &fakePkg{name: "x", version: "1", eval: eval("def", "configure")})
	if a.fullDigest == d.fullDigest {
		t.Fatal("input content did not affect plan digest")
	}
}

func TestDependencyDigestPropagation(t *testing.T) {
	depV1 := &fakePkg{name: "dep", version: "1", eval: func(ctx build.BuildContext) error {
		return ctx.Run("make", "make")
	}}
	depV2 := &fakePkg{name: "dep", version: "1", eval: func(ctx build.BuildContext) error {
		return ctx.Run("make", "make", "all")
	}}

	makeParent := func(dep build.Pkg, target string) *resolvedPlan {
		return resolveForTest(t, &fakePkg{name: "parent", version: "1", eval: func(ctx build.BuildContext) error {
			ctx.InstallBuild(dep)
			if _, err := ctx.InputPkg(dep, target); err != nil {
				return err
			}
			return ctx.Run("make", "make")
		}})
	}

	p1 := makeParent(depV1, "source")
	p2 := makeParent(depV2, "source")
	if p1.fullDigest == p2.fullDigest {
		t.Fatal("dependency build step change did not affect parent digest")
	}
	if p1.outputPath == p2.outputPath {
		t.Fatal("dependency build step change did not affect parent output path")
	}

	// InstallBuild alone must also propagate dependency identity.
	makeBuildOnly := func(dep build.Pkg) *resolvedPlan {
		return resolveForTest(t, &fakePkg{name: "parent", version: "1", eval: func(ctx build.BuildContext) error {
			ctx.InstallBuild(dep)
			return ctx.Run("make", "make")
		}})
	}
	if makeBuildOnly(depV1).fullDigest == makeBuildOnly(depV2).fullDigest {
		t.Fatal("InstallBuild dependency change did not affect parent digest")
	}
}

func TestInputTargetDedup(t *testing.T) {
	pkg := &fakePkg{name: "dedup", version: "1", eval: func(ctx build.BuildContext) error {
		a, err := ctx.InputString("a", "source")
		if err != nil {
			return err
		}
		b, err := ctx.InputString("b", "source")
		if err != nil {
			return err
		}
		c, err := ctx.InputString("c", "other")
		if err != nil {
			return err
		}
		if a != "/build/source" || b != "/build/source.1" || c != "/build/other" {
			t.Errorf("unexpected input paths: %q, %q, %q", a, b, c)
		}
		return nil
	}}
	resolveForTest(t, pkg)
}

func TestInputFSHash(t *testing.T) {
	mk := func(content string) *fakePkg {
		return &fakePkg{name: "fs", version: "1", eval: func(ctx build.BuildContext) error {
			fsys := fstest.MapFS{
				"dir/a.txt": &fstest.MapFile{Data: []byte(content), Mode: 0o644},
			}
			_, err := ctx.InputFS(fsys, "embedded")
			return err
		}}
	}
	a := resolveForTest(t, mk("hello"))
	b := resolveForTest(t, mk("hello"))
	c := resolveForTest(t, mk("world"))
	if a.fullDigest != b.fullDigest {
		t.Fatal("same FS produced different digests")
	}
	if a.fullDigest == c.fullDigest {
		t.Fatal("FS content change did not affect digest")
	}
}

func TestInputFileHash(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dl", "a.tar")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newResolver(dir)
	pkg := &fakePkg{name: "f", version: "1", eval: func(ctx build.BuildContext) error {
		_, err := ctx.InputFile("dl/a.tar", "source")
		return err
	}}
	a, err := r.resolve(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	r2 := newResolver(dir)
	b, err := r2.resolve(&fakePkg{name: "f", version: "1", eval: pkg.eval})
	if err != nil {
		t.Fatal(err)
	}
	if a.fullDigest == b.fullDigest {
		t.Fatal("host input file content change did not affect digest")
	}
}

func TestBuildPathsUseRuntimeClosureNotBuildClosure(t *testing.T) {
	runtimeLeaf := &fakePkg{name: "runtime-leaf", version: "1"}
	runtimeDep := &fakePkg{name: "runtime-dep", version: "1", eval: func(ctx build.BuildContext) error {
		ctx.InstallSysroot(runtimeLeaf)
		return nil
	}}
	toolBuildDep := &fakePkg{name: "tool-build-dep", version: "1"}
	tool := &fakePkg{name: "tool", version: "1", eval: func(ctx build.BuildContext) error {
		ctx.InstallBuild(toolBuildDep)
		ctx.InstallSysroot(runtimeDep)
		return nil
	}}

	root := resolveForTest(t, &fakePkg{name: "root", version: "1", eval: func(ctx build.BuildContext) error {
		ctx.InstallBuild(tool)
		return nil
	}})
	toolRP := resolveForTest(t, tool)
	buildPaths := collectBuildPaths(root)
	has := func(p string) bool {
		for _, got := range buildPaths {
			if got == p {
				return true
			}
		}
		return false
	}
	if !has(toolRP.outputPath) {
		t.Fatalf("build paths %v missing tool itself", buildPaths)
	}
	for _, p := range []*fakePkg{runtimeDep, runtimeLeaf} {
		rp := resolveForTest(t, p)
		if !has(rp.outputPath) {
			t.Fatalf("build paths %v missing runtime dep %s", buildPaths, p.name)
		}
	}
	if rp := resolveForTest(t, toolBuildDep); has(rp.outputPath) {
		t.Fatalf("build paths %v must not include tool's InstallBuild dep %s", buildPaths, toolBuildDep.name)
	}
}

func TestPrebuiltOutputPath(t *testing.T) {
	p := &fakePkg{name: "bash", version: "5.3", category: build.CategoryPrebuilt}
	rp := resolveForTest(t, p)
	if rp.outputPath != "prebuilts/bash-5.3" {
		t.Fatalf("outputPath = %q, want prebuilts/bash-5.3", rp.outputPath)
	}
}
