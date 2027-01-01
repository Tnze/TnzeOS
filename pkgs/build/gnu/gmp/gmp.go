package gmp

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

// GMPPkg builds GNU MP.
type GMPPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	M4 build.Pkg

	CC     build.Toolchain
	HostCC build.Toolchain
	Make   build.Pkg

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, _ build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GMPPkg, error) {
	source, err := sourceManager.Fetch("gmp")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gmp: %w", err)
	}
	source.SetLicenseHint("GPL-2.0-or-later OR LGPL-3.0-or-later", "GMP is dual licensed under GPLv2+ and LGPLv3+; the root contains multiple versioned license files")

	var pkg GMPPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for gmp: %w", err)
	}
	if err := build.SelectToolchain(&pkg.HostCC, hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for gmp: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.M4, hostPkgs, "m4"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gmp: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (g *GMPPkg) Name() string { return "gmp" }

// Version implements [build.Pkg].
func (g *GMPPkg) Version() string { return g.Source.Version() }

// Category implements [build.Pkg].
func (g *GMPPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (g *GMPPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(g.Bash)
	ctx.InstallBuild(g.BinUtils)
	ctx.InstallBuild(g.CoreUtils)
	ctx.InstallBuild(g.DiffUtils)
	ctx.InstallBuild(g.FindUtils)
	ctx.InstallBuild(g.UtilLinux)
	ctx.InstallBuild(g.GAwk)
	ctx.InstallBuild(g.Grep)
	ctx.InstallBuild(g.Sed)
	ctx.InstallBuild(g.M4)
	if g.CC.ToolchainBundle != nil {
		ctx.InstallBuild(g.CC)
	}
	if g.HostCC.ToolchainBundle != nil {
		ctx.InstallBuild(g.HostCC)
	}
	ctx.InstallBuild(g.Make)
	for _, dep := range g.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}

	src, err := ctx.InputPkg(g.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(g.CC.CFLAGS, []string{"--sysroot=/sysroot", "-std=c17"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(g.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(g.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	if s := strings.Join(g.HostCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS_FOR_BUILD", s)
	}
	if s := strings.Join(g.HostCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS_FOR_BUILD", s)
	}

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		g.PlatformTriplets.BuildArg(),
		g.PlatformTriplets.HostArg(),
	}
	args = append(args, g.ExtraConfigureArgs...)
	args = append(args, "CC="+g.CC.CC)
	args = append(args, "CC_FOR_BUILD="+g.HostCC.CC)
	if err := ctx.Run("configure", args...); err != nil {
		return err
	}

	if err := ctx.Run("make", "make"); err != nil {
		return err
	}

	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*GMPPkg)(nil)
