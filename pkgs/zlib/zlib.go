package zlib

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.4"

// https://www.zlib.net/zlib-1.4.tar.xz

// ZlibPkg builds zlib for the host platform.
//
// zlib does not use autotools: its configure script is hand written and falls
// back to "cc" when CC is unset, while the prebuilt compiler is installed as
// "gcc" only.
type ZlibPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`

	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (z *ZlibPkg) Descriptor() *build.PkgDesc {
	name := z.Name
	if name == "" {
		name = "zlib"
	}
	return build.Descriptor(name, z.Source.Version, build.CategoryDefault, z)
}

// Evaluate implements [build.Pkg].
func (z *ZlibPkg) Evaluate(ctx build.BuildContext) error {
	src, err := z.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CC", "gcc")

	if err := ctx.Run(filepath.Join(src, "configure"), "--prefix=/usr"); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ZlibPkg)(nil)
