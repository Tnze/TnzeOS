package python

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://www.python.org/ftp/python/3.15.2/Python-3.15.2.tar.xz

// PythonPkg builds CPython.
//
// The interpreter itself only needs libc, but `make install` runs ensurepip,
// which imports zlib to unpack the bundled pip wheel, so zlib is not optional.
// zlib and xz are declared as build dependencies so that configure finds their
// headers in /usr, and because the zlib and lzma extension modules load their
// shared libraries at runtime.
type PythonPkg struct {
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

	// Optional extension modules and the libraries they need.
	ZLib     build.Pkg `dep-type:"build" dep-name:"zlib"`
	XZ       build.Pkg `dep-type:"build" dep-name:"xz"`
	LibFFI   build.Pkg `dep-type:"build" dep-name:"libffi"`
	NCurses  build.Pkg `dep-type:"build" dep-name:"ncurses"`
	Readline build.Pkg `dep-type:"build" dep-name:"readline"`
	SQLite   build.Pkg `dep-type:"build" dep-name:"sqlite"`
	BZip2    build.Pkg `dep-type:"build" dep-name:"bzip2"`
	Zstd     build.Pkg `dep-type:"build" dep-name:"zstd"`
	GDBM     build.Pkg `dep-type:"build" dep-name:"gdbm"`
	OpenSSL  build.Pkg `dep-type:"build" dep-name:"openssl"`

	CC   build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`

	// Only required when cross build
	HostPython build.Pkg `dep-type:"build,optional" dep-name:"python"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*PythonPkg, error) {
	source, err := sourceManager.Fetch("Python")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for python: %w", err)
	}

	var pkg PythonPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for python: %w", err)
	}
	return &pkg, nil
}

// configureArgs are the flags for ./configure. They are part of the package
// descriptor, so changing them rebuilds the interpreter.
//
// pkg-config is not part of the prebuilt set, so configure detects the optional
// libraries from their headers and sonames in /usr. --without-system-libmpdec
// keeps the bundled mpdecimal, otherwise _decimal silently falls back to the
// pure-Python implementation when no system library is installed. PGO is left
// off because its training run needs AF_UNIX sockets, which the build sandbox
// does not allow.
var configureArgs = []string{}

// Descriptor implements [build.Pkg].
func (p *PythonPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("python", p.Source.Descriptor().Version, build.CategoryDefault, p)
	desc.Config = strings.Join(configureArgs, " ")
	return desc
}

// Evaluate implements [build.Pkg].
func (p *PythonPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// The build may write files next to the Python sources, which are mounted
	// read-only, so build from a writable copy of the tree.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	buildPython := "python3"
	if py, ok := p.HostPython.(build.PythonPkg); ok {
		buildPython = py.Python()
	}

	cmdline := []string{
		filepath.Join(workSrc, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"--with-ensurepip=install",
		"--with-pkg-config=no",
		"--without-system-libmpdec",
		"--with-build-python=" + buildPython,
	}

	if cc, ok := p.CC.(build.CCPkg); ok {
		cmdline = append(cmdline, "CC="+cc.CC())
	}

	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

func (p *PythonPkg) Python() string {
	// TODO: Get the persise version from source?
	return "python3"
}

var _ build.PythonPkg = (*PythonPkg)(nil)
