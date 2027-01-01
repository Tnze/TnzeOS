package mtools

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/build/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://ftp.gnu.org/gnu/mtools/mtools-4.0.50.tar.bz2

var configureArgs = []string{
	"--prefix=/usr",
	"--disable-nls",
}

// MToolsPkg builds mtools, which provides mformat, mcopy and mmd for
// manipulating FAT filesystem images without mounting them.
type MToolsPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *MToolsPkg) Name() string { return "mtools" }

// Version implements [build.Pkg].
func (p *MToolsPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *MToolsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *MToolsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*MToolsPkg)(nil)
