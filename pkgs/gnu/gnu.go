package gnu

import (
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// AutoconfPkg is a generic autotools package built for the host.
//
// It covers the common `./configure && make && make install` shape used by the
// host tools in the bootstrap set. Package-specific behavior (extra
// configuration flags, post-install symlinks, ...) belongs in a dedicated
// package type instead.
type AutoconfPkg struct {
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

	// Name overrides the package name used in the output path. It defaults to
	// the source package name.
	Name string
	// ConfigureArgs are passed to ./configure after its path.
	ConfigureArgs []string
	// MakeArgs are extra arguments passed to make and make install, for example
	// "MAKEINFO=true" to skip regenerating documentation.
	MakeArgs []string
}

// Descriptor implements [build.Pkg].
func (p *AutoconfPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = p.Source.Name
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	// The output depends on the configure flags: include them in the hash so
	// that changing ConfigureArgs rebuilds the package.
	desc.Config = strings.Join(p.ConfigureArgs, " ")
	if len(p.MakeArgs) > 0 {
		desc.Config += " " + strings.Join(p.MakeArgs, " ")
	}
	return desc
}

// Evaluate implements [build.Pkg].
func (p *AutoconfPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, p.ConfigureArgs...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run(append([]string{"make"}, p.MakeArgs...)...); err != nil {
		return err
	}
	return ctx.Run(append(append([]string{"make"}, p.MakeArgs...), "install", "DESTDIR="+ctx.Output())...)
}

var _ build.Pkg = (*AutoconfPkg)(nil)
