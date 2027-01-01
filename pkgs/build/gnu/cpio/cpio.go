package cpio

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/build/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://ftp.gnu.org/gnu/cpio/cpio-2.15.tar.bz2

var configureArgs = []string{
	"--prefix=/usr",
	"--disable-nls",
}

// CpioPkg builds GNU cpio for the host platform.
type CpioPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *CpioPkg) Name() string { return "cpio" }

// Version implements [build.Pkg].
func (p *CpioPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *CpioPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *CpioPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	// cpio 2.15 still declares function pointers with empty parameter lists
	// such as `extern int (*xstat) ();`. GCC 16 defaults to C23 where `()`
	// means `(void)`, so build it as C17.
	ctx.SetEnv("CFLAGS", "-std=gnu17")
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*CpioPkg)(nil)
