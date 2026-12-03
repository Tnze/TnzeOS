package gawk

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "5.4.1"

// https://ftp.gnu.org/gnu/gawk/gawk-5.4.1.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// GawkPkg builds GNU awk.
type GawkPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	// Build is the GNU triplet of the build machine. Set it for a Canadian
	// cross build.
	Build string
}

func (p *GawkPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *GawkPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("gawk", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *GawkPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*GawkPkg)(nil)
