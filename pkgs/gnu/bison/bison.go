package bison

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "3.8"

// https://ftp.gnu.org/gnu/bison/bison-3.8.tar.lz

var configureArgs = []string{"--prefix=/usr", "--with-sysroot=/sysroot", "--disable-nls"}

// BisonPkg builds GNU bison.
type BisonPkg struct {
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

	M4 build.Pkg `dep-type:"build" dep-name:"m4"`

	CC   build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg   `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*BisonPkg, error) {
	source, err := sourceManager.Fetch("bison")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for bison: %w", err)
	}

	var pkg BisonPkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for bison: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *BisonPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("bison", p.Source.Descriptor().Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *BisonPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
	args = append(args, "CC="+p.CC.CC())
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*BisonPkg)(nil)
