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
	Name   string
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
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

	// BuildCC is the toolchain that runs on the build machine and produces
	// the host binaries.
	BuildCC build.Toolchain `dep-type:"build"`

	// Host sysroot members: the libraries the compiler itself links against.
	HostGMP  build.Pkg `dep-type:"sysroot" dep-name:"gmp"`
	HostMPFR build.Pkg `dep-type:"sysroot" dep-name:"mpfr"`
	HostMPC  build.Pkg `dep-type:"sysroot" dep-name:"mpc"`

	// Runtime deps are mounted at / when another package uses this compiler as
	// a build dependency, so the compiler and its shared libraries can run.
	HostLibC      build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	RuntimeGMP    build.Pkg `dep-type:"runtime" dep-name:"gmp"`
	RuntimeMPFR   build.Pkg `dep-type:"runtime" dep-name:"mpfr"`
	RuntimeMPC    build.Pkg `dep-type:"runtime" dep-name:"mpc"`
	CrossBinUtils build.Pkg `dep-type:"build,runtime" dep-name:"binutils"`

	// HostSysroot merges the host sysroot members into a single input
	// directory exposed with [build.BuildContext.Input].
	HostSysroot build.Pkg `dep-type:"input"`

	PlatformTriplets   gnu.PlatformTriplets
	Languages          string
	ExtraConfigureArgs []string
}

func FromSource(buildPkgs, hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GCCPkg, error) {
	source, err := sourceManager.Fetch("gcc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gcc: %w", err)
	}

	var pkg GCCPkg
	pkg.Name = "gcc"
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	pkg.Languages = defaultLanguages

	if pkg.BuildCC, err = build.SelectToolchain(buildPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for gcc: %w", err)
	}

	// Set a placeholder so FillDeps skips the manually filled input dependency.
	var sysrootPkgs sysrootPkg
	sysrootPkgs.Name = "gcc-host-sysroot"
	pkg.HostSysroot = &sysrootPkgs

	if err := build.FillDeps(buildPkgs, hostPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc: %w", err)
	}

	// The host sysroot reuses the target packages because the compiler runs on
	// the host machine, which is the target machine here.
	if err := build.FillDeps(buildPkgs, targetPkgs, &sysrootPkgs.Inputs); err != nil {
		return nil, fmt.Errorf("failed to fill sysroot: %w", err)
	}
	if err := build.FillDeps(buildPkgs, hostPkgs, &sysrootPkgs); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc host sysroot: %w", err)
	}

	return &pkg, nil
}

// Descriptor implements [build.Pkg].
//
// Name, PlatformTriplets, Languages and ExtraConfigureArgs are untagged
// fields, so [build.Descriptor] hashes them into the package identity
// automatically.
func (g *GCCPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(g.Name, g.Source.Descriptor().Version, build.CategoryDefault, g)
}

// Evaluate implements [build.Pkg].
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(g.Source))
	if err != nil {
		return err
	}

	hostSysroot, err := ctx.Input(build.OutputPath(g.HostSysroot))
	if err != nil {
		return err
	}
	hostSysroot = filepath.Join(ctx.WorkDir(), hostSysroot)

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// BuildCC compiles GCC itself for the build machine. Its sysroot is handled
	// explicitly below via --with-build-sysroot, so export only BuildCC's own
	// targeting flags here (empty for a native GCC).
	if s := strings.Join(g.BuildCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS", s)
	}
	if s := strings.Join(g.BuildCC.CXXFLAGS, " "); s != "" {
		ctx.SetEnv("CXXFLAGS", s)
	}
	if s := strings.Join(g.BuildCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS", s)
	}

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-build-sysroot=" + hostSysroot,
		"--with-gmp=/sysroot/usr",
		"--with-mpfr=/sysroot/usr",
		"--with-mpc=/sysroot/usr",
		g.PlatformTriplets.BuildArg(),
		g.PlatformTriplets.HostArg(),
		g.PlatformTriplets.TargetArg(),
		"--enable-languages=" + g.Languages,
		// "--disable-bootstrap",
		"--disable-multilib",
		"--disable-nls",
		"--disable-libsanitizer",
	}
	args = append(args, g.ExtraConfigureArgs...)
	args = append(args, "CC="+g.BuildCC.CC)

	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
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
		AR:              prefix + "ar",
	}, true
}

var (
	_ build.Pkg             = (*GCCPkg)(nil)
	_ build.ToolchainBundle = (*GCCPkg)(nil)
)
