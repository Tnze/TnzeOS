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

// Name implements [build.Pkg].
func (b *Bzip2Pkg) Name() string { return "bzip2" }

// Version implements [build.Pkg].
func (b *Bzip2Pkg) Version() string { return b.Source.Version() }

// Category implements [build.Pkg].
func (b *Bzip2Pkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (b *Bzip2Pkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(b.Bash)
	ctx.InstallBuild(b.CoreUtils)
	ctx.InstallBuild(b.DiffUtils)
	ctx.InstallBuild(b.FindUtils)
	ctx.InstallBuild(b.UtilLinux)
	ctx.InstallBuild(b.GAwk)
	ctx.InstallBuild(b.Grep)
	ctx.InstallBuild(b.Sed)
	ctx.InstallBuild(b.CC)
	ctx.InstallBuild(b.BinUtils)
	ctx.InstallBuild(b.Make)
	ctx.InstallSysroot(b.LibC)
	if b.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(b.LibC)
	}

	src, err := ctx.WritableInputPkg(b.Source, "source")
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

	if err := ctx.Run("make-shared", append([]string{"make", "-C", src, "-f", "Makefile-libbz2_so"}, makeArgs...)...); err != nil {
		return err
	}

	if err := ctx.Run("make-install", append([]string{"make", "-C", src, "install", "PREFIX=" + filepath.Join(ctx.Output(), "usr")}, makeArgs...)...); err != nil {
		return err
	}

	lib := filepath.Join(ctx.Output(), "usr", "lib")
	if err := ctx.Run("mkdir-lib", "mkdir", "-p", lib); err != nil {
		return err
	}
	if err := ctx.Run("install-lib", "cp", "-a", filepath.Join(src, "libbz2.so.1.0.8"), lib); err != nil {
		return err
	}
	if err := ctx.Run("symlink-soname", "ln", "-sfn", "libbz2.so.1.0.8", filepath.Join(lib, "libbz2.so.1.0")); err != nil {
		return err
	}
	return ctx.Run("symlink-lib", "ln", "-sfn", "libbz2.so.1.0.8", filepath.Join(lib, "libbz2.so"))
}

var _ build.Pkg = (*Bzip2Pkg)(nil)
