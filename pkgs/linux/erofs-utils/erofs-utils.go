package erofsutils

import (
	"errors"
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://git.kernel.org/pub/scm/linux/kernel/git/xiang/erofs-utils.git/snapshot/erofs-utils-1.9.4.tar.gz

type EroFSUtilsPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	CC       build.Toolchain
	Make     build.Pkg
	Autoconf build.Pkg
	Automake build.Pkg
	Libtool  build.Pkg
	Pkgconf  build.Pkg

	XZ   build.Pkg
	Zstd build.Pkg
	LibC build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*EroFSUtilsPkg, error) {
	source, err := sourceManager.Fetch("erofs-utils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for erofs-utils: %w", err)
	}

	var pkg EroFSUtilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for util-linux: %w", err)
	}
	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.Autoconf, hostPkgs, "autoconf"),
		build.Assign(&pkg.Automake, hostPkgs, "automake"),
		build.Assign(&pkg.Libtool, hostPkgs, "libtool"),
		build.Assign(&pkg.Pkgconf, hostPkgs, "pkgconf"),
		build.Assign(&pkg.XZ, hostPkgs, "xz"),
		build.Assign(&pkg.Zstd, hostPkgs, "zstd"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for util-linux: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (e *EroFSUtilsPkg) Name() string { return "erofs-utils" }

// Version implements [build.Pkg].
func (e *EroFSUtilsPkg) Version() string { return e.Source.Version() }

// Category implements [build.Pkg].
func (e *EroFSUtilsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (e *EroFSUtilsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(e.Bash)
	ctx.InstallBuild(e.BinUtils)
	ctx.InstallBuild(e.CoreUtils)
	ctx.InstallBuild(e.DiffUtils)
	ctx.InstallBuild(e.FindUtils)
	ctx.InstallBuild(e.UtilLinux)
	ctx.InstallBuild(e.CC)
	ctx.InstallBuild(e.Make)
	ctx.InstallBuild(e.Autoconf)
	ctx.InstallBuild(e.Automake)
	ctx.InstallBuild(e.Libtool)
	ctx.InstallBuild(e.Pkgconf)
	ctx.InstallBuild(e.XZ)
	ctx.InstallBuild(e.Zstd)
	ctx.InstallSysroot(e.LibC)

	src, err := ctx.WritableInputPkg(e.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if err := ctx.RunAt("autogen", src, "./autogen.sh"); err != nil {
		return err
	}

	// liblz4 and libfuse are not part of the available build dependencies
	// yet; liblzma comes from xz and libzstd from zstd.
	if err := ctx.RunAt(
		"configure",
		src,
		"./configure",
		"--disable-lz4",
		"--enable-lzma",
		"--disable-fuse",
		"--with-libzstd",
	); err != nil {
		return err
	}

	if err := ctx.RunAt("make", src, "make"); err != nil {
		return err
	}

	if err := ctx.RunAt("make", src, "make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	return nil
}

var _ build.Pkg = (*EroFSUtilsPkg)(nil)
