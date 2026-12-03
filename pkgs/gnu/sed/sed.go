package sed

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "4.10"

// https://ftp.gnu.org/gnu/sed/sed-4.10.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// SedPkg builds GNU sed.
//
// The compiler, libc and shell come from the base bundle; Target only selects
// the triplet. An empty Target builds for the native environment.
type SedPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	// Build is the GNU triplet of the build machine. Set it for a Canadian
	// cross build.
	Build string
}

func (p *SedPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *SedPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("sed", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *SedPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*SedPkg)(nil)
