package flex

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://github.com/westes/flex/releases/download/v2.6.4/flex-2.6.4.tar.lz

var configureArgs = []string{"--prefix=/usr"}

// FlexPkg builds flex for the host platform.
type FlexPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Name implements [build.Pkg].
func (p *FlexPkg) Name() string { return "flex" }

// Version implements [build.Pkg].
func (p *FlexPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *FlexPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *FlexPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*FlexPkg)(nil)
