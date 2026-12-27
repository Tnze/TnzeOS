package btrfsutils

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://mirrors.edge.kernel.org/pub/linux/kernel/people/kdave/btrfs-progs/btrfs-progs-v6.17.tar.xz

// BtrFSUtilsPkg builds btrfs-progs, which provides mkfs.btrfs and the btrfs
// tools.
type BtrFSUtilsPkg struct {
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

	CC      build.Toolchain
	Make    build.Pkg
	Pkgconf build.Pkg

	E2FSProgs build.Pkg
	Zlib      build.Pkg
	Zstd      build.Pkg
	LibC      build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*BtrFSUtilsPkg, error) {
	source, err := sourceManager.Fetch("btrfs-utils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for btrfs-utils: %w", err)
	}

	var pkg BtrFSUtilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for btrfs-utils: %w", err)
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
		build.Assign(&pkg.Pkgconf, hostPkgs, "pkgconf"),
		build.Assign(&pkg.E2FSProgs, hostPkgs, "e2fsprogs"),
		build.Assign(&pkg.Zlib, hostPkgs, "zlib"),
		build.Assign(&pkg.Zstd, hostPkgs, "zstd"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for btrfs-utils: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (b *BtrFSUtilsPkg) Name() string { return "btrfs-utils" }

// Version implements [build.Pkg].
func (b *BtrFSUtilsPkg) Version() string { return b.Source.Version() }

// Category implements [build.Pkg].
func (b *BtrFSUtilsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (b *BtrFSUtilsPkg) Evaluate(ctx build.BuildContext) error {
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
	ctx.InstallBuild(b.Make)
	ctx.InstallBuild(b.Pkgconf)
	ctx.InstallBuild(b.E2FSProgs)
	ctx.InstallBuild(b.Zlib)
	ctx.InstallBuild(b.Zstd)
	ctx.InstallSysroot(b.LibC)

	src, err := ctx.WritableInputPkg(b.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(b.CC.CFLAGS, " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(b.CC.CXXFLAGS, " "))
	ctx.SetEnv("LDFLAGS", strings.Join(b.CC.LDFLAGS, " "))

	cmdline := []string{
		"./configure",
		"--prefix=/usr",
		b.PlatformTriplets.BuildArg(),
		b.PlatformTriplets.HostArg(),
		"--disable-documentation",
		"--disable-python",
		"--disable-lzo",
		"--disable-libudev",
		"CC=" + b.CC.CC,
	}
	if err := ctx.RunAt("configure", src, cmdline...); err != nil {
		return err
	}

	if err := ctx.RunAt("make", src, "make"); err != nil {
		return err
	}
	return ctx.RunAt("make-install", src, "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*BtrFSUtilsPkg)(nil)
