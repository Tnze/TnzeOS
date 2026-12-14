package flex

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "2.6.4"

// https://github.com/westes/flex/releases/download/v2.6.4/flex-2.6.4.tar.lz

var configureArgs = []string{"--prefix=/usr"}

// FlexPkg builds flex for the host platform.
type FlexPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *FlexPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("flex", p.Source.Version, build.CategoryDefault, p)
	autoconf.Config(desc.ExtraConfig, configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *FlexPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*FlexPkg)(nil)
