package zstd

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "1.6.0"

// https://github.com/facebook/zstd/releases/download/v1.6.0/zstd-1.6.0.tar.gz

// ZstdPkg builds libzstd and the zstd tool. It has no configure script; the
// top-level Makefile supports PREFIX and DESTDIR.
type ZstdPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC       build.CCPkg       `dep-type:"build" dep-name:"gcc|clang"`
	BinUtils build.BinUtilsPkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg         `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*ZstdPkg, error) {
	source, err := sourceManager.Fetch("zstd")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for zstd: %w", err)
	}

	var pkg ZstdPkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for zstd: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (z *ZstdPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("zstd", z.Source.Descriptor().Version, build.CategoryDefault, z)
}

// Evaluate implements [build.Pkg].
func (z *ZstdPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(z.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CC", z.CC.CC())
	ctx.SetEnv("AR", z.BinUtils.ToolPrefix()+"ar")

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
