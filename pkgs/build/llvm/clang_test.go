package llvm

import (
	"slices"
	"testing"

	"github.com/Tnze/TnzeOS/build"
)

type testPkg struct {
	build.PkgBase
}

func (p *testPkg) Evaluate(build.BuildContext) error { return nil }

func newTestPkg(name string) *testPkg {
	pkg := &testPkg{}
	pkg.PkgName = name
	pkg.PkgVersion = "1"
	pkg.PkgCategory = build.CategoryDefault
	return pkg
}

func TestClangExplicitTargets(t *testing.T) {
	libc := newTestPkg("libc")
	runtime := newTestPkg("runtime")
	clang := &ClangPkg{
		HostTriplet: "aarch64-linux-gnu",
		Targets: []Target{
			{Triple: "aarch64-linux-gnu", RuntimeDeps: []build.Pkg{libc, runtime}},
			{Triple: "arm-linux-gnueabihf"},
		},
	}

	tc, ok := clang.LookupToolchain("arm-linux-gnueabihf")
	if !ok {
		t.Fatal("LookupToolchain(arm-linux-gnueabihf) failed")
	}
	if tc.Triple != "arm-linux-gnueabihf" {
		t.Errorf("Triple = %q, want arm-linux-gnueabihf", tc.Triple)
	}
	if len(tc.RuntimeDeps) != 0 {
		t.Errorf("RuntimeDeps = %v, want empty", tc.RuntimeDeps)
	}

	tc, ok = clang.LookupToolchain("aarch64-linux-gnu")
	if !ok {
		t.Fatal("LookupToolchain(aarch64-linux-gnu) failed")
	}
	if !slices.Equal(tc.RuntimeDeps, []build.Pkg{libc, runtime}) {
		t.Errorf("RuntimeDeps = %v, want [libc runtime]", tc.RuntimeDeps)
	}

	// Same LLVM backend, but the triplet was not explicitly listed.
	if _, ok := clang.LookupToolchain("arm-linux-gnueabi"); ok {
		t.Error("LookupToolchain accepted an undeclared target triplet")
	}
	if _, ok := clang.LookupToolchain("x86_64-pc-linux-gnu"); ok {
		t.Error("LookupToolchain accepted an undeclared target triplet")
	}
}

func TestClangSetTargetLibC(t *testing.T) {
	libc := newTestPkg("libc")
	clang := &ClangPkg{
		Targets: []Target{{Triple: "aarch64-linux-gnu"}},
	}
	if err := clang.SetTargetLibC("aarch64-linux-gnu", libc); err != nil {
		t.Fatalf("SetTargetLibC: %v", err)
	}
	if err := clang.SetTargetLibC("aarch64-linux-gnu", libc); err != nil {
		t.Fatalf("SetTargetLibC duplicate: %v", err)
	}
	tc, ok := clang.LookupToolchain("aarch64-linux-gnu")
	if !ok {
		t.Fatal("LookupToolchain failed")
	}
	if !slices.Equal(tc.RuntimeDeps, []build.Pkg{libc}) {
		t.Errorf("RuntimeDeps = %v, want [libc]", tc.RuntimeDeps)
	}
	if err := clang.SetTargetLibC("arm-linux-gnueabihf", libc); err == nil {
		t.Error("SetTargetLibC accepted an undeclared target triplet")
	}
}

func TestClangTargetNormalization(t *testing.T) {
	libc := newTestPkg("libc")
	runtime := newTestPkg("runtime")
	targets, err := normalizeTargets([]Target{
		{Triple: " arm-linux-gnueabihf ", RuntimeDeps: []build.Pkg{runtime, nil}},
		{Triple: "aarch64-linux-gnu"},
		{Triple: "arm-linux-gnueabihf", RuntimeDeps: []build.Pkg{libc, runtime}},
	})
	if err != nil {
		t.Fatalf("normalizeTargets: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("got %d targets, want 2", len(targets))
	}
	if targets[0].Triple != "arm-linux-gnueabihf" || !slices.Equal(targets[0].RuntimeDeps, []build.Pkg{runtime, libc}) {
		t.Errorf("targets[0] = %+v, want arm-linux-gnueabihf with [runtime libc]", targets[0])
	}
	if targets[1].Triple != "aarch64-linux-gnu" {
		t.Errorf("targets[1].Triple = %q, want aarch64-linux-gnu", targets[1].Triple)
	}

	backends, err := normalizeTargetsToBuild([]string{" AArch64 ", "ARM", "AArch64"})
	if err != nil {
		t.Fatalf("normalizeTargetsToBuild: %v", err)
	}
	if !slices.Equal(backends, []string{"AArch64", "ARM"}) {
		t.Errorf("backends = %v, want [AArch64 ARM]", backends)
	}
	if _, err := normalizeTargets(nil); err == nil {
		t.Error("normalizeTargets accepted an empty target list")
	}
	if _, err := normalizeTargetsToBuild(nil); err == nil {
		t.Error("normalizeTargetsToBuild accepted an empty backend list")
	}
	if _, err := normalizeTargetsToBuild([]string{""}); err == nil {
		t.Error("normalizeTargetsToBuild accepted an empty backend")
	}
	if got := BackendForTriplet("arm-linux-gnueabihf"); got != "ARM" {
		t.Errorf("BackendForTriplet(arm) = %q, want ARM", got)
	}
	if got := BackendForTriplet("unknown-arch-linux-gnu"); got != "" {
		t.Errorf("BackendForTriplet(unknown) = %q, want empty", got)
	}
}
