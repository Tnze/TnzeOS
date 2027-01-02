package llvm

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

// https://github.com/llvm/llvm-project/releases/download/llvmorg-18.1.8/llvm-project-18.1.8.src.tar.xz

// Target is one target triplet served by a Clang build. RuntimeDeps lists the
// packages programs compiled for Triple need at runtime, such as the target C
// library and compiler runtime libraries.
type Target struct {
	Triple      string
	RuntimeDeps []build.Pkg
}

// ClangPkg builds Clang, LLD and llvm-ar into one self-contained toolchain
// bundle with no GNU binutils.
//
// Unlike a GCC build, a single Clang serves every target listed in
// [ClangPkg.Targets]: [LookupToolchain] aims the driver at a target per
// invocation with --target=<triple> and links with LLD. Each target is listed
// explicitly with its runtime dependencies; neither the LLVM backends in
// TargetsToBuild nor the supported triplets in Targets are inferred from
// HostTriplet. HostTriplet only configures the machine the compiler itself
// runs on.
//
// The source is the upstream llvm-project monorepo: llvm/ is the CMake
// tree root, and clang/ and lld/ sit beside it, so clang and lld are
// enabled through LLVM_ENABLE_PROJECTS with no manual tree assembly.
type ClangPkg struct {
	PkgName string

	LLVMSource build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	Python build.Pkg
	CMake  build.Pkg
	Ninja  build.Pkg

	// BuildCC compiles this package's own host binaries.
	BuildCC build.Toolchain

	Zstd    build.Pkg
	ZLib    build.Pkg
	NCurses build.Pkg

	// HostTriplet is the GNU triplet of the machine the compiler runs on. It
	// configures the compiler's host and default target; the LLVM backends and
	// served triplets are configured explicitly below.
	HostTriplet string

	EnableProjects string // LLVM_ENABLE_PROJECTS
	// TargetsToBuild lists the LLVM backends compiled into the toolchain, for
	// example "AArch64" and "ARM". It is passed in explicitly and is not
	// derived from HostTriplet or Targets.
	TargetsToBuild []string
	// Targets lists every target triplet this bundle serves, together with the
	// runtime dependencies of programs compiled for that triplet.
	Targets []Target

	BuildTargets []string // ninja targets that produce the toolchain

	ExtraCMakeArgs []string
}

// FromSource resolves a Clang package running on hostTriplet with the given
// explicit LLVM backend list and target triplets. Each target is listed with
// its runtime dependencies rather than being derived from triplets.
func FromSource(buildPkgs, hostPkgs build.PkgProvider, sourceManager *source.SourceManager, hostTriplet string, targetsToBuild []string, targets []Target) (*ClangPkg, error) {
	if hostTriplet == "" {
		return nil, fmt.Errorf("clang: host triplet is empty")
	}
	normalizedTargetsToBuild, err := normalizeTargetsToBuild(targetsToBuild)
	if err != nil {
		return nil, err
	}
	normalizedTargets, err := normalizeTargets(targets)
	if err != nil {
		return nil, err
	}

	llvmSource, err := sourceManager.Fetch("llvm-project")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for llvm-project: %w", err)
	}

	var pkg ClangPkg
	pkg.PkgName = "clang"
	pkg.LLVMSource = llvmSource
	pkg.HostTriplet = hostTriplet
	pkg.EnableProjects = "clang;lld"
	pkg.TargetsToBuild = normalizedTargetsToBuild
	pkg.Targets = normalizedTargets
	pkg.BuildTargets = []string{"clang", "lld", "llvm-ar"}

	if err := build.SelectToolchain(&pkg.BuildCC, buildPkgs, hostTriplet); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for clang: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, buildPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, buildPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, buildPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, buildPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, buildPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, buildPkgs, "gawk"),
		build.Assign(&pkg.Grep, buildPkgs, "grep"),
		build.Assign(&pkg.Sed, buildPkgs, "sed"),
		build.Assign(&pkg.Python, buildPkgs, "python"),
		build.Assign(&pkg.CMake, buildPkgs, "cmake"),
		build.Assign(&pkg.Ninja, buildPkgs, "ninja"),
		build.Assign(&pkg.Zstd, hostPkgs, "zstd"),
		build.Assign(&pkg.ZLib, hostPkgs, "zlib"),
		build.Assign(&pkg.NCurses, hostPkgs, "ncurses"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for clang: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *ClangPkg) Name() string {
	if p.PkgName == "" {
		return "clang"
	}
	return p.PkgName
}

// Version implements [build.Pkg].
func (p *ClangPkg) Version() string { return p.LLVMSource.Version() }

// Category implements [build.Pkg].
func (p *ClangPkg) Category() build.PkgCategory { return build.CategoryDefault }

// LookupToolchain implements [build.ToolchainBundle]. It serves only triplets
// explicitly listed in [ClangPkg.Targets]; the returned commands are the
// unprefixed drivers and the per-target selection lives in the flags. The
// returned RuntimeDeps are the dependencies configured for that target.
func (p *ClangPkg) LookupToolchain(triple string) (build.Toolchain, bool) {
	for _, target := range p.Targets {
		if target.Triple != triple {
			continue
		}
		var runtimeDeps []build.Pkg
		if len(target.RuntimeDeps) > 0 {
			runtimeDeps = slices.Clone(target.RuntimeDeps)
		}
		targetFlag := "--target=" + triple
		return build.Toolchain{
			ToolchainBundle: p,
			Triple:          triple,
			CC:              "clang",
			CXX:             "clang++",
			CPP:             "clang-cpp",
			AR:              "llvm-ar",
			RANLIB:          "llvm-ranlib",
			CFLAGS:          []string{targetFlag},
			CXXFLAGS:        []string{targetFlag},
			LDFLAGS:         []string{targetFlag, "-fuse-ld=lld"},
			RuntimeDeps:     runtimeDeps,
		}, true
	}
	return build.Toolchain{}, false
}

// SetTargetLibC appends the final target C library to the runtime dependencies
// of the target serving triple. Call it after building the target libc and
// before selecting the toolchain for target packages. It returns an error when
// triple is not one of the explicitly configured targets.
func (p *ClangPkg) SetTargetLibC(triple string, libc build.Pkg) error {
	for i := range p.Targets {
		if p.Targets[i].Triple != triple {
			continue
		}
		if libc != nil && !slices.Contains(p.Targets[i].RuntimeDeps, libc) {
			p.Targets[i].RuntimeDeps = append(p.Targets[i].RuntimeDeps, libc)
		}
		return nil
	}
	return fmt.Errorf("clang: target %s is not configured", triple)
}

// Evaluate implements [build.Pkg].
func (p *ClangPkg) Evaluate(ctx build.BuildContext) error {
	if len(p.TargetsToBuild) == 0 {
		return fmt.Errorf("clang: no LLVM targets configured")
	}
	targetsToBuild := strings.Join(p.TargetsToBuild, ";")
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	ctx.InstallBuild(p.Python)
	ctx.InstallBuild(p.CMake)
	ctx.InstallBuild(p.Ninja)
	ctx.InstallBuild(p.BuildCC)
	for _, dep := range p.BuildCC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}
	ctx.InstallSysroot(p.Zstd)
	ctx.InstallSysroot(p.ZLib)
	ctx.InstallSysroot(p.NCurses)

	src, err := ctx.WritableInputPkg(p.LLVMSource, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// BuildCC compiles clang itself for the build machine; contribute its own
	// targeting flags (empty for a native GCC). No --sysroot: this is a
	// same-machine build of the compiler, configured directly by CMake below.
	if s := strings.Join(p.BuildCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS", s)
	}
	if s := strings.Join(p.BuildCC.CXXFLAGS, " "); s != "" {
		ctx.SetEnv("CXXFLAGS", s)
	}
	if s := strings.Join(p.BuildCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS", s)
	}

	configure := []string{
		"cmake",
		"-S", filepath.Join(src, "llvm"),
		"-B", "build",
		"-G", "Ninja",
		"-DCMAKE_BUILD_TYPE=Release",
		"-DCMAKE_INSTALL_PREFIX=/usr",
		"-DCMAKE_C_COMPILER=" + p.BuildCC.CC,
		"-DCMAKE_CXX_COMPILER=" + p.BuildCC.CXX,
		"-DLLVM_ENABLE_PROJECTS=" + p.EnableProjects,
		"-DLLVM_TARGETS_TO_BUILD=" + targetsToBuild,
		// The release tarballs ship neither gtest nor benchmark deps.
		"-DLLVM_INCLUDE_TESTS=OFF",
		"-DLLVM_INCLUDE_BENCHMARKS=OFF",
		"-DLLVM_HOST_TRIPLE=" + p.HostTriplet,
		// Bare invocations target the host; consumers select the target
		// through the flags from [LookupToolchain].
		"-DLLVM_DEFAULT_TARGET_TRIPLE=" + p.HostTriplet,
		// LLVM 18 headers use uint*_t without including <cstdint>, relying on
		// libstdc++ to pull it in transitively. GCC 15+ dropped those implicit
		// includes, so force <cstdint> into every C++ TU to compile LLVM with a
		// current GCC.
		"-DCMAKE_CXX_FLAGS=-include cstdint",
	}
	configure = append(configure, p.ExtraCMakeArgs...)

	if err := ctx.Run("cmake-configure", configure...); err != nil {
		return err
	}
	for _, t := range p.BuildTargets {
		if err := ctx.Run("ninja-build", "ninja", "-C", "build", t); err != nil {
			return err
		}
	}

	// The top-level install target covers every built component (clang, lld,
	// llvm-ar, headers and resource headers) through their install rules and
	// creates the clang driver symlinks, so install wholesale into DESTDIR.
	ctx.SetEnv("DESTDIR", ctx.Output())
	if err := ctx.Run("install", "ninja", "-C", "build", "install"); err != nil {
		return err
	}
	return nil
}

// normalizeTargetsToBuild validates and deduplicates the explicit LLVM
// backend list.
func normalizeTargetsToBuild(targets []string) ([]string, error) {
	var out []string
	for _, target := range targets {
		target = strings.TrimSpace(target)
		if target == "" {
			return nil, fmt.Errorf("clang: LLVM target is empty")
		}
		if !slices.Contains(out, target) {
			out = append(out, target)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("clang: at least one LLVM target is required")
	}
	return out, nil
}

// normalizeTargets validates an explicit target list and merges duplicate
// triplets.
func normalizeTargets(targets []Target) ([]Target, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("clang: at least one target is required")
	}
	out := make([]Target, 0, len(targets))
	for _, target := range targets {
		triple := strings.TrimSpace(target.Triple)
		if triple == "" {
			return nil, fmt.Errorf("clang: target triplet is empty")
		}
		var deps []build.Pkg
		for _, dep := range target.RuntimeDeps {
			if dep != nil && !slices.Contains(deps, dep) {
				deps = append(deps, dep)
			}
		}
		idx := slices.IndexFunc(out, func(t Target) bool { return t.Triple == triple })
		if idx < 0 {
			out = append(out, Target{Triple: triple, RuntimeDeps: deps})
			continue
		}
		for _, dep := range deps {
			if !slices.Contains(out[idx].RuntimeDeps, dep) {
				out[idx].RuntimeDeps = append(out[idx].RuntimeDeps, dep)
			}
		}
	}
	return out, nil
}

// BackendForTriplet maps a GNU triplet's architecture to its LLVM backend, or
// "" when unknown. Callers use it to build the explicit [ClangPkg.TargetsToBuild]
// list for a Clang package.
func BackendForTriplet(triplet string) string {
	arch := triplet
	if before, _, ok := strings.Cut(triplet, "-"); ok {
		arch = before
	}
	switch strings.ToLower(arch) {
	case "x86_64", "i386", "i486", "i586", "i686":
		return "X86"
	case "aarch64", "aarch64_be":
		return "AArch64"
	case "arm", "armv6l", "armv7l", "armv7hl", "thumbv7neon":
		return "ARM"
	case "riscv32", "riscv64":
		return "RISCV"
	case "loongarch32", "loongarch64":
		return "LoongArch"
	case "powerpc", "ppc", "powerpcle", "ppc64", "ppc64le", "powerpc64", "powerpc64le":
		return "PowerPC"
	case "mips", "mipsel", "mips64", "mips64el", "mipsr6", "mipsr6el", "mips64r6", "mips64r6el":
		return "Mips"
	case "s390", "s390x":
		return "SystemZ"
	case "sparc", "sparcv9", "sparc64":
		return "Sparc"
	case "wasm32", "wasm64":
		return "WebAssembly"
	default:
		return ""
	}
}

var (
	_ build.Pkg             = (*ClangPkg)(nil)
	_ build.ToolchainBundle = (*ClangPkg)(nil)
)
