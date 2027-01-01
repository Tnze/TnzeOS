package binutils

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

type BinutilsPkg struct {
	Source build.Pkg

	Bash build.Pkg
	// An already-built binutils (the prebuilts', or the cross binutils created
	// before this one) used to build binutils itself. The provider resolves
	// this by first match, so the rebuilt binutils must not be in it.
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	CC      build.Toolchain
	BuildCC build.Toolchain
	Make    build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, _ build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*BinutilsPkg, error) {
	source, err := sourceManager.Fetch("binutils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for binutils: %w", err)
	}
	source.SetLicenseHint("GPL-3.0-or-later AND LGPL-3.0-or-later", "root COPYING3/COPYING3.LIB cover GPLv3+ binutils and LGPLv3+ libraries")

	var pkg BinutilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for binutils: %w", err)
	}
	if err := build.SelectToolchain(&pkg.BuildCC, hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for binutils: %w", err)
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
		build.Assign(&pkg.Make, hostPkgs, "make"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for binutils: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (b *BinutilsPkg) Name() string { return "binutils" }

// Version implements [build.Pkg].
func (b *BinutilsPkg) Version() string { return b.Source.Version() }

// Category implements [build.Pkg].
func (b *BinutilsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (b *BinutilsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(b.Bash)
	ctx.InstallBuild(b.BinUtils)
	ctx.InstallBuild(b.CoreUtils)
	ctx.InstallBuild(b.DiffUtils)
	ctx.InstallBuild(b.FindUtils)
	ctx.InstallBuild(b.UtilLinux)
	ctx.InstallBuild(b.GAwk)
	ctx.InstallBuild(b.Grep)
	ctx.InstallBuild(b.Sed)
	ctx.InstallBuild(b.CC)
	ctx.InstallBuild(b.BuildCC)
	ctx.InstallBuild(b.Make)
	for _, dep := range b.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}

	src, err := ctx.InputPkg(b.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(b.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(b.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(b.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	if s := strings.Join(b.BuildCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS_FOR_BUILD", s)
	}
	if s := strings.Join(b.BuildCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS_FOR_BUILD", s)
	}

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		b.PlatformTriplets.BuildArg(),
		b.PlatformTriplets.HostArg(),
		b.PlatformTriplets.TargetArg(),
		"--disable-multilib",
		"--disable-nls",
		"--disable-werror",
	}
	cmdline = append(cmdline, "CC="+b.CC.CC)
	cmdline = append(cmdline, "CC_FOR_BUILD="+b.BuildCC.CC)
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

// Target implements [build.BinUtilsPkg]
func (b *BinutilsPkg) Target() string {
	return b.PlatformTriplets.Target
}

// ToolPrefix implements [build.BinUtilsPkg]
func (b *BinutilsPkg) ToolPrefix() string {
	if b.PlatformTriplets.Host == b.PlatformTriplets.Target {
		return "" // native tool
	}
	return b.PlatformTriplets.Target + "-"
}

var _ build.Pkg = (*BinutilsPkg)(nil)
