package gdbm

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.26"

// https://ftp.gnu.org/gnu/gdbm/gdbm-1.26.tar.gz

var configureArgs = []string{"--prefix=/usr", "--enable-libgdbm-compat"}

// GDBMPkg builds GNU dbm.
type GDBMPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	Build  string
}

func (p *GDBMPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *GDBMPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("gdbm", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *GDBMPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*GDBMPkg)(nil)
