package binutils

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

type BinutilsPkg struct {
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

	CC     build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	HostCC build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	Make   build.Pkg `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*BinutilsPkg, error) {
	source, err := sourceManager.Fetch("binutils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for binutils: %w", err)
	}

	var pkg BinutilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for binutils: %w", err)
	}

	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (b *BinutilsPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("binutils", b.Source.Descriptor().Version, build.CategoryDefault, b)
	return desc
}

// Evaluate implements [build.Pkg].
func (b *BinutilsPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(b.Source))
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		b.PlatformTriplets.BuildArg(),
		b.PlatformTriplets.HostArg(),
		b.PlatformTriplets.TargetArg(),
		"--disable-multilib",
		"--disable-nls",
		"--disable-werror",
	}
	if cc, ok := b.CC.(build.CCPkg); ok {
		cmdline = append(cmdline, "CC="+cc.CC())
	}
	if cc, ok := b.HostCC.(build.CCPkg); ok {
		cmdline = append(cmdline, "CC_FOR_BUILD="+cc.CC())
	}
	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

// Target implements [build.BinUtilsPkg]
func (b *BinutilsPkg) Target() string {
	return b.PlatformTriplets.Target
}

var _ build.Pkg = (*BinutilsPkg)(nil)
