package clzip

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.16"

var configureArgs = []string{"--prefix=/usr"}

// ClzipPkg builds clzip, a C implementation of lzip. It is installed as
// "lzip" so that tools such as tar can decompress .tar.lz archives.
type ClzipPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	// Build is the GNU triplet of the build machine. Set it for a Canadian
	// cross build.
	Build string
}

func (p *ClzipPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *ClzipPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("clzip", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *ClzipPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if err := ctx.Run(append([]string{filepath.Join(src, "configure")}, p.args()...)...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	// Expose it as "lzip", which is what tar invokes for .tar.lz archives.
	return ctx.Run("ln", "-sfn", "clzip", filepath.Join(ctx.Output(), "usr", "bin", "lzip"))
}

var _ build.Pkg = (*ClzipPkg)(nil)
