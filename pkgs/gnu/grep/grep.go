package grep

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.12"

// https://ftp.gnu.org/gnu/grep/grep-3.12.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// GrepPkg builds GNU grep for the host platform.
type GrepPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *GrepPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("grep", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *GrepPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*GrepPkg)(nil)
