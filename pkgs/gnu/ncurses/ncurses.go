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

// NcursesPkg builds ncurses.
type NcursesPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	// HostTic is a build machine tic. Cross installs cannot run the target tic
	// to compile the terminfo database, so ncurses' run_tic.sh uses a host one.
	HostTic build.Pkg `dep-type:"build"`

	Target string
	Build  string
}

func (p *NcursesPkg) args() []string {
	args := append([]string{}, configureArgs...)
	args = append(args, autoconf.CrossArgs(p.Target, p.Build)...)
	// ncurses builds helper programs with its own variable instead of
	// CC_FOR_BUILD, so name the build machine compiler explicitly.
	if p.Build != "" && p.Build != p.Target {
		args = append(args, "--with-build-cc=gcc")
	}
	if p.Target != "" {
		// `install -s` runs the host strip, which cannot strip a target binary.
		args = append(args, "--disable-stripping")
	}
	return args
}

// Descriptor implements [build.Pkg].
func (p *NcursesPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("ncurses", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *NcursesPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*NcursesPkg)(nil)
