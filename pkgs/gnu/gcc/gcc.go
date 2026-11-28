package gcc

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const (
	Version = "16.2.0"

	// languages are the front ends enabled in the native compiler. C++ is
	// required by build systems such as binutils' gprofng.
	languages = "c,c++"
)

// https://gcc.gnu.org/pub/gcc/releases/gcc-16.2.0/gcc-16.2.0.tar.xz

// GCCPkg builds a native GCC.
type GCCPkg struct {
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

	LibC         build.Pkg `dep-type:"sysroot,runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`
	GMP          build.Pkg `dep-type:"sysroot" dep-name:"gmp"`
	MPFR         build.Pkg `dep-type:"sysroot" dep-name:"mpfr"`
	MPC          build.Pkg `dep-type:"sysroot" dep-name:"mpc"`
}

// Descriptor implements [build.Pkg].
func (g *GCCPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(g.Source.Name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = languages
	return desc
}

// Evaluate implements [build.Pkg].
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
	setupEnv(ctx)
	src, err := g.Source.Input(ctx)
	if err != nil {
		return err
	}
	return configureBuild(ctx,
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--disable-multilib",
		"--disable-nls",
		"--disable-bootstrap",
		"--enable-languages="+languages,
		"--with-gmp=/sysroot/usr",
		"--with-mpfr=/sysroot/usr",
		"--with-mpc=/sysroot/usr",
	)
}

// GCCInitialPkg builds a temporary cross compiler that has no target libc.
// It is used to bootstrap the target glibc.
type GCCInitialPkg struct {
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

	// CC and BinUtils are host tools that build the compiler itself.
	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	// TargetBinUtils provides the target assembler and linker.
	TargetBinUtils build.Pkg `dep-type:"build"`
	// LinuxHeaders makes the target sysroot available while it is used.
	LinuxHeaders build.Pkg `dep-type:"sysroot"`

	// Target is the GNU triplet of the produced compiler.
	Target string
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (g *GCCInitialPkg) Descriptor() *build.PkgDesc {
	name := g.Name
	if name == "" {
		name = "gcc-initial"
	}
	desc := build.Descriptor(name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = g.Target
	return desc
}

// Evaluate implements [build.Pkg].
func (g *GCCInitialPkg) Evaluate(ctx build.BuildContext) error {
	setupEnv(ctx)
	src, err := g.Source.Input(ctx)
	if err != nil {
		return err
	}

	if err := configureBuild(ctx,
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--target="+g.Target,
		"--with-build-sysroot=/sysroot",
		"--with-gmp=/usr",
		"--with-mpfr=/usr",
		"--with-mpc=/usr",

		"--without-headers",
		"--with-newlib",
		"--enable-languages=c",
		"--disable-bootstrap",
		"--disable-multilib",
		"--disable-nls",
		"--disable-shared",
		"--disable-threads",
		"--disable-libatomic",
		"--disable-libssp",
		"--disable-libgomp",
		"--disable-libquadmath",
		"--disable-libcc1",
		"--disable-libsanitizer",
		"--disable-libstdcxx",
		"--disable-gcov",
	); err != nil {
		return err
	}

	// Make the target assembler reachable from the compiler's libexec dir.
	as := filepath.Join(ctx.Output(), "usr", "libexec", "gcc", g.Target, Version, "as")
	return ctx.Run("ln", "-sfn", "/usr/bin/"+g.Target+"-as", as)
}

// GCCTargetPkg builds the final cross compiler, linking against the target
// libc provided in the sysroot.
type GCCTargetPkg struct {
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

	TargetBinUtils build.Pkg `dep-type:"build"`
	LibC           build.Pkg `dep-type:"sysroot"`
	LinuxHeaders   build.Pkg `dep-type:"sysroot"`

	Target string
	Name   string
}

// Descriptor implements [build.Pkg].
func (g *GCCTargetPkg) Descriptor() *build.PkgDesc {
	name := g.Name
	if name == "" {
		name = "gcc"
	}
	desc := build.Descriptor(name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = g.Target
	return desc
}

// Evaluate implements [build.Pkg].
func (g *GCCTargetPkg) Evaluate(ctx build.BuildContext) error {
	setupEnv(ctx)
	src, err := g.Source.Input(ctx)
	if err != nil {
		return err
	}
	return configureBuild(ctx,
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--target="+g.Target,
		"--with-build-sysroot=/sysroot",
		"--with-sysroot=/sysroot",
		"--with-gmp=/usr",
		"--with-mpfr=/usr",
		"--with-mpc=/usr",
		"--enable-languages=c",
		"--disable-bootstrap",
		"--disable-multilib",
		"--disable-nls",
	)
}

func setupEnv(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
}

func configureBuild(ctx build.BuildContext, configure string, args ...string) error {
	if err := ctx.Run(append([]string{configure}, args...)...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var (
	_ build.Pkg = (*GCCPkg)(nil)
	_ build.Pkg = (*GCCInitialPkg)(nil)
	_ build.Pkg = (*GCCTargetPkg)(nil)
)
