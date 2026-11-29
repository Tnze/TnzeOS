package perl

import (
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "5.44.0"

// https://www.cpan.org/src/5.0/perl-5.44.0.tar.gz

// configureArgs are the answers passed to Perl's interactive Configure script.
// -des accepts the defaults for everything not given here.
var configureArgs = []string{
	"-des",
	"-Dprefix=/usr",
	"-Dcc=gcc",
	"-Dman1dir=none",
	"-Dman3dir=none",
	"-Dusenm=false",
}

// PerlPkg builds Perl for the host platform. It is needed to run OpenSSL's
// Configure script.
type PerlPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Tar       build.Pkg `dep-type:"build" dep-name:"tar"`

	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	Name string
}

// Descriptor implements [build.Pkg].
func (p *PerlPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "perl"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = strings.Join(configureArgs, " ")
	return desc
}

// Evaluate implements [build.Pkg].
func (p *PerlPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Perl's Configure writes its build system next to the sources, which are
	// mounted read-only, so build from a writable copy.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	configure := "cd " + workSrc + " && sh ./Configure " + strings.Join(configureArgs, " ")
	if err := ctx.Run("bash", "-c", configure); err != nil {
		return err
	}
	if err := ctx.Run("make", "-C", workSrc); err != nil {
		return err
	}
	return ctx.Run("make", "-C", workSrc, "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*PerlPkg)(nil)
