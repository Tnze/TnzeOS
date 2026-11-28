package gcc

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "16.2.0"

// https://gcc.gnu.org/pub/gcc/releases/gcc-16.2.0/gcc-16.2.0.tar.xz

type GCCPkg struct {
	Source *source.SourcePkg `dep-type:"source"`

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

	LibC         build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"runtime" dep-name:"linux-headers"`
	MPC          build.Pkg `dep-type:"runtime" dep-name:"mpc"`
}

// Descriptor implements [build.Pkg].
func (g *GCCPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(g.Source.Name, g.Source.Version, build.CategoryDefault, g)
}

// Evaluate implements [build.Pkg].
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Configuration
	if err := ctx.Run(
		filepath.Join(ctx.Source(), "configure"),
		"--prefix=/usr",
		"--disable-multilib",
		"--disable-nls",
		"--disable-bootstrap",
		"--enable-languages=c",
		"--with-gmp=/sysroot/usr",
		"--with-mpfr=/sysroot/usr",
		"--with-mpc=/sysroot/usr",
	); err != nil {
		return err
	}

	// Build
	if err := ctx.Run("make"); err != nil {
		return err
	}

	// Install
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*GCCPkg)(nil)
