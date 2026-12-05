package perl

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "5.44.0"

// https://www.cpan.org/src/5.0/perl-5.44.0.tar.gz

// configureArgs are the answers passed to Perl's interactive Configure script.
// -des accepts the defaults for everything not given here.
var configureArgs = []string{
	"-des",
	"-Dprefix=/usr",
	"-Dcc=gcc",
}

// PerlPkg builds Perl. It is needed to run OpenSSL's Configure script.
type PerlPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC   build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*PerlPkg, error) {
	source, err := sourceManager.Fetch("perl")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for perl: %w", err)
	}

	var pkg PerlPkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for perl: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *PerlPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("perl", p.Source.Descriptor().Version, build.CategoryDefault, p)
	desc.Config = strings.Join(configureArgs, " ")
	return desc
}

// Evaluate implements [build.Pkg].
func (p *PerlPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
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

	// Invoke Configure through an absolute path: Configure locates its source
	// tree from $0.
	absSrc := filepath.Join("/build", workSrc)
	configure := "cd " + absSrc + " && sh " + absSrc + "/Configure " + strings.Join(configureArgs, " ")
	if err := ctx.Run("bash", "-c", configure); err != nil {
		return err
	}

	if err := ctx.Run("make", "-C", workSrc); err != nil {
		return err
	}
	return ctx.Run("make", "-C", workSrc, "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*PerlPkg)(nil)
