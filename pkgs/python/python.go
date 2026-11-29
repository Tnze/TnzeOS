package python

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.15.2"

// https://www.python.org/ftp/python/3.15.2/Python-3.15.2.tar.xz

// PythonPkg builds CPython for the host platform.
//
// The interpreter itself only needs libc, but `make install` runs ensurepip,
// which imports zlib to unpack the bundled pip wheel, so zlib is not optional.
// zlib and xz are declared as build dependencies so that configure finds their
// headers in /usr, and as runtime dependencies because the zlib and lzma
// extension modules load their shared libraries at runtime.
type PythonPkg struct {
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
	ZLib         build.Pkg `dep-type:"build,runtime" dep-name:"zlib"`
	XZ           build.Pkg `dep-type:"build,runtime" dep-name:"xz"`

	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (p *PythonPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "python"
	}
	return build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *PythonPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// pkg-config is not part of the prebuilt set, so configure has to detect
	// the optional libraries from their headers and sonames in /usr.
	if err := ctx.Run(
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-ensurepip=install",
		"--with-pkg-config=no",
	); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*PythonPkg)(nil)
