package bzip2

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://sourceware.org/pub/bzip2/bzip2-1.0.8.tar.gz

// Bzip2Pkg builds libbz2 and the bzip2 tools.
//
// bzip2 does not use autotools: it has plain Makefiles, and its install target
// only understands PREFIX (no DESTDIR).
type Bzip2Pkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC       build.Toolchain   `dep-type:"build"`
	BinUtils build.BinUtilsPkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg         `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*Bzip2Pkg, error) {
	source, err := sourceManager.Fetch("bzip2")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for bzip2: %w", err)
	}

	var pkg Bzip2Pkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for bzip2: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for bzip2: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (b *Bzip2Pkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("bzip2", b.Source.Descriptor().Version, build.CategoryDefault, b)
}

// Evaluate implements [build.Pkg].
func (b *Bzip2Pkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(b.Source), "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// bzip2's non-autotools Makefiles hardcode CC=gcc and AR=ar; command-line
	// overrides are the only way to use the cross toolchain.
	makeArgs := []string{
		"CC=" + b.CC.CC + " --sysroot=/sysroot",
		"AR=" + b.BinUtils.ToolPrefix() + "ar",
	}

	// The Makefile writes its object files next to the sources, which are
	// mounted read-only, so build from a writable copy.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	// The default Makefile only builds static libraries, so build the shared
	// library separately for the _bz2 extension module.
	if err := ctx.Run(append([]string{"make", "-C", workSrc, "-f", "Makefile-libbz2_so"}, makeArgs...)...); err != nil {
		return err
	}

	// bzip2 only supports PREFIX, not DESTDIR.
	if err := ctx.Run(append([]string{"make", "-C", workSrc, "install", "PREFIX=" + filepath.Join(ctx.Output(), "usr")}, makeArgs...)...); err != nil {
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
