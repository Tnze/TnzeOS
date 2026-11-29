package sed

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "4.10"

// https://ftp.gnu.org/gnu/sed/sed-4.10.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// SedPkg builds GNU sed for the host platform.
type SedPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *SedPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("sed", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *SedPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*SedPkg)(nil)
