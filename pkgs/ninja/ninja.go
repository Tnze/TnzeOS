package ninja

import (
	"errors"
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
	Source build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	Grep build.Pkg
	Sed  build.Pkg

	CC    build.Toolchain
	Make  build.Pkg
	CMake build.Pkg

	LibC build.Pkg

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

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for ninja: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.CMake, hostPkgs, "cmake"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for ninja: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *NinjaPkg) Name() string { return "ninja" }

// Version implements [build.Pkg].
func (p *NinjaPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *NinjaPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *NinjaPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	ctx.InstallBuild(p.Make)
	ctx.InstallBuild(p.CMake)
	ctx.InstallSysroot(p.LibC)
	if p.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(p.LibC)
	}

	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Layer the toolchain's own flags with the sandbox sysroot, which is
	// provided even for a native build so ninja links against the in-tree C
	// library rather than the build machine's. Do NOT set $AR: let CMake
	// discover ar from PATH, which avoids depending on the toolchain's
	// tool-name prefix.
	const sysroot = "--sysroot=/sysroot"
	ctx.SetEnv("CC", p.CC.CC)
	ctx.SetEnv("CXX", p.CC.CXX)
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{sysroot}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{sysroot}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{sysroot}), " "))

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

	if err := ctx.Run("cmake-configure", configure...); err != nil {
		return err
	}
	if err := ctx.Run("cmake-build", "cmake", "--build", "build"); err != nil {
		return err
	}

	ctx.SetEnv("DESTDIR", ctx.Output())
	return ctx.Run("cmake-install", "cmake", "--install", "build")
}

var _ build.Pkg = (*NinjaPkg)(nil)
