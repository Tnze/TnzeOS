package dosfstools

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/build/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://github.com/dosfstools/dosfstools/releases/download/v4.2/dosfstools-4.2.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--enable-compat-symlinks",
}

// DosFSToolsPkg builds dosfstools, which provides mkfs.fat and fsck.fat.
type DosFSToolsPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *DosFSToolsPkg) Name() string { return "dosfstools" }

// Version implements [build.Pkg].
func (p *DosFSToolsPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *DosFSToolsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *DosFSToolsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*DosFSToolsPkg)(nil)
