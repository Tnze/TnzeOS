package gzip

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.15"

// https://ftp.gnu.org/gnu/gzip/gzip-1.15.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// GzipPkg builds GNU gzip for the host platform.
type GzipPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *GzipPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("gzip", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *GzipPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*GzipPkg)(nil)
