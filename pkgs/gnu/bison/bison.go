package bison

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.8"

// https://ftp.gnu.org/gnu/bison/bison-3.8.tar.lz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// BisonPkg builds GNU bison.
type BisonPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	// Build is the GNU triplet of the build machine. Set it for a Canadian
	// cross build.
	Build string
}

func (p *BisonPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *BisonPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("bison", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *BisonPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*BisonPkg)(nil)
