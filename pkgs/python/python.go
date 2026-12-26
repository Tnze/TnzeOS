package python

import (
	_ "embed"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://www.python.org/ftp/python/3.15.2/Python-3.15.2.tar.xz

// PythonPkg builds CPython.
//
// The interpreter itself only needs libc. zlib and xz are runtime
// dependencies: they are mounted under /sysroot, where configure finds their
// headers and libraries through --sysroot, and the zlib and lzma extension
// modules load their shared libraries at runtime.
// ensurepip is disabled during the build (see configureArgs); pip is
// bootstrapped on the target system later.
type PythonPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	LibC build.Pkg

	// Optional extension modules and the libraries they need.
	ZLib     build.Pkg
	XZ       build.Pkg
	LibFFI   build.Pkg
	NCurses  build.Pkg
	Readline build.Pkg
	SQLite   build.Pkg
	BZip2    build.Pkg
	Zstd     build.Pkg
	GDBM     build.Pkg
	OpenSSL  build.Pkg

	CC       build.Toolchain
	HostCC   build.Toolchain
	Make     build.Pkg
	HostZLib build.Pkg

	// Only required when cross build
	HostPython build.Pkg

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*PythonPkg, error) {
	source, err := sourceManager.Fetch("Python")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for python: %w", err)
	}

	var pkg PythonPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for python: %w", err)
	}

	if err := build.SelectToolchain(&pkg.HostCC, hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for python: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
		build.Assign(&pkg.ZLib, targetPkgs, "zlib"),
		build.Assign(&pkg.XZ, targetPkgs, "xz"),
		build.Assign(&pkg.LibFFI, targetPkgs, "libffi"),
		build.Assign(&pkg.NCurses, targetPkgs, "ncurses"),
		build.Assign(&pkg.Readline, targetPkgs, "readline"),
		build.Assign(&pkg.SQLite, targetPkgs, "sqlite"),
		build.Assign(&pkg.BZip2, targetPkgs, "bzip2"),
		build.Assign(&pkg.Zstd, targetPkgs, "zstd"),
		build.Assign(&pkg.GDBM, targetPkgs, "gdbm"),
		build.Assign(&pkg.OpenSSL, targetPkgs, "openssl"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.HostZLib, hostPkgs, "zlib"),
		build.AssignOptional(&pkg.HostPython, hostPkgs, "python"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for python: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *PythonPkg) Name() string { return "python" }

// Version implements [build.Pkg].
func (p *PythonPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *PythonPkg) Category() build.PkgCategory { return build.CategoryDefault }

//go:embed config.site
var configSiteContent string

// Evaluate implements [build.Pkg].
func (p *PythonPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.BinUtils)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	ctx.InstallBuild(p.CC)
	ctx.InstallBuild(p.HostCC)
	ctx.InstallBuild(p.Make)
	ctx.InstallBuild(p.HostZLib)
	if p.HostPython != nil {
		ctx.InstallBuild(p.HostPython)
	}
	ctx.InstallSysroot(p.LibC)
	ctx.InstallSysroot(p.ZLib)
	ctx.InstallSysroot(p.XZ)
	ctx.InstallSysroot(p.LibFFI)
	ctx.InstallSysroot(p.NCurses)
	ctx.InstallSysroot(p.Readline)
	ctx.InstallSysroot(p.SQLite)
	ctx.InstallSysroot(p.BZip2)
	ctx.InstallSysroot(p.Zstd)
	ctx.InstallSysroot(p.GDBM)
	ctx.InstallSysroot(p.OpenSSL)
	if p.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(p.LibC)
		ctx.InstallBuild(p.ZLib)
		ctx.InstallBuild(p.XZ)
		ctx.InstallBuild(p.LibFFI)
		ctx.InstallBuild(p.NCurses)
		ctx.InstallBuild(p.Readline)
		ctx.InstallBuild(p.SQLite)
		ctx.InstallBuild(p.BZip2)
		ctx.InstallBuild(p.Zstd)
		ctx.InstallBuild(p.GDBM)
		ctx.InstallBuild(p.OpenSSL)
	}

	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	// config.site
	config, err := ctx.InputString(configSiteContent, "config.site")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	if s := strings.Join(p.HostCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS_FOR_BUILD", s)
	}
	if s := strings.Join(p.HostCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS_FOR_BUILD", s)
	}

	ctx.SetEnv("CONFIG_SITE", config)

	if err := ctx.SetRootWritable(); err != nil {
		return err
	}

	buildPython := "python3"
	if py, ok := p.HostPython.(build.PythonPkg); ok {
		buildPython = py.Python()
	}

	if err := ctx.Run("configure", filepath.Join(src, "configure"), "--help"); err != nil {
		return err
	}

	// pkg-config is not part of the prebuilt set, so configure detects the
	// optional libraries from their headers and sonames in /usr.
	// --without-system-libmpdec keeps the bundled mpdecimal, otherwise
	// _decimal silently falls back to the pure-Python implementation when
	// no system library is installed. PGO is left off because its training
	// run needs AF_UNIX sockets, which the build sandbox does not allow.
	//
	// ensurepip is disabled because `make install` runs it with the *host*
	// python (resolved from PATH), and the prebuilt host python does not
	// ship the zlib extension module, so `import zlib` fails and ensurepip
	// aborts. The target interpreter built here does have zlib, but it is
	// for the target architecture and cannot run on the build machine. pip
	// can be bootstrapped later on the target system instead.
	//
	// CPython's configure has no --with-sysroot option; --sysroot in
	// CFLAGS/LDFLAGS covers libc and the default header search paths.
	// OpenSSL is the exception: without --with-openssl, configure's
	// OpenSSL probe matches the *build* root's /usr (aarch64 headers on a
	// cross build) and emits -I/usr/include, an absolute path that
	// --sysroot does not redirect, breaking _ssl and _hashlib. The
	// sysroot is mounted at /sysroot, where OpenSSL is installed with
	// prefix /usr.
	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"--with-ensurepip=no",
		"--with-pkg-config=no",
		"--without-system-libmpdec",
		"--with-openssl=/sysroot/usr",
		"--with-build-python=" + buildPython,
	}

	cmdline = append(cmdline, p.ExtraConfigureArgs...)

	cmdline = append(cmdline, "CC="+p.CC.CC)

	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

func (p *PythonPkg) Python() string {
	// TODO: Get the persistent version from source?
	return "python3"
}

var _ build.PythonPkg = (*PythonPkg)(nil)
