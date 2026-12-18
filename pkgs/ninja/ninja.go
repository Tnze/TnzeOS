package ninja

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://github.com/ninja-build/ninja/releases/download/v1.13.2/ninja-1.13.2.tar.gz

// NinjaPkg builds Ninja.
//
// Ninja has no bootstrap script in this version, so it is configured with
// CMake using the "Unix Makefiles" generator: the Ninja generator itself is
// only produced by the build we are about to run, so it cannot be used yet.
// The build is out-of-source into a "build" subdir; the executor runs every
// command with the working directory fixed at the work dir, and the sources
// are mounted read-only, so they are configured directly in place.
//
// This is a native build tool: it is compiled with the host toolchain and
// runs on the build machine.
type NinjaPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC    build.Toolchain `dep-type:"build"`
	Make  build.Pkg       `dep-type:"build" dep-name:"make"`
	CMake build.Pkg       `dep-type:"build" dep-name:"cmake"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets

	ExtraCMakeArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*NinjaPkg, error) {
	source, err := sourceManager.Fetch("ninja")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for ninja: %w", err)
	}

	var pkg NinjaPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for ninja: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for ninja: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *NinjaPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("ninja", p.Source.Descriptor().Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *NinjaPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Layer the toolchain's own flags with the sandbox sysroot, which is
	// provided even for a native build so ninja links against the in-tree C
	// library rather than the build machine's. Do NOT set $AR: the prebuilt
	// toolchain exposes no "<triple>-ar", so let CMake probe a working ar from
	// PATH.
	const sysroot = "--sysroot=/sysroot"
	ctx.SetEnv("CC", p.CC.CC)
	ctx.SetEnv("CXX", p.CC.CXX)
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{sysroot}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{sysroot}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{sysroot}), " "))

	// Ninja has no bootstrap script, so configure it with CMake using the
	// Makefiles generator (the ninja generator is not built yet).
	configure := []string{
		"cmake",
		"-S", src,
		"-B", "build",
		"-G", "Unix Makefiles",
		"-DCMAKE_BUILD_TYPE=Release",
		"-DCMAKE_INSTALL_PREFIX=/usr",
		"-DCMAKE_C_COMPILER=" + p.CC.CC,
		"-DCMAKE_CXX_COMPILER=" + p.CC.CXX,
		"-DBUILD_TESTING=OFF",
	}
	configure = append(configure, p.ExtraCMakeArgs...)

	if err := ctx.Run(configure...); err != nil {
		return err
	}
	if err := ctx.Run("cmake", "--build", "build"); err != nil {
		return err
	}

	ctx.SetEnv("DESTDIR", ctx.Output())
	return ctx.Run("cmake", "--install", "build")
}

var _ build.Pkg = (*NinjaPkg)(nil)
