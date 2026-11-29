package m4

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.4.21"

// https://ftp.gnu.org/gnu/m4/m4-1.4.21.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// M4Pkg builds GNU m4 for the host platform.
type M4Pkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *M4Pkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("m4", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *M4Pkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*M4Pkg)(nil)
