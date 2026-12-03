package make

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "4.4.1"

// https://ftp.gnu.org/gnu/make/make-4.4.1.tar.lz

// configureArgs pins the C language version: make 4.4.1's bundled gnulib
// declares `extern char *getenv ();`, which C23 interprets as taking no
// arguments and therefore conflicts with the system prototype.
var configureArgs = []string{"--prefix=/usr", "CFLAGS=-std=gnu17"}

// MakePkg builds GNU make.
type MakePkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	// Build is the GNU triplet of the build machine. Set it for a Canadian
	// cross build.
	Build string
}

func (p *MakePkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *MakePkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("make", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *MakePkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*MakePkg)(nil)
