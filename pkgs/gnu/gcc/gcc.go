package gcc

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

const (
	// languages are the front ends enabled in the compiler. C++ is required by
	// build systems such as binutils' gprofng.
	defaultLanguages = "c,c++"
)

// https://gcc.gnu.org/pub/gcc/releases/gcc-16.2.0/gcc-16.2.0.tar.xz

// GCCPkg builds a compiler using the same Canadian-cross layout for every
// target, including a native one. Three directory trees are involved:
//
//   - the build tools, mounted at / from the package's build dependencies;
//   - the target sysroot, mounted at /sysroot from LibC and LinuxHeaders;
//   - the host sysroot, merged by [sysrootPkg] and exposed with ctx.Input.
//
// The host sysroot is what the compiler binary itself links against. Keeping it
// separate from the target sysroot makes the recipe identical when the host and
// target triplets actually differ.
type GCCPkg struct {
	PkgName string
	Source  build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	M4   build.Pkg `dep-type:"build" dep-name:"m4"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`
	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`

	BuildCC  build.Toolchain `dep-type:"build"`
	CC       build.Toolchain `dep-type:"build"`
	TargetCC build.Toolchain `dep-type:"build,optional"` // for target libs

	// Host sysroot members: the libraries the compiler itself links against.
	HostGMP  build.Pkg `dep-type:"sysroot" dep-name:"gmp"`
	HostMPFR build.Pkg `dep-type:"sysroot" dep-name:"mpfr"`
	HostMPC  build.Pkg `dep-type:"sysroot" dep-name:"mpc"`

	// Runtime deps are mounted at /sysroot. When another package declares this
	// compiler as a build dependency, its runtime closure is merged into that
	// package's build container root, so the compiler and its shared libraries
	// can run.
	HostLibC        build.Pkg         `dep-type:"runtime" dep-name:"glibc|musl"`
	RuntimeGMP      build.Pkg         `dep-type:"runtime" dep-name:"gmp"`
	RuntimeMPFR     build.Pkg         `dep-type:"runtime" dep-name:"mpfr"`
	RuntimeMPC      build.Pkg         `dep-type:"runtime" dep-name:"mpc"`
	RuntimeBinUtils build.BinUtilsPkg `dep-type:"runtime" dep-name:"binutils"`

	// HostSysroot merges the host sysroot members into a single input
	// directory exposed with [build.BuildContext.Input].
	HostSysroot build.Pkg `dep-type:"input"`

	PlatformTriplets   gnu.PlatformTriplets
	Languages          string
	ExtraConfigureArgs []string
}

func FromSource(
	buildPkgs, hostPkgs, targetPkgs build.PkgProvider,
	sourceManager *source.SourceManager,
	triplets gnu.PlatformTriplets,
	binutils build.BinUtilsPkg,
) (*GCCPkg, error) {
	source, err := sourceManager.Fetch("gcc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gcc: %w", err)
	}

	var pkg GCCPkg
	pkg.PkgName = "gcc"
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	pkg.Languages = defaultLanguages

	if pkg.BuildCC, err = build.SelectToolchain(buildPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for gcc: %w", err)
	}
	if pkg.CC, err = build.SelectToolchain(buildPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select host toolchain for gcc: %w", err)
	}
	if triplets.Build != triplets.Host {
		if pkg.TargetCC, err = build.SelectToolchain(buildPkgs, triplets.Target); err != nil {
			return nil, fmt.Errorf("failed to select target toolchain for gcc: %w", err)
		}
	}
	pkg.RuntimeBinUtils = binutils

	// Set a placeholder so FillDeps skips the manually filled input dependency.
	var sysrootPkgs sysrootPkg
	sysrootPkgs.PkgName = "gcc-host-sysroot"
	pkg.HostSysroot = &sysrootPkgs

	if err := build.FillDeps(buildPkgs, hostPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc: %w", err)
	}

	// The host sysroot reuses the target packages: in the Canadian-cross layout
	// this GCC is configured with --target equal to the build triplet, so the
	// target packages are the libraries the compiler links against.
	if err := build.FillDeps(buildPkgs, targetPkgs, &sysrootPkgs.Inputs); err != nil {
		return nil, fmt.Errorf("failed to fill sysroot: %w", err)
	}
	if err := build.FillDeps(buildPkgs, hostPkgs, &sysrootPkgs); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc host sysroot: %w", err)
	}

	return &pkg, nil
}

// FromSourceInitial crate initial gcc for building temporary libc headers.
// This allow breaking cycle rely chain for glibc and gcc.
func FromSourceInitial(
	buildPkgs, hostPkgs, targetPkgs build.PkgProvider,
	sourceManager *source.SourceManager,
	triplets gnu.PlatformTriplets,
	binutils build.BinUtilsPkg,
) (*GCCPkg, error) {
	source, err := sourceManager.Fetch("gcc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gcc: %w", err)
	}

	var pkg GCCPkg
	pkg.PkgName = "gcc-initial"
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	pkg.Languages = "c"

	if pkg.BuildCC, err = build.SelectToolchain(buildPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for gcc: %w", err)
	}
	if pkg.CC, err = build.SelectToolchain(buildPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select host toolchain for gcc: %w", err)
	}
	pkg.RuntimeBinUtils = binutils

	// Set a placeholder so FillDeps skips the manually filled input dependency.
	var sysrootPkgs sysrootPkg
	sysrootPkgs.PkgName = "gcc-host-sysroot"
	pkg.HostSysroot = &sysrootPkgs

	if err := build.FillDeps(buildPkgs, hostPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc: %w", err)
	}

	// The host sysroot reuses the target packages: in the Canadian-cross layout
	// this GCC is configured with --target equal to the build triplet, so the
	// target packages are the libraries the compiler links against.
	if err := build.FillDeps(buildPkgs, targetPkgs, &sysrootPkgs.Inputs); err != nil {
		return nil, fmt.Errorf("failed to fill sysroot: %w", err)
	}
	if err := build.FillDeps(buildPkgs, hostPkgs, &sysrootPkgs); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc host sysroot: %w", err)
	}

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

// Evaluate implements [build.Pkg].
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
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

	ctx.InstallSysroot(g.HostLibC)
	ctx.InstallSysroot(g.RuntimeGMP)
	ctx.InstallSysroot(g.RuntimeMPFR)
	ctx.InstallSysroot(g.RuntimeMPC)
	ctx.InstallSysroot(g.RuntimeBinUtils)
	if g.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(g.HostLibC)
		ctx.InstallBuild(g.RuntimeGMP)
		ctx.InstallBuild(g.RuntimeMPFR)
		ctx.InstallBuild(g.RuntimeMPC)
		ctx.InstallBuild(g.RuntimeBinUtils)
	}

	src, err := ctx.InputPkg(g.Source, "source")
	if err != nil {
		return err
	}

	hostSysroot, err := ctx.InputPkg(g.HostSysroot, "host-sysroot")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if err := ctx.Run("configure", filepath.Join(src, "configure"), "--help"); err != nil {
		return err
	}

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		"--with-build-sysroot=" + hostSysroot,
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
		"AR_FOR_BUILD="+g.BuildCC.AR,
		"AS_FOR_BUILD="+g.BuildCC.AS,
		"CC="+g.CC.CC,
		"CXX="+g.CC.CXX,
		"AR="+g.CC.AR,
		"AS="+g.CC.AS,
	)

	if g.TargetCC.ToolchainBundle != nil {
		args = append(args,
			"CC_FOR_TARGET="+g.TargetCC.CC,
			"CXX_FOR_TARGET="+g.TargetCC.CXX,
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

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

// LookupToolchain implements [build.ToolchainBundle]. A GCC build serves
// exactly the one target it was configured for.
func (g *GCCPkg) LookupToolchain(triple string) (build.Toolchain, bool) {
	if triple != g.PlatformTriplets.Target {
		return build.Toolchain{}, false
	}
	prefix := g.PlatformTriplets.Target + "-"
	return build.Toolchain{
		ToolchainBundle: g,
		Triple:          triple,
		CC:              prefix + "gcc",
		CXX:             prefix + "g++",
		AR:              prefix + "gcc-ar",
		AS:              g.RuntimeBinUtils.ToolPrefix() + "as", // Provided by runtime dependency: binutils
	}, true
}

var (
	_ build.Pkg             = (*GCCPkg)(nil)
	_ build.ToolchainBundle = (*GCCPkg)(nil)
)
