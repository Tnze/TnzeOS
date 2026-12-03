package libffi

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.8.2"

// https://github.com/libffi/libffi/releases/download/v3.8.2/libffi-3.8.2.tar.gz

var configureArgs = []string{"--prefix=/usr"}

// LibFFIPkg builds libffi.
type LibFFIPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	Build  string
}

func (p *LibFFIPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *LibFFIPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("libffi", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *LibFFIPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*LibFFIPkg)(nil)
