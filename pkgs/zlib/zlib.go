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
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	// Name overrides the package name used in the output path.
	Name string

	// Target is the GNU triplet to build for. Empty means native.
	Target string
	// Build is the GNU triplet of the build machine for a Canadian cross.
	Build string
}

// Descriptor implements [build.Pkg].
func (z *ZlibPkg) Descriptor() *build.PkgDesc {
	name := z.Name
	if name == "" {
		name = "zlib"
	}
	desc := build.Descriptor(name, z.Source.Version, build.CategoryDefault, z)
	desc.Config = z.Target + " " + z.Build
	return desc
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
	if z.Target != "" {
		// zlib's configure has no --host; it reads the tool names from the
		// environment.
		ctx.SetEnv("CC", z.Target+"-gcc")
		ctx.SetEnv("AR", z.Target+"-ar")
		ctx.SetEnv("RANLIB", z.Target+"-ranlib")
	}

	if err := ctx.Run(filepath.Join(src, "configure"), "--prefix=/usr"); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ZlibPkg)(nil)
