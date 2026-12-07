package utillinux

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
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

	CC   build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	Build, Host string
	OverrideCC  string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*UtilLinuxPkg, error) {
	source, err := sourceManager.Fetch("util-linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for util-linux: %w", err)
	}

	var pkg UtilLinuxPkg
	pkg.Source = source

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
	src, err := ctx.Input(build.OutputPath(p.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	cmds := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--libdir=/usr/lib",
		"--bindir=/usr/bin",
		"--sbindir=/usr/sbin",
		"--with-sysroot=/sysroot",
		"--disable-all-programs",
		"--enable-libuuid",
	}
	if len(p.Build) > 0 {
		cmds = append(cmds, "--build="+p.Build)
	}
	if len(p.Host) > 0 {
		cmds = append(cmds, "--host="+p.Host)
	}
	if len(p.OverrideCC) > 0 {
		cmds = append(cmds, "CC="+p.OverrideCC)
	}

	if err := ctx.Run(cmds...); err != nil {
		return err
	}

	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*UtilLinuxPkg)(nil)
