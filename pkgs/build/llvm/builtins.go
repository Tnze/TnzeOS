package llvm

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// BuiltinsPkg builds the compiler-rt builtins for a target triplet using the
// Clang toolchain. The resulting archive and startup objects are installed in
// the conventional GCC runtime directory so that Clang discovers them through
// its GCC installation detection, providing the target compiler runtime
// (libgcc.a, crtbegin/crtend objects) without a GCC build.
type BuiltinsPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	GAwk      build.Pkg
	Grep      build.Pkg
	Sed       build.Pkg
	Python    build.Pkg
	CMake     build.Pkg
	Ninja     build.Pkg

	CC build.Toolchain

	Target string
	// CompilerTarget is the triple passed to the compiler while building the
	// builtins. It may carry a more specific architecture than Target.
	CompilerTarget string
	PkgName        string
}

// BuiltinsFromSource fetches the llvm-project source and resolves the
// compiler-rt builtins package for triplets.Host.
func BuiltinsFromSource(hostPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*BuiltinsPkg, error) {
	src, err := sourceManager.Fetch("llvm-project")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for compiler-rt: %w", err)
	}
	var pkg BuiltinsPkg
	pkg.Source = src
	pkg.Target = triplets.Host
	pkg.CompilerTarget = triplets.Host
	if rest, ok := strings.CutPrefix(triplets.Host, "arm-"); ok {
		// compiler-rt's plain arm builtins use ARMv7 assembly, which is not
		// available on older cores. Build the portable C builtins for ARMv6.
		pkg.CompilerTarget = "armv6-" + rest
	}
	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select toolchain for compiler-rt: %w", err)
	}
	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Python, hostPkgs, "python"),
		build.Assign(&pkg.CMake, hostPkgs, "cmake"),
		build.Assign(&pkg.Ninja, hostPkgs, "ninja"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for compiler-rt: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *BuiltinsPkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "compiler-rt"
}

// Version implements [build.Pkg].
func (p *BuiltinsPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *BuiltinsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *BuiltinsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	ctx.InstallBuild(p.Python)
	ctx.InstallBuild(p.CMake)
	ctx.InstallBuild(p.Ninja)
	ctx.InstallBuild(p.CC)

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	configure := []string{
		"cmake",
		"-S", filepath.Join(src, "compiler-rt", "lib", "builtins"),
		"-B", "build",
		"-G", "Ninja",
		"-DCMAKE_BUILD_TYPE=Release",
		"-DCMAKE_C_COMPILER=" + p.CC.CC,
		"-DCMAKE_CXX_COMPILER=" + p.CC.CXX,
		"-DCMAKE_ASM_COMPILER=" + p.CC.CC,
		"-DCMAKE_C_COMPILER_TARGET=" + p.CompilerTarget,
		"-DCMAKE_CXX_COMPILER_TARGET=" + p.CompilerTarget,
		"-DCMAKE_ASM_COMPILER_TARGET=" + p.CompilerTarget,
		"-DCOMPILER_RT_DEFAULT_TARGET_ONLY=ON",
		"-DLLVM_ENABLE_PER_TARGET_RUNTIME_DIR=OFF",
		"-DLLVM_CMAKE_DIR=/usr/lib/cmake/llvm",
		"-DLLVM_MAIN_SRC_DIR=" + filepath.Join(src, "llvm"),
	}
	if err := ctx.Run("cmake-configure", configure...); err != nil {
		return err
	}
	if err := ctx.Run("ninja-build", "ninja", "-C", "build"); err != nil {
		return err
	}

	gccDir := filepath.Join(ctx.Output(), "usr", "lib", "gcc", p.Target, p.Source.Version())
	libDir := filepath.Join("build", "lib", "linux")
	rtArch := compilerRTLibraryArch(p.CompilerTarget)
	if err := ctx.Run("mkdir", "mkdir", "-p", gccDir); err != nil {
		return err
	}
	builtins := filepath.Join(libDir, "libclang_rt.builtins-"+rtArch+".a")
	if err := ctx.Run("install-builtins", "cp", builtins, filepath.Join(gccDir, "libgcc.a")); err != nil {
		return err
	}
	if err := ctx.Run("create-libgcc-eh", "llvm-ar", "rcs", filepath.Join(gccDir, "libgcc_eh.a")); err != nil {
		return err
	}
	for _, base := range []string{"crtbegin", "crtend"} {
		src := filepath.Join(libDir, "clang_rt."+base+"-"+rtArch+".o")
		for _, suffix := range []string{"", "S", "T"} {
			dst := filepath.Join(gccDir, base+suffix+".o")
			if err := ctx.Run("install-"+base+suffix, "cp", src, dst); err != nil {
				return err
			}
		}
	}
	return ctx.Run("create-libgcc-s", "clang",
		"--target="+p.Target,
		"-fuse-ld=lld",
		"-shared", "-nostdlib",
		"-Wl,-soname,libgcc_s.so.1",
		"-o", filepath.Join(gccDir, "libgcc_s.so"),
		"-x", "c", "/dev/null",
	)
}

// compilerRTLibraryArch returns the architecture suffix compiler-rt uses in
// its library file names.
func compilerRTLibraryArch(target string) string {
	arch := target
	if before, _, ok := strings.Cut(target, "-"); ok {
		arch = before
	}
	if strings.HasPrefix(arch, "arm") && !strings.HasPrefix(arch, "arm64") {
		if strings.HasSuffix(target, "hf") {
			return "armhf"
		}
		return "arm"
	}
	return arch
}

var _ build.Pkg = (*BuiltinsPkg)(nil)
