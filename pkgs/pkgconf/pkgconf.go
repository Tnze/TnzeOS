package pkgconf

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://github.com/pkgconf/pkgconf/releases/download/pkgconf-3.0.11/pkgconf-3.0.11.tar.gz

// PkgconfPkg builds pkgconf. It provides the pkg-config program and pkg.m4.
type PkgconfPkg struct {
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

	CC   build.Toolchain
	Make build.Pkg

	LibC build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

// PkgConfPkg is an alias for [PkgconfPkg].
type PkgConfPkg = PkgconfPkg

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*PkgconfPkg, error) {
	source, err := sourceManager.Fetch("pkgconf")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for pkgconf: %w", err)
	}

	var pkg PkgconfPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	// pkgconf runs on the build machine, so use the build toolchain.
	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for pkgconf: %w", err)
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
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for pkgconf: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *PkgconfPkg) Name() string { return "pkgconf" }

// Version implements [build.Pkg].
func (p *PkgconfPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *PkgconfPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *PkgconfPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.BinUtils)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	ctx.InstallBuild(p.Make)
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
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"--disable-nls",
		"CC=" + p.CC.CC,
	}
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	if err := ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	// PKG_PROG_PKG_CONFIG searches for "pkg-config"; pkgconf's autotools
	// install only provides the pkgconf name.
	return ctx.Run("symlink", "ln", "-sfn", "pkgconf", filepath.Join(ctx.Output(), "usr", "bin", "pkg-config"))
}

var _ build.Pkg = (*PkgconfPkg)(nil)
