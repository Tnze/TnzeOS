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
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://www.python.org/ftp/python/3.15.2/Python-3.15.2.tar.xz

// PythonPkg builds CPython.
//
// The interpreter itself only needs libc. The remaining library fields are
// optional extension modules: when present they are mounted under /sysroot
// and configure finds their headers and libraries through --sysroot; when
// absent, Python is built without those modules.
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

	CC     build.Toolchain
	HostCC build.Toolchain
	Make   build.Pkg

	// Only required when cross build
	HostPython build.Pkg

	// Build-time host libraries used to build and run the extension modules
	// during the build. The runtime counterparts are the target packages
	// below, mounted in /sysroot.
	HostZLib     build.Pkg
	HostXZ       build.Pkg
	HostLibFFI   build.Pkg
	HostNCurses  build.Pkg
	HostReadline build.Pkg
	HostSQLite   build.Pkg
	HostBZip2    build.Pkg
	HostZstd     build.Pkg
	HostGDBM     build.Pkg
	HostOpenSSL  build.Pkg

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*PythonPkg, error) {
	source, err := sourceManager.Fetch("Python")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for python: %w", err)
	}
	source.SetLicenseHint("PSF-2.0", "LICENSE is the Python Software Foundation License v2; the embedded license history confuses generic text matching")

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
		build.AssignOptional(&pkg.ZLib, targetPkgs, "zlib"),
		build.AssignOptional(&pkg.XZ, targetPkgs, "xz"),
		build.AssignOptional(&pkg.LibFFI, targetPkgs, "libffi"),
		build.AssignOptional(&pkg.NCurses, targetPkgs, "ncurses"),
		build.AssignOptional(&pkg.Readline, targetPkgs, "readline"),
		build.AssignOptional(&pkg.SQLite, targetPkgs, "sqlite"),
		build.AssignOptional(&pkg.BZip2, targetPkgs, "bzip2"),
		build.AssignOptional(&pkg.Zstd, targetPkgs, "zstd"),
		build.AssignOptional(&pkg.GDBM, targetPkgs, "gdbm"),
		build.AssignOptional(&pkg.OpenSSL, targetPkgs, "openssl"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.AssignOptional(&pkg.HostPython, hostPkgs, "python"),
		build.AssignOptional(&pkg.HostZLib, hostPkgs, "zlib"),
		build.AssignOptional(&pkg.HostXZ, hostPkgs, "xz"),
		build.AssignOptional(&pkg.HostLibFFI, hostPkgs, "libffi"),
		build.AssignOptional(&pkg.HostNCurses, hostPkgs, "ncurses"),
		build.AssignOptional(&pkg.HostReadline, hostPkgs, "readline"),
		build.AssignOptional(&pkg.HostSQLite, hostPkgs, "sqlite"),
		build.AssignOptional(&pkg.HostBZip2, hostPkgs, "bzip2"),
		build.AssignOptional(&pkg.HostZstd, hostPkgs, "zstd"),
		build.AssignOptional(&pkg.HostGDBM, hostPkgs, "gdbm"),
		build.AssignOptional(&pkg.HostOpenSSL, hostPkgs, "openssl"),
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
	if !p.PlatformTriplets.HostRunnable() && p.HostPython == nil {
		return fmt.Errorf("python: cross build requires a host python package")
	}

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
	if p.HostPython != nil {
		ctx.InstallBuild(p.HostPython)
	}
	buildLibs := []build.Pkg{
		p.HostZLib, p.HostXZ, p.HostLibFFI, p.HostNCurses, p.HostReadline,
		p.HostSQLite, p.HostBZip2, p.HostZstd, p.HostGDBM, p.HostOpenSSL,
	}
	for _, pkg := range buildLibs {
		if pkg != nil {
			ctx.InstallBuild(pkg)
		}
	}
	optional := []build.Pkg{
		p.ZLib, p.XZ, p.LibFFI, p.NCurses, p.Readline,
		p.SQLite, p.BZip2, p.Zstd, p.GDBM, p.OpenSSL,
	}
	for _, dep := range p.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}
	for _, pkg := range optional {
		if pkg != nil {
			ctx.InstallSysroot(pkg)
		}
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

	if err := ctx.Run("configure", filepath.Join(src, "configure"), "--help"); err != nil {
		return err
	}

	// pkg-config is not part of the prebuilt set, so configure detects the
	// optional libraries from their headers and libraries in /sysroot via
	// --sysroot.
	// --without-system-libmpdec keeps the bundled mpdecimal, otherwise
	// _decimal silently falls back to the pure-Python implementation when
	// no system library is installed. PGO is left off because its training
	// run needs AF_UNIX sockets, which the build sandbox does not allow.
	//
	// ensurepip is disabled because `make install` runs it with the *host*
	// python (resolved from PATH), and a minimal host python may not ship the
	// zlib extension module, so `import zlib` fails and ensurepip aborts. The
	// target interpreter built here may have zlib, but it is for the target
	// architecture and cannot run on the build machine. pip can be bootstrapped
	// later on the target system instead.
	//
	// CPython's configure has no --with-sysroot option; --sysroot in
	// CFLAGS/LDFLAGS covers libc and the default header search paths.
	// OpenSSL is the exception: without --with-openssl, configure's
	// OpenSSL probe matches the *build* root's /usr (aarch64 headers on a
	// cross build) and emits -I/usr/include, an absolute path that
	// --sysroot does not redirect, breaking _ssl and _hashlib. When OpenSSL
	// is available, point configure at the sysroot instead, where it is
	// installed with prefix /usr.
	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"--with-ensurepip=no",
		"--with-pkg-config=no",
		"--without-system-libmpdec",
	}
	if p.OpenSSL != nil {
		cmdline = append(cmdline, "--with-openssl=/sysroot/usr")
	}
	if !p.PlatformTriplets.HostRunnable() {
		buildPython := "python3"
		if py, ok := p.HostPython.(build.PythonPkg); ok {
			buildPython = py.Python()
		}
		cmdline = append(cmdline, "--with-build-python="+buildPython)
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
