package python

import (
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.15.2"

// SitePackages is where the installed interpreter looks for third-party
// modules. It is kept in sync with --prefix=/usr and the Python version.
const SitePackages = "/usr/lib/python3.15/site-packages"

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

	// Optional extension modules and the libraries they need at build time and
	// at runtime (the shared modules link against them by soname).
	LibFFI    build.Pkg `dep-type:"build,runtime" dep-name:"libffi"`
	NCurses   build.Pkg `dep-type:"build,runtime" dep-name:"ncurses"`
	Readline  build.Pkg `dep-type:"build,runtime" dep-name:"readline"`
	SQLite    build.Pkg `dep-type:"build,runtime" dep-name:"sqlite"`
	BZip2     build.Pkg `dep-type:"build,runtime" dep-name:"bzip2"`
	Zstd      build.Pkg `dep-type:"build,runtime" dep-name:"zstd"`
	GDBM      build.Pkg `dep-type:"build,runtime" dep-name:"gdbm"`
	UtilLinux build.Pkg `dep-type:"build,runtime" dep-name:"util-linux"`
	OpenSSL   build.Pkg `dep-type:"build,runtime" dep-name:"openssl"`

	// Name overrides the package name used in the output path.
	Name string
}

// configureArgs are the flags for ./configure. They are part of the package
// descriptor, so changing them rebuilds the interpreter.
//
// pkg-config is not part of the prebuilt set, so configure detects the optional
// libraries from their headers and sonames in /usr. --without-system-libmpdec
// keeps the bundled mpdecimal, otherwise _decimal silently falls back to the
// pure-Python implementation when no system library is installed.
// --enable-optimizations enables PGO, which requires running the interpreter
// (and a subset of the test suite) during the build.
var configureArgs = []string{
	"--prefix=/usr",
	"--with-ensurepip=install",
	"--with-pkg-config=no",
	"--without-system-libmpdec",
	"--enable-optimizations",
}

// Descriptor implements [build.Pkg].
func (p *PythonPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "python"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = strings.Join(configureArgs, " ")
	return desc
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

	// The PGO training run executes part of the test suite, which deletes and
	// recreates .pyc files next to the standard library sources. Input sources
	// are mounted read-only, so build from a writable copy of the tree.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	args := append([]string{filepath.Join(workSrc, "configure")}, configureArgs...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*PythonPkg)(nil)
