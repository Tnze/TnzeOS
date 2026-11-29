package make

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "4.4.1"

// https://ftp.gnu.org/gnu/make/make-4.4.1.tar.lz

var configureArgs = []string{"--prefix=/usr"}

// MakePkg builds GNU make for the host platform.
type MakePkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *MakePkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("make", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *MakePkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*MakePkg)(nil)
