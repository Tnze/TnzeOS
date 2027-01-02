package llvm

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://github.com/llvm/llvm-project/releases/download/llvmorg-18.1.8/llvm-project-18.1.8.src.tar.xz

// ClangPkg builds Clang, LLD and llvm-ar into one self-contained toolchain
// bundle with no GNU binutils.
//
// Unlike a GCC build, a single Clang serves every architecture listed in
// TargetsToBuild: [LookupToolchain] aims the driver at a target per
// invocation with --target=<triple> and links with LLD. PlatformTriplets
// describes where the binaries run: Build/Host is that machine, and Target
// only seeds the default [TargetsToBuild].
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

	PlatformTriplets gnu.PlatformTriplets

	EnableProjects string // LLVM_ENABLE_PROJECTS
	TargetsToBuild string // LLVM_TARGETS_TO_BUILD, ";"-separated backends

	BuildTargets []string // ninja targets that produce the toolchain

	ExtraCMakeArgs []string

	// runtimeDeps maps a target triplet to the runtime dependencies of the
	// toolchain serving that triplet, such as the target C library and the
	// compiler runtime. It is filled after those packages have been built.
	runtimeDeps map[string][]build.Pkg
}

func FromSource(buildPkgs, hostPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ClangPkg, error) {
	llvmSource, err := sourceManager.Fetch("llvm-project")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for llvm-project: %w", err)
	}

	var pkg ClangPkg
	pkg.PkgName = "clang"
	pkg.LLVMSource = llvmSource
	pkg.PlatformTriplets = triplets
	pkg.EnableProjects = "clang;lld"
	pkg.TargetsToBuild = defaultTargetsToBuild(triplets)
	pkg.BuildTargets = []string{"clang", "lld", "llvm-ar"}

	if err := build.SelectToolchain(&pkg.BuildCC, buildPkgs, triplets.Host); err != nil {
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

// LookupToolchain implements [build.ToolchainBundle]. It serves any triplet
// whose backend is enabled in [ClangPkg.TargetsToBuild]; the returned
// commands are the unprefixed drivers and the per-target selection lives
// in the flags. RuntimeDeps is empty unless SetTargetLibC attached a target
// runtime for the requested triplet.
func (p *ClangPkg) LookupToolchain(triple string) (build.Toolchain, bool) {
	if !p.supportsTriplet(triple) {
		return build.Toolchain{}, false
	}
	target := "--target=" + triple
	var runtimeDeps []build.Pkg
	if deps := p.runtimeDeps[triple]; len(deps) > 0 {
		runtimeDeps = slices.Clone(deps)
	}
	return build.Toolchain{
		ToolchainBundle: p,
		Triple:          triple,
		CC:              "clang",
		CXX:             "clang++",
		CPP:             "clang-cpp",
		AR:              "llvm-ar",
		RANLIB:          "llvm-ranlib",
		CFLAGS:          []string{target},
		CXXFLAGS:        []string{target},
		LDFLAGS:         []string{target, "-fuse-ld=lld"},
		RuntimeDeps:     runtimeDeps,
	}, true
}

// SetTargetLibC sets the target C library as a runtime dependency of the
// toolchain serving triple. Call it after building the target libc and before
// selecting the toolchain for target packages.
func (p *ClangPkg) SetTargetLibC(triple string, libc build.Pkg) {
	if p.runtimeDeps == nil {
		p.runtimeDeps = make(map[string][]build.Pkg)
	}
	deps := p.runtimeDeps[triple]
	if libc == nil {
		if len(deps) == 0 {
			delete(p.runtimeDeps, triple)
		}
		return
	}
	if !slices.Contains(deps, libc) {
		p.runtimeDeps[triple] = append(deps, libc)
	}
}

// AddTargetRuntimeDep adds a runtime dependency for software built with the
// toolchain serving triple.
func (p *ClangPkg) AddTargetRuntimeDep(triple string, dep build.Pkg) {
	if dep == nil {
		return
	}
	if p.runtimeDeps == nil {
		p.runtimeDeps = make(map[string][]build.Pkg)
	}
	if !slices.Contains(p.runtimeDeps[triple], dep) {
		p.runtimeDeps[triple] = append(p.runtimeDeps[triple], dep)
	}
}

func (p *ClangPkg) supportsTriplet(triple string) bool {
	backend := backendForTriplet(triple)
	if backend == "" {
		return false
	}
	for t := range strings.SplitSeq(p.TargetsToBuild, ";") {
		t = strings.TrimSpace(t)
		switch {
		case strings.EqualFold(t, "All"), strings.EqualFold(t, backend):
			return true
		case strings.EqualFold(t, "Native") && triple == p.PlatformTriplets.Host:
			return true
		}
	}
	return false
}

// Evaluate implements [build.Pkg].
func (p *ClangPkg) Evaluate(ctx build.BuildContext) error {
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
		"-DLLVM_TARGETS_TO_BUILD=" + p.TargetsToBuild,
		// The release tarballs ship neither gtest nor benchmark deps.
		"-DLLVM_INCLUDE_TESTS=OFF",
		"-DLLVM_INCLUDE_BENCHMARKS=OFF",
		"-DLLVM_HOST_TRIPLE=" + p.PlatformTriplets.Host,
		// Bare invocations target the host; consumers select the target
		// through the flags from [LookupToolchain].
		"-DLLVM_DEFAULT_TARGET_TRIPLE=" + p.PlatformTriplets.Host,
		// LLVM 18 headers use uint*_t without including <cstdint>, relying on
		// libstdc++ to pull it in transitively. GCC 15+ dropped those implicit
		// includes, so force <cstdint> into every C++ TU to compile LLVM with a
		// current GCC.
		"-DCMAKE_CXX_FLAGS=-include cstdint",
		// Clang runs as a build tool; link its executables statically against
		// libstdc++ and libgcc so it does not need the GCC package (or a
		// separately packaged runtime copy) in consuming build roots.
		"-DCMAKE_EXE_LINKER_FLAGS=-static-libstdc++ -static-libgcc",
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

// defaultTargetsToBuild returns backends covering the host and target
// architectures, or "Native" when either is unknown.
func defaultTargetsToBuild(triplets gnu.PlatformTriplets) string {
	var backends []string
	for _, triple := range []string{triplets.Host, triplets.Target} {
		b := backendForTriplet(triple)
		if b == "" {
			return "Native"
		}
		dup := slices.Contains(backends, b)
		if !dup {
			backends = append(backends, b)
		}
	}
	return strings.Join(backends, ";")
}

// backendForTriplet maps a GNU triplet's architecture to its LLVM backend,
// or "" when unknown.
func backendForTriplet(triplet string) string {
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
