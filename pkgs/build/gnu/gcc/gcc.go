package gcc

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

type GCCPkg struct {
	PkgName string
	Source  build.Pkg

	// Packages runs on build

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg
	GAwk      build.Pkg
	Grep      build.Pkg
	Sed       build.Pkg
	M4        build.Pkg
	Make      build.Pkg
	Tar       build.Pkg

	BuildCC build.Toolchain
	CC      build.Toolchain
	// TargetCC is used to compile libc++ for target platform. This is required
	// in case of Build != Host, the generated compiler could not run on build machine.
	TargetCC build.Toolchain

	// Packages runs on host

	HostGMP           build.Pkg
	HostMPFR          build.Pkg
	HostMPC           build.Pkg
	HostCrossBinUtils build.BinUtilsPkg
	// BuildCrossBinUtils is the target binutils that runs on the build
	// machine. It differs from HostCrossBinUtils when the compiler's host is
	// not the build machine (Canadian cross).
	BuildCrossBinUtils build.BinUtilsPkg

	// Packages runs on target

	TargetSysroot build.Pkg
	// TargetLibC is the target C library that programs compiled by this GCC
	// need at runtime. It is nil for gcc-initial, which produces no runtime
	// libraries.
	TargetLibC build.Pkg

	// Target runtime libraries built from the same build tree. They are
	// separate packages exposed through [Toolchain.RuntimeDeps] instead of
	// being part of the gcc output.
	libGCC    build.Pkg
	libStdCXX build.Pkg

	// Additional options

	PlatformTriplets   gnu.PlatformTriplets
	Languages          string
	ExtraConfigureArgs []string
}

func FromSource(
	buildPkgs, hostPkgs, targetPkgs build.PkgProvider,
	sourceManager *source.SourceManager,
	triplets gnu.PlatformTriplets,
) (*GCCPkg, error) {
	source, err := sourceManager.Fetch("gcc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gcc: %w", err)
	}
	source.SetLicenseHint("GPL-3.0-or-later WITH GCC-exception-3.1", "GCC is GPLv3+ with the GCC Runtime Library Exception; the root ships GPL/LGPL/runtime notices")

	var pkg GCCPkg
	pkg.PkgName = "gcc"
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	pkg.Languages = "c,c++"

	if triplets.Build != triplets.Host {
		if err := build.SelectToolchain(&pkg.TargetCC, buildPkgs, triplets.Target); err != nil {
			return nil, fmt.Errorf("failed to select target toolchain: %w", err)
		}
	}

	if err := errors.Join(
		build.SelectToolchain(&pkg.BuildCC, buildPkgs, triplets.Build),
		build.SelectToolchain(&pkg.CC, buildPkgs, triplets.Host),

		build.Assign(&pkg.Bash, buildPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, buildPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, buildPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, buildPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, buildPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, buildPkgs, "gawk"),
		build.Assign(&pkg.Grep, buildPkgs, "grep"),
		build.Assign(&pkg.Sed, buildPkgs, "sed"),
		build.Assign(&pkg.M4, buildPkgs, "m4"),
		build.Assign(&pkg.Make, buildPkgs, "make"),
		build.Assign(&pkg.Tar, buildPkgs, "tar"),

		build.Assign(&pkg.HostGMP, hostPkgs, "gmp"),
		build.Assign(&pkg.HostMPFR, hostPkgs, "mpfr"),
		build.Assign(&pkg.HostMPC, hostPkgs, "mpc"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc: %w", err)
	}

	if err = build.SelectBinUtils(&pkg.HostCrossBinUtils, hostPkgs, triplets.Target); err != nil {
		return nil, fmt.Errorf("could not found a binutils targeting %s in provided hostPkgs", triplets.Target)
	}
	if triplets.Build != triplets.Host {
		if err = build.SelectBinUtils(&pkg.BuildCrossBinUtils, buildPkgs, triplets.Target); err != nil {
			return nil, fmt.Errorf("could not found a build-machine binutils targeting %s in provided buildPkgs", triplets.Target)
		}
	}

	// Set the target sysroot package before filling dependencies below.
	var sysrootPkgs sysrootPkg
	sysrootPkgs.PkgName = "gcc-target-sysroot"

	if err := errors.Join(
		build.Assign(&sysrootPkgs.Bash, buildPkgs, "bash"),
		build.Assign(&sysrootPkgs.CoreUtils, buildPkgs, "coreutils"),
		build.Assign(&sysrootPkgs.Inputs.LibC, targetPkgs, "glibc"),
		build.Assign(&sysrootPkgs.Inputs.LinuxHeaders, targetPkgs, "linux-headers"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill target-sysroot: %w", err)
	}

	pkg.TargetSysroot = &sysrootPkgs
	pkg.TargetLibC = sysrootPkgs.Inputs.LibC

	pkg.libGCC = &libGCCPkg{gcc: &pkg}
	pkg.libStdCXX = &libStdCXXPkg{gcc: &pkg}

	return &pkg, nil
}

// FromSourceInitial crate initial gcc for building temporary libc headers.
// This allow breaking cycle rely chain for glibc and gcc.
func FromSourceInitial(
	buildPkgs, hostPkgs, targetPkgs build.PkgProvider,
	sourceManager *source.SourceManager,
	triplets gnu.PlatformTriplets,
) (*GCCPkg, error) {
	source, err := sourceManager.Fetch("gcc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gcc: %w", err)
	}
	source.SetLicenseHint("GPL-3.0-or-later WITH GCC-exception-3.1", "GCC is GPLv3+ with the GCC Runtime Library Exception; the root ships GPL/LGPL/runtime notices")

	var pkg GCCPkg
	pkg.PkgName = "gcc-initial"
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	pkg.Languages = "c"

	if err := errors.Join(
		build.SelectToolchain(&pkg.BuildCC, buildPkgs, triplets.Build),
		build.SelectToolchain(&pkg.CC, buildPkgs, triplets.Host),

		build.Assign(&pkg.Bash, buildPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, buildPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, buildPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, buildPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, buildPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, buildPkgs, "gawk"),
		build.Assign(&pkg.Grep, buildPkgs, "grep"),
		build.Assign(&pkg.Sed, buildPkgs, "sed"),
		build.Assign(&pkg.M4, buildPkgs, "m4"),
		build.Assign(&pkg.Make, buildPkgs, "make"),
		build.Assign(&pkg.Tar, buildPkgs, "tar"),
		build.Assign(&pkg.HostGMP, hostPkgs, "gmp"),
		build.Assign(&pkg.HostMPFR, hostPkgs, "mpfr"),
		build.Assign(&pkg.HostMPC, hostPkgs, "mpc"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc: %w", err)
	}

	if err = build.SelectBinUtils(&pkg.HostCrossBinUtils, hostPkgs, triplets.Target); err != nil {
		return nil, fmt.Errorf("could not found a binutils targeting %s in provided hostPkgs", triplets.Target)
	}
	if triplets.Build != triplets.Host {
		if err = build.SelectBinUtils(&pkg.BuildCrossBinUtils, buildPkgs, triplets.Target); err != nil {
			return nil, fmt.Errorf("could not found a build-machine binutils targeting %s in provided buildPkgs", triplets.Target)
		}
	}

	var sysrootPkgs sysrootPkg
	sysrootPkgs.PkgName = "gcc-target-sysroot"

	if err := errors.Join(
		build.Assign(&sysrootPkgs.Bash, buildPkgs, "bash"),
		build.Assign(&sysrootPkgs.CoreUtils, buildPkgs, "coreutils"),
		build.AssignOptional(&sysrootPkgs.Inputs.LibC, targetPkgs, "glibc"),
		build.Assign(&sysrootPkgs.Inputs.LinuxHeaders, targetPkgs, "linux-headers"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill target-sysroot: %w", err)
	}

	pkg.TargetSysroot = &sysrootPkgs
	// gcc-initial produces no runtime libraries, so TargetLibC,
	// TargetRuntimeLibs and its Toolchain.RuntimeDeps stay empty.

	pkg.ExtraConfigureArgs = []string{
		"--without-headers",
		"--with-newlib",
		"--disable-bootstrap",
		"--disable-shared",
		"--disable-threads",
		"--disable-libatomic",
		"--disable-libssp",
		"--disable-libgomp",
		"--disable-libquadmath",
		"--disable-libcc1",
		"--disable-libsanitizer",
		"--disable-libstdcxx",
		"--disable-gcov",
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (g *GCCPkg) Name() string {
	if g.PkgName == "" {
		return "gcc"
	}
	return g.PkgName
}

// Version implements [build.Pkg].
func (g *GCCPkg) Version() string { return g.Source.Version() }

// Category implements [build.Pkg].
func (g *GCCPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg]. It builds and installs gcc from source,
// then stages the target runtime libraries for the libgcc and libstdcxx
// packages.
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
	g.declareDependencies(ctx)

	src, err := ctx.InputPkg(g.Source, "/source")
	if err != nil {
		return err
	}

	targetSysroot, err := ctx.InputPkg(g.TargetSysroot, "/target-sysroot")
	if err != nil {
		return err
	}

	g.setEnv(ctx)

	if err := ctx.Run("configure-help", filepath.Join(src, "configure"), "--help"); err != nil {
		return err
	}

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-build-sysroot=" + targetSysroot,
		"--with-gmp=/sysroot/usr",
		"--with-mpfr=/sysroot/usr",
		"--with-mpc=/sysroot/usr",
		g.PlatformTriplets.BuildArg(),
		g.PlatformTriplets.HostArg(),
		g.PlatformTriplets.TargetArg(),
		"--enable-languages=" + g.Languages,
		"--disable-multilib",
		"--disable-nls",
		"--disable-libsanitizer",
	}
	args = append(args, g.ExtraConfigureArgs...)
	args = append(args,
		"CC_FOR_BUILD="+g.BuildCC.CC,
		"CXX_FOR_BUILD="+g.BuildCC.CXX,
		"CPP_FOR_BUILD="+g.BuildCC.CPP,
		"AR_FOR_BUILD="+g.BuildCC.AR,
		"AS_FOR_BUILD="+g.BuildCC.AS,
		"CC="+g.CC.CC,
		"CXX="+g.CC.CXX,
		"CPP="+g.CC.CPP,
		"AR="+g.CC.AR,
		"AS="+g.CC.AS,
	)

	if g.TargetCC.ToolchainBundle != nil {
		args = append(args,
			"CC_FOR_TARGET="+g.TargetCC.CC,
			"CXX_FOR_TARGET="+g.TargetCC.CXX,
			"CPP_FOR_TARGET="+g.TargetCC.CPP,
			"AR_FOR_TARGET="+g.TargetCC.AR,
			"AS_FOR_TARGET="+g.TargetCC.AS,
		)
	}

	if len(g.BuildCC.CFLAGS) > 0 {
		args = append(args, "CFLAGS="+strings.Join(g.BuildCC.CFLAGS, " "))
	}
	if len(g.BuildCC.CXXFLAGS) > 0 {
		args = append(args, "CXXFLAGS="+strings.Join(g.BuildCC.CXXFLAGS, " "))
	}
	if len(g.BuildCC.LDFLAGS) > 0 {
		args = append(args, "LDFLAGS="+strings.Join(g.BuildCC.LDFLAGS, " "))
	}

	ctx.Symlink("/usr/bin/cpp", "/lib/cpp")

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	if err := ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	return g.stageTargetRuntime(ctx)
}

// declareDependencies records the build tools, compilers and target sysroot
// packages needed by configure, make and the install targets derived from the
// build tree.
func (g *GCCPkg) declareDependencies(ctx build.BuildContext) {
	ctx.InstallBuild(g.Bash)
	ctx.InstallBuild(g.CoreUtils)
	ctx.InstallBuild(g.DiffUtils)
	ctx.InstallBuild(g.FindUtils)
	ctx.InstallBuild(g.UtilLinux)
	ctx.InstallBuild(g.GAwk)
	ctx.InstallBuild(g.Grep)
	ctx.InstallBuild(g.Sed)
	ctx.InstallBuild(g.M4)
	ctx.InstallBuild(g.Make)
	ctx.InstallBuild(g.Tar)

	if g.BuildCC.ToolchainBundle != nil {
		ctx.InstallBuild(g.BuildCC)
	}
	if g.CC.ToolchainBundle != nil {
		ctx.InstallBuild(g.CC)
	}
	if g.TargetCC.ToolchainBundle != nil {
		ctx.InstallBuild(g.TargetCC)
	}

	ctx.InstallSysroot(g.HostGMP)
	ctx.InstallSysroot(g.HostMPFR)
	ctx.InstallSysroot(g.HostMPC)
	for _, dep := range g.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}
	if g.BuildCrossBinUtils != nil {
		ctx.InstallBuild(g.BuildCrossBinUtils)
		ctx.InstallSysroot(g.HostCrossBinUtils)
	} else {
		ctx.InstallBuild(g.HostCrossBinUtils)
	}
}

func (g *GCCPkg) setEnv(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
}

// SetTargetLibC replaces the target C library needed by programs compiled
// with g. bootstrap uses it after building the final libc: the cross compiler
// is initially configured against glibc-initial, and software built with it
// afterwards must depend on the real libc instead.
func (g *GCCPkg) SetTargetLibC(libc build.Pkg) {
	g.TargetLibC = libc
}

// TargetLibGCC returns the target libgcc package built alongside g, or nil
// when g builds no target runtime libraries (gcc-initial).
func (g *GCCPkg) TargetLibGCC() build.Pkg { return g.libGCC }

// TargetLibStdCXX returns the target libstdc++ package built alongside g, or
// nil when C++ or target runtime libraries are disabled.
func (g *GCCPkg) TargetLibStdCXX() build.Pkg { return g.libStdCXX }

// TargetRuntimeLibs returns the target runtime libraries built alongside g.
// They are separate packages from g and are normally consumed through
// [Toolchain.RuntimeDeps]; another toolchain such as Clang can attach them to
// its own RuntimeDeps.
func (g *GCCPkg) TargetRuntimeLibs() []build.Pkg {
	var libs []build.Pkg
	if g.libGCC != nil {
		libs = append(libs, g.libGCC)
	}
	if g.libStdCXX != nil {
		libs = append(libs, g.libStdCXX)
	}
	return libs
}

// LookupToolchain implements [build.ToolchainBundle]. A GCC build serves
// exactly the one target it was configured for.
func (g *GCCPkg) LookupToolchain(triple string) (build.Toolchain, bool) {
	if triple != g.PlatformTriplets.Target {
		return build.Toolchain{}, false
	}
	prefix := g.PlatformTriplets.Target + "-"

	var cppPrefix string
	if g.PlatformTriplets.Host != g.PlatformTriplets.Target {
		// Only cross-toolchains has prefixed cpp executable
		cppPrefix = prefix
	}
	var runtimeDeps []build.Pkg
	if g.TargetLibC != nil {
		runtimeDeps = append(runtimeDeps, g.TargetLibC)
	}
	runtimeDeps = append(runtimeDeps, g.TargetRuntimeLibs()...)
	return build.Toolchain{
		ToolchainBundle: g,
		Triple:          triple,
		CC:              prefix + "gcc",
		CXX:             prefix + "g++",
		CPP:             cppPrefix + "cpp",
		AR:              prefix + "gcc-ar",
		AS:              g.HostCrossBinUtils.ToolPrefix() + "as", // Provided by the binutils build dependency
		RANLIB:          prefix + "gcc-ranlib",
		RuntimeDeps:     runtimeDeps,
	}, true
}

var (
	_ build.Pkg             = (*GCCPkg)(nil)
	_ build.ToolchainBundle = (*GCCPkg)(nil)
)
