package f2fstools

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://mirrors.edge.kernel.org/pub/linux/kernel/people/jaegeuk/f2fs-tools/f2fs-tools-1.17.0.tar.gz

// F2FSToolsPkg builds f2fs-tools, which provides mkfs.f2fs, sload.f2fs and
// fsck.f2fs.
type F2FSToolsPkg struct {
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

	M4   build.Pkg
	Perl build.Pkg

	CC       build.Toolchain
	Make     build.Pkg
	Autoconf build.Pkg
	Automake build.Pkg
	Libtool  build.Pkg
	Pkgconf  build.Pkg

	LibC build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*F2FSToolsPkg, error) {
	source, err := sourceManager.Fetch("f2fs-tools")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for f2fs-tools: %w", err)
	}

	var pkg F2FSToolsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for f2fs-tools: %w", err)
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
		build.Assign(&pkg.Perl, hostPkgs, "perl"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.Autoconf, hostPkgs, "autoconf"),
		build.Assign(&pkg.Automake, hostPkgs, "automake"),
		build.Assign(&pkg.Libtool, hostPkgs, "libtool"),
		build.Assign(&pkg.Pkgconf, hostPkgs, "pkgconf"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for f2fs-tools: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (f *F2FSToolsPkg) Name() string { return "f2fs-tools" }

// Version implements [build.Pkg].
func (f *F2FSToolsPkg) Version() string { return f.Source.Version() }

// Category implements [build.Pkg].
func (f *F2FSToolsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (f *F2FSToolsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(f.Bash)
	ctx.InstallBuild(f.BinUtils)
	ctx.InstallBuild(f.CoreUtils)
	ctx.InstallBuild(f.DiffUtils)
	ctx.InstallBuild(f.FindUtils)
	ctx.InstallBuild(f.UtilLinux)
	ctx.InstallBuild(f.GAwk)
	ctx.InstallBuild(f.Grep)
	ctx.InstallBuild(f.Sed)
	ctx.InstallBuild(f.M4)
	ctx.InstallBuild(f.Perl)
	ctx.InstallBuild(f.CC)
	ctx.InstallBuild(f.Make)
	ctx.InstallBuild(f.Autoconf)
	ctx.InstallBuild(f.Automake)
	ctx.InstallBuild(f.Libtool)
	ctx.InstallBuild(f.Pkgconf)
	ctx.InstallSysroot(f.LibC)

	src, err := ctx.WritableInputPkg(f.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(f.CC.CFLAGS, " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(f.CC.CXXFLAGS, " "))
	ctx.SetEnv("LDFLAGS", strings.Join(f.CC.LDFLAGS, " "))

	if err := ctx.RunAt("autogen", src, "./autogen.sh"); err != nil {
		return err
	}

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		f.PlatformTriplets.BuildArg(),
		f.PlatformTriplets.HostArg(),
		"--without-selinux",
		"--without-blkid",
		"--without-lzo2",
		"--without-lz4",
		"CC=" + f.CC.CC,
	}
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*F2FSToolsPkg)(nil)
