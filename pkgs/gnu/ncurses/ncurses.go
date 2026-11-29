package ncurses

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "6.6"

// https://ftp.gnu.org/gnu/ncurses/ncurses-6.6.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--with-shared",
	"--disable-widec",
}

// NcursesPkg builds ncurses for the host platform.
type NcursesPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *NcursesPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("ncurses", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *NcursesPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*NcursesPkg)(nil)
