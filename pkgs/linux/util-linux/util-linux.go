package utillinux

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://mirrors.edge.kernel.org/pub/linux/utils/util-linux/v2.42/util-linux-2.42.4.tar.xz

// UtilLinuxPkg builds libuuid from util-linux.
type UtilLinuxPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*UtilLinuxPkg, error) {
	source, err := sourceManager.Fetch("util-linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for util-linux: %w", err)
	}

	var pkg UtilLinuxPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for util-linux: %w", err)
	}
	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for util-linux: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *UtilLinuxPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("util-linux", p.Source.Descriptor().Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *UtilLinuxPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source), "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmds := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--bindir=/usr/bin",
		"--sbindir=/usr/sbin",
		"--libdir=/usr/lib",
		"--with-sysroot=/sysroot",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"--disable-all-programs",
		"--enable-libuuid",
	}

	cmds = append(cmds, "CC="+p.CC.CC)
	if err := ctx.Run(cmds...); err != nil {
		return err
	}

	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*UtilLinuxPkg)(nil)
