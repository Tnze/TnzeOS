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
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (g *GMPPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(g.Source.Name, g.Source.Version, build.CategoryDefault, g)
}

// Evaluate implements [build.Pkg].
func (g *GMPPkg) Evaluate(ctx build.BuildContext) error {
	src, err := g.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Configuration
	if err := ctx.Run(
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"CFLAGS=-std=c17",
	); err != nil {
		return err
	}

	// Build
	if err := ctx.Run("make"); err != nil {
		return err
	}

	// Install
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*GMPPkg)(nil)
