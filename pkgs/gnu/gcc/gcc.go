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

// GCCPkg builds a compiler for the platform it runs on.
//
// With Target and Build empty it is a plain native compiler, as built by the
// bootstrap itself. With Target == Host and Build set to a different triplet it
// is a Canadian cross: the compiler runs on Target but is built on Build. That
// is how the bootstrap produces the aarch64 prebuilt compiler from an x86_64
// build machine.
type GCCPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// CC is the target cross compiler that produces the host objects. The base
	// bundle provides it as <Target>-gcc; it is declared explicitly so a base
	// without a compiler can still fill it.
	CC build.Pkg `dep-type:"build"`
	// TargetBinUtils provides the target assembler and linker used while
	// building the target runtime libraries.
	TargetBinUtils build.Pkg `dep-type:"build"`
	// BuildCC is the build machine compiler used for generator programs.
	BuildCC build.Pkg `dep-type:"build"`

	LibC         build.Pkg `dep-type:"sysroot,runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`
	GMP          build.Pkg `dep-type:"sysroot" dep-name:"gmp"`
	MPFR         build.Pkg `dep-type:"sysroot" dep-name:"mpfr"`
	MPC          build.Pkg `dep-type:"sysroot" dep-name:"mpc"`

	// Target is the GNU triplet of the compiler's target and of the machine it
	// runs on. Empty means a native build.
	Target string
	// Build is the GNU triplet of the build machine for a Canadian cross.
	Build string
}

// canadian reports whether the compiler is a Canadian cross.
func (g *GCCPkg) canadian() bool {
	return g.Target != "" && g.Build != "" && g.Build != g.Target
}

// Descriptor implements [build.Pkg].
func (g *GCCPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(g.Source.Name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = g.Target + " " + g.Build + "\x00" + languages
	return desc
}

// Evaluate implements [build.Pkg].
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
	setupEnv(ctx)
	src, err := g.Source.Input(ctx)
	if err != nil {
		return err
	}

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--disable-multilib",
		"--disable-nls",
		"--disable-bootstrap",
		"--enable-languages=" + languages,
		"--with-gmp=/sysroot/usr",
		"--with-mpfr=/sysroot/usr",
		"--with-mpc=/sysroot/usr",
	}
	if g.canadian() {
		// The compiler runs on Target but is built on Build. Its target runtime
		// libraries are produced by the cross compiler, which runs on Build.
		// The final compiler's own sysroot stays the default (/usr), so only the
		// build-time sysroot is pinned.
		args = append(args,
			"--host="+g.Target,
			"--target="+g.Target,
			"--build="+g.Build,
			"--with-build-sysroot=/sysroot",
			"--disable-libsanitizer",
		)
		ctx.SetEnv("CC", g.Target+"-gcc")
		ctx.SetEnv("CXX", g.Target+"-g++")
		ctx.SetEnv("CC_FOR_BUILD", "gcc")
		ctx.SetEnv("CXX_FOR_BUILD", "g++")
		ctx.SetEnv("CC_FOR_TARGET", g.Target+"-gcc")
		ctx.SetEnv("CXX_FOR_TARGET", g.Target+"-g++")
	}
	return configureBuild(ctx, args[0], args[1:]...)
}

// GCCInitialPkg builds a temporary cross compiler that has no target libc.
// It is used to bootstrap the target glibc.
type GCCInitialPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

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
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	TargetBinUtils build.Pkg `dep-type:"build"`
	LibC           build.Pkg `dep-type:"sysroot"`
	LinuxHeaders   build.Pkg `dep-type:"sysroot"`

	Target string
	// Languages is the enabled front-end list. Empty means "c".
	Languages string
	Name      string
}

// Descriptor implements [build.Pkg].
func (g *GCCTargetPkg) Descriptor() *build.PkgDesc {
	name := g.Name
	if name == "" {
		name = "gcc"
	}
	desc := build.Descriptor(name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = g.Target + " " + g.languages()
	return desc
}

func (g *GCCTargetPkg) languages() string {
	if g.Languages == "" {
		return "c"
	}
	return g.Languages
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
		"--enable-languages="+g.languages(),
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
