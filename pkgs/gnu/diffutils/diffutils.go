package diffutils

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.12"

// https://ftp.gnu.org/gnu/diffutils/diffutils-3.12.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// DiffutilsPkg builds GNU diffutils.
type DiffutilsPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
}

func (p *DiffutilsPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.TargetArgs(p.Target)...)
}

// Descriptor implements [build.Pkg].
func (p *DiffutilsPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("diffutils", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *DiffutilsPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*DiffutilsPkg)(nil)
