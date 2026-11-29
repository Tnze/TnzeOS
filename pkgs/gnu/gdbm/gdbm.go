package gdbm

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.26"

// https://ftp.gnu.org/gnu/gdbm/gdbm-1.26.tar.gz

var configureArgs = []string{"--prefix=/usr", "--enable-libgdbm-compat"}

// GDBMPkg builds GNU dbm for the host platform.
type GDBMPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *GDBMPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("gdbm", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *GDBMPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*GDBMPkg)(nil)
