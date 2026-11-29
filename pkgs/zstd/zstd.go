package zstd

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.6.0"

// https://github.com/facebook/zstd/releases/download/v1.6.0/zstd-1.6.0.tar.gz

// ZstdPkg builds libzstd and the zstd tool for the host platform. It has no
// configure script; the top-level Makefile supports PREFIX and DESTDIR.
type ZstdPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	Name string
}

// Descriptor implements [build.Pkg].
func (z *ZstdPkg) Descriptor() *build.PkgDesc {
	name := z.Name
	if name == "" {
		name = "zstd"
	}
	return build.Descriptor(name, z.Source.Version, build.CategoryDefault, z)
}

// Evaluate implements [build.Pkg].
func (z *ZstdPkg) Evaluate(ctx build.BuildContext) error {
	src, err := z.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CC", "gcc")

	// The Makefile writes its object files next to the sources, which are
	// mounted read-only, so build from a writable copy.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	if err := ctx.Run("make", "-C", workSrc); err != nil {
		return err
	}
	return ctx.Run("make", "-C", workSrc, "install", "PREFIX=/usr", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ZstdPkg)(nil)
