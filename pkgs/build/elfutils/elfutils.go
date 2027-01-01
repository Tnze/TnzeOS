package elfutils

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/build/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://sourceware.org/ftp/elfutils/0.197/elfutils-0.197.tar.bz2

var configureArgs = []string{
	"--prefix=/usr",
	"--disable-demangler",
	"--disable-nls",
	// debuginfod needs libmicrohttpd and libcurl, which are not part of the
	// base bundle. The kernel only needs libelf.
	"--disable-debuginfod",
	"--disable-libdebuginfod",
}

// ElfutilsPkg builds elfutils, which provides libelf and libdw, for the host
// platform.
type ElfutilsPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *ElfutilsPkg) Name() string { return "elfutils" }

// Version implements [build.Pkg].
func (p *ElfutilsPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *ElfutilsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *ElfutilsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	// The binutils linker is configured with --with-sysroot=/sysroot, so its
	// default search path does not include /usr/lib. Point rpath-link at the
	// build root so indirect shared library dependencies (zlib, zstd, lzma)
	// resolve when linking against libelf.so.
	ctx.SetEnv("LDFLAGS", "-Wl,-rpath-link=/usr/lib")
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*ElfutilsPkg)(nil)
