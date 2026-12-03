package gmp

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "6.3.0"

var download = fmt.Sprintf("https://gmplib.org/download/gmp/gmp-%s.tar.xz", Version)

type GMPPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	Build  string
}

func (g *GMPPkg) args() []string {
	return append([]string{"--prefix=/usr", "CFLAGS=-std=c17"}, autoconf.CrossArgs(g.Target, g.Build)...)
}

// Descriptor implements [build.Pkg].
func (g *GMPPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(g.Source.Name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = autoconf.Config(g.args(), nil)
	if g.Target != "" {
		desc.Config += "\x00no-libtool-archives"
	}
	return desc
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
	if err := ctx.Run(append([]string{filepath.Join(src, "configure")}, g.args()...)...); err != nil {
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
	if g.Target != "" {
		return autoconf.RemoveLibtoolArchives(ctx)
	}
	return nil
}

var _ build.Pkg = (*GMPPkg)(nil)
