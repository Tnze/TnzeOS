package gdbm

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

// https://ftp.gnu.org/gnu/gdbm/gdbm-1.26.tar.gz

// GDBMPkg builds GNU dbm.
type GDBMPkg struct {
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

	CC   build.Toolchain
	Make build.Pkg

	LibC     build.Pkg
	Readline build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GDBMPkg, error) {
	source, err := sourceManager.Fetch("gdbm")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gdbm: %w", err)
	}

	var pkg GDBMPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for gdbm: %w", err)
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
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
		build.Assign(&pkg.Readline, targetPkgs, "readline"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gdbm: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *GDBMPkg) Name() string { return "gdbm" }

// Version implements [build.Pkg].
func (p *GDBMPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *GDBMPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *GDBMPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.BinUtils)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	ctx.InstallBuild(p.M4)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	ctx.InstallBuild(p.Make)
	ctx.InstallSysroot(p.LibC)
	ctx.InstallSysroot(p.Readline)
	if p.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(p.LibC)
		ctx.InstallBuild(p.Readline)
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
		"--enable-libgdbm-compat",
		"CC=" + p.CC.CC,
	}
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*GDBMPkg)(nil)
