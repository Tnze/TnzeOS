package zstd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://github.com/facebook/zstd/releases/download/v1.6.0/zstd-1.6.0.tar.gz

// ZstdPkg builds libzstd and the zstd tool. It has no configure script; the
// top-level Makefile supports PREFIX and DESTDIR.
type ZstdPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	CC   build.Toolchain
	Make build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, _ build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ZstdPkg, error) {
	source, err := sourceManager.Fetch("zstd")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for zstd: %w", err)
	}
	source.SetLicenseHint("BSD-3-Clause OR GPL-2.0-only", "zstd README declares dual licensing under LICENSE (BSD-3-Clause) or COPYING (GPLv2)")

	var pkg ZstdPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for zstd: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for zstd: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (z *ZstdPkg) Name() string { return "zstd" }

// Version implements [build.Pkg].
func (z *ZstdPkg) Version() string { return z.Source.Version() }

// Category implements [build.Pkg].
func (z *ZstdPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (z *ZstdPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(z.Bash)
	ctx.InstallBuild(z.CoreUtils)
	ctx.InstallBuild(z.DiffUtils)
	ctx.InstallBuild(z.FindUtils)
	ctx.InstallBuild(z.UtilLinux)
	ctx.InstallBuild(z.GAwk)
	ctx.InstallBuild(z.Grep)
	ctx.InstallBuild(z.Sed)
	if z.CC.ToolchainBundle != nil {
		ctx.InstallBuild(z.CC)
	}
	ctx.InstallBuild(z.Make)
	for _, dep := range z.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}

	src, err := ctx.WritableInputPkg(z.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CC", z.CC.CC)
	ctx.SetEnv("AR", z.CC.AR)
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(z.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(z.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(z.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	if err := ctx.Run("make", "make", "-C", src); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "-C", src, "install", "PREFIX=/usr", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ZstdPkg)(nil)
