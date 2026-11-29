package pkgconf

import (
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.0.11"

// https://github.com/pkgconf/pkgconf/releases/download/pkgconf-3.0.11/pkgconf-3.0.11.tar.xz

// PkgconfPkg builds pkgconf, the pkg-config implementation used to discover
// the libraries installed in the sysroot.
//
// It also provides the `pkg-config` name, because build systems look for that
// name and not for `pkgconf`: meson, for instance, only probes `pkg-config`
// unless told otherwise.
type PkgconfPkg struct {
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

	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (p *PkgconfPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "pkgconf"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = strings.Join(p.configureArgs(), " ")
	return desc
}

func (p *PkgconfPkg) configureArgs() []string {
	// The prefix also fixes the default .pc search path to
	// /usr/lib/pkgconfig:/usr/share/pkgconfig, where the rest of the bootstrap
	// installs its .pc files.
	return []string{"--prefix=/usr"}
}

// Evaluate implements [build.Pkg].
func (p *PkgconfPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, p.configureArgs()...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	// Build systems probe for pkg-config, not pkgconf.
	return ctx.Run("ln", "-sfn", "pkgconf", filepath.Join(ctx.Output(), "usr", "bin", "pkg-config"))
}

var _ build.Pkg = (*PkgconfPkg)(nil)
