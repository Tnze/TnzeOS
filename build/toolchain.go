package build

import (
	"fmt"
)

// ToolchainBundle is the package-management view of a toolchain: one
// installable Pkg output that provides toolchains for one or more target
// triplets. A GCC build serves exactly one triplet; a Clang+LLD build
// serves every triplet it has a backend for.
type ToolchainBundle interface {
	Pkg

	// LookupToolchain resolves this bundle for triple. ok is false when
	// the bundle cannot produce code for that target.
	LookupToolchain(triple string) (Toolchain, bool)
}

// Toolchain is a ToolchainBundle aimed at one concrete target triplet,
// fully resolved at graph construction time: package recipes keep it in a
// struct field and read it directly during evaluation.
//
// All commands are single words, found in / once the owning bundle's
// runtime closure is mounted. The FLAGS fields hold only this toolchain's
// own per-target flags (--target=, -fuse-ld=, ...); a native GCC bundle
// leaves them empty. The sandbox policy --sysroot and any package-specific
// flags are NOT the toolchain's concern: a recipe merges tc.CFLAGS with them
// and exports the result itself, e.g.
//
//	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(tc.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
//
// so the toolchain's required targeting flags come first and the recipe's
// flags can refine them. The Toolchain holds no behavior: it never touches a
// [BuildContext].
//
// RuntimeDeps are the packages software compiled by this toolchain needs at
// runtime on top of the compiler itself, such as the target C library and the
// shared GCC runtime (libgcc_s.so). A recipe declares them as its own runtime
// dependencies:
//
//	for _, dep := range tc.RuntimeDeps {
//		ctx.InstallSysroot(dep)
//	}
//
// A freestanding or statically linked toolchain leaves RuntimeDeps empty.
type Toolchain struct {
	ToolchainBundle

	Triple string

	CC     string
	CXX    string
	CPP    string
	AR     string
	AS     string
	RANLIB string

	CFLAGS   []string
	CXXFLAGS []string
	LDFLAGS  []string

	RuntimeDeps []Pkg
}

// SelectToolchain picks the first bundle in provider that can compile for
// triple. Provider order is the preference policy.
func SelectToolchain(out *Toolchain, provider PkgProvider, triple string) error {
	if provider == nil {
		return fmt.Errorf("no provider for toolchain targeting %s", triple)
	}

	var candidates []string
	for pkg := range provider.AllPkgs() {
		tb, ok := pkg.(ToolchainBundle)
		if !ok {
			continue
		}
		candidates = append(candidates, fmt.Sprintf("%s-%s", tb.Name(), tb.Version()))
		if tc, ok := tb.LookupToolchain(triple); ok {
			*out = tc
			return nil
		}
	}

	if len(candidates) == 0 {
		return fmt.Errorf("no toolchain package providing target %s", triple)
	}
	return fmt.Errorf("none of the toolchain candidates %v provides target %s", candidates, triple)
}

func SelectBinUtils(out *BinUtilsPkg, provider PkgProvider, triple string) error {
	if provider == nil {
		return fmt.Errorf("no provider for binutil targeting %s", triple)
	}

	for pkg := range provider.AllPkgs() {
		if binutils, ok := pkg.(BinUtilsPkg); ok {
			if binutils.Target() == triple {
				*out = binutils
				return nil
			}
		}
	}
	return fmt.Errorf("binutils for target %s is not found", triple)
}
