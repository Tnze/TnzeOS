package coreutils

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

// https://ftp.gnu.org/gnu/coreutils/coreutils-9.12.tar.xz

// CoreutilsPkg builds GNU coreutils for the target platform.
type CoreutilsPkg struct {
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

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*CoreutilsPkg, error) {
	source, err := sourceManager.Fetch("coreutils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for coreutils: %w", err)
	}

	var pkg CoreutilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for coreutils: %w", err)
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
		return nil, fmt.Errorf("failed to fill dependencies for coreutils: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (c *CoreutilsPkg) Name() string { return "coreutils" }

// Version implements [build.Pkg].
func (c *CoreutilsPkg) Version() string { return c.Source.Version() }

// Category implements [build.Pkg].
func (c *CoreutilsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (c *CoreutilsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(c.Bash)
	ctx.InstallBuild(c.BinUtils)
	ctx.InstallBuild(c.CoreUtils)
	ctx.InstallBuild(c.DiffUtils)
	ctx.InstallBuild(c.FindUtils)
	ctx.InstallBuild(c.UtilLinux)
	ctx.InstallBuild(c.GAwk)
	ctx.InstallBuild(c.Grep)
	ctx.InstallBuild(c.Sed)
	if c.CC.ToolchainBundle != nil {
		ctx.InstallBuild(c.CC)
	}
	ctx.InstallBuild(c.Make)
	ctx.InstallSysroot(c.LibC)
	if c.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(c.LibC)
	}

	src, err := ctx.InputPkg(c.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(c.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(c.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(c.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		c.PlatformTriplets.BuildArg(),
		c.PlatformTriplets.HostArg(),
		"--disable-nls",
		"CC=" + c.CC.CC,
	}

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*CoreutilsPkg)(nil)
