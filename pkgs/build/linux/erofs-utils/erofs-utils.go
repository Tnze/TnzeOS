package erofsutils

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://git.kernel.org/pub/scm/linux/kernel/git/xiang/erofs-utils.git/snapshot/erofs-utils-1.9.4.tar.gz

type EroFSUtilsPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	M4   build.Pkg
	Perl build.Pkg

	CC       build.Toolchain
	Make     build.Pkg
	Autoconf build.Pkg
	Automake build.Pkg
	Libtool  build.Pkg
	Pkgconf  build.Pkg

	// Runtime dependencies (targetPkgs): mkfs.erofs links libuuid, liblzma
	// and libzstd. Its libc and libgcc_s come from CC.RuntimeDeps.
	UtilLinux build.Pkg
	XZ        build.Pkg
	Zstd      build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*EroFSUtilsPkg, error) {
	source, err := sourceManager.Fetch("erofs-utils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for erofs-utils: %w", err)
	}
	source.SetLicenseHint("MIT", "COPYING states liberofs is dual GPL-2.0-or-later OR MIT and all other files are MIT, so MIT applies to the whole tree")

	var pkg EroFSUtilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for erofs-utils: %w", err)
	}
	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.M4, hostPkgs, "m4"),
		build.Assign(&pkg.Perl, hostPkgs, "perl"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.Autoconf, hostPkgs, "autoconf"),
		build.Assign(&pkg.Automake, hostPkgs, "automake"),
		build.Assign(&pkg.Libtool, hostPkgs, "libtool"),
		build.Assign(&pkg.Pkgconf, hostPkgs, "pkgconf"),
		build.Assign(&pkg.UtilLinux, targetPkgs, "util-linux"),
		build.Assign(&pkg.XZ, targetPkgs, "xz"),
		build.Assign(&pkg.Zstd, targetPkgs, "zstd"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for erofs-utils: %w", err)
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
	ctx.InstallBuild(e.GAwk)
	ctx.InstallBuild(e.Grep)
	ctx.InstallBuild(e.Sed)
	ctx.InstallBuild(e.M4)
	ctx.InstallBuild(e.Perl)
	ctx.InstallBuild(e.CC)
	ctx.InstallBuild(e.Make)
	ctx.InstallBuild(e.Autoconf)
	ctx.InstallBuild(e.Automake)
	ctx.InstallBuild(e.Libtool)
	ctx.InstallBuild(e.Pkgconf)
	ctx.InstallSysroot(e.UtilLinux)
	ctx.InstallSysroot(e.XZ)
	ctx.InstallSysroot(e.Zstd)
	for _, dep := range e.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}

	src, err := ctx.WritableInputPkg(e.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(e.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(e.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(e.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("PKG_CONFIG_SYSROOT_DIR", "/sysroot")
	ctx.SetEnv("PKG_CONFIG_LIBDIR", "/sysroot/usr/lib/pkgconfig:/sysroot/usr/share/pkgconfig")

	if err := ctx.RunAt("autogen", src, "./autogen.sh"); err != nil {
		return err
	}

	// liblz4 and libfuse are not part of the available build dependencies
	// yet; liblzma comes from xz and libzstd from zstd.
	if err := ctx.RunAt(
		"configure",
		src,
		"./configure",
		"--prefix=/usr",
		"--disable-lz4",
		"--enable-lzma",
		"--disable-fuse",
		"--with-libzstd",
		"CC="+e.CC.CC,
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
