package gmp

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "6.3.0"

var download = fmt.Sprintf("https://gmplib.org/download/gmp/gmp-%s.tar.xz", Version)

type GMPPkg struct {
	Source *source.SourcePkg `dep-type:"source"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`

	CC   build.Pkg `dep-type:"build"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`
	LibC build.Pkg `dep-type:"runtime"`
}

// Descriptor implements [build.Pkg].
func (g *GMPPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(g.Source.Name, g.Source.Version, build.CategoryDefault, g)
}

// Evaluate implements [build.Pkg].
func (g *GMPPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Configuration
	if err := ctx.Run(
		filepath.Join(ctx.Source(), "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		"CFLAGS=-std=c17",
	); err != nil {
		return err
	}

	// Build
	if err := ctx.Run("make"); err != nil {
		return err
	}

	// Install
	if err := ctx.Run("make", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*GMPPkg)(nil)
