package e2fsprogs

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://mirrors.edge.kernel.org/pub/linux/kernel/people/tytso/e2fsprogs/v1.47.4/e2fsprogs-1.47.4.tar.gz

// E2FSProgsPkg builds e2fsprogs, which provides mkfs.ext4, e2fsck and tune2fs.
type E2FSProgsPkg struct {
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

	LibC build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*E2FSProgsPkg, error) {
	source, err := sourceManager.Fetch("e2fsprogs")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for e2fsprogs: %w", err)
	}

	var pkg E2FSProgsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for e2fsprogs: %w", err)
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
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for e2fsprogs: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (e *E2FSProgsPkg) Name() string { return "e2fsprogs" }

// Version implements [build.Pkg].
func (e *E2FSProgsPkg) Version() string { return e.Source.Version() }

// Category implements [build.Pkg].
func (e *E2FSProgsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (e *E2FSProgsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(e.Bash)
	ctx.InstallBuild(e.BinUtils)
	ctx.InstallBuild(e.CoreUtils)
	ctx.InstallBuild(e.DiffUtils)
	ctx.InstallBuild(e.FindUtils)
	ctx.InstallBuild(e.UtilLinux)
	ctx.InstallBuild(e.GAwk)
	ctx.InstallBuild(e.Grep)
	ctx.InstallBuild(e.Sed)
	ctx.InstallBuild(e.CC)
	ctx.InstallBuild(e.Make)
	ctx.InstallBuild(e.Pkgconf)
	ctx.InstallSysroot(e.LibC)

	src, err := ctx.WritableInputPkg(e.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(e.CC.CFLAGS, " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(e.CC.CXXFLAGS, " "))
	ctx.SetEnv("LDFLAGS", strings.Join(e.CC.LDFLAGS, " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		e.PlatformTriplets.BuildArg(),
		e.PlatformTriplets.HostArg(),
		"--disable-nls",
		"--disable-uuidd",
		"--disable-fuse2fs",
		"--disable-defrag",
		"--without-libarchive",
		"CC=" + e.CC.CC,
	}
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*E2FSProgsPkg)(nil)
