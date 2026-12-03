package bzip2

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.0.8"

// https://sourceware.org/pub/bzip2/bzip2-1.0.8.tar.gz

// Bzip2Pkg builds libbz2 and the bzip2 tools for the host platform.
//
// bzip2 does not use autotools: it has plain Makefiles, and its install target
// only understands PREFIX (no DESTDIR).
type Bzip2Pkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Name string

	// Target is the GNU triplet to build for. Empty means native.
	Target string
	// Build is the GNU triplet of the build machine for a Canadian cross.
	Build string
}

// Descriptor implements [build.Pkg].
func (b *Bzip2Pkg) Descriptor() *build.PkgDesc {
	name := b.Name
	if name == "" {
		name = "bzip2"
	}
	desc := build.Descriptor(name, b.Source.Version, build.CategoryDefault, b)
	desc.Config = b.Target + " " + b.Build
	return desc
}

// Evaluate implements [build.Pkg].
func (b *Bzip2Pkg) Evaluate(ctx build.BuildContext) error {
	src, err := b.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CC", "gcc")
	if b.Target != "" {
		// bzip2's Makefile reads the tool names from the environment.
		ctx.SetEnv("CC", b.Target+"-gcc")
		ctx.SetEnv("AR", b.Target+"-ar")
		ctx.SetEnv("RANLIB", b.Target+"-ranlib")
	}

	// The Makefile writes its object files next to the sources, which are
	// mounted read-only, so build from a writable copy.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	// The default Makefile only builds static libraries, so build the shared
	// library separately for the _bz2 extension module.
	if err := ctx.Run("make", "-C", workSrc, "-f", "Makefile-libbz2_so"); err != nil {
		return err
	}
	if err := ctx.Run("make", "-C", workSrc); err != nil {
		return err
	}

	// bzip2 only supports PREFIX, not DESTDIR.
	if err := ctx.Run("make", "-C", workSrc, "install", "PREFIX="+filepath.Join(ctx.Output(), "usr")); err != nil {
		return err
	}

	lib := filepath.Join(ctx.Output(), "usr", "lib")
	if err := ctx.Run("mkdir", "-p", lib); err != nil {
		return err
	}
	if err := ctx.Run("cp", "-a", filepath.Join(workSrc, "libbz2.so.1.0.8"), lib); err != nil {
		return err
	}
	if err := ctx.Run("ln", "-sfn", "libbz2.so.1.0.8", filepath.Join(lib, "libbz2.so.1.0")); err != nil {
		return err
	}
	return ctx.Run("ln", "-sfn", "libbz2.so.1.0.8", filepath.Join(lib, "libbz2.so"))
}

var _ build.Pkg = (*Bzip2Pkg)(nil)
