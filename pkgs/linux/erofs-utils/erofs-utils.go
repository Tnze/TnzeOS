package erofsutils

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://git.kernel.org/pub/scm/linux/kernel/git/xiang/erofs-utils.git/snapshot/erofs-utils-1.9.4.tar.gz

type EroFSUtilsPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*EroFSUtilsPkg, error) {
	source, err := sourceManager.Fetch("erofs-utils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for erofs-utils: %w", err)
	}

	var pkg EroFSUtilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for util-linux: %w", err)
	}
	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for util-linux: %w", err)
	}

	return &pkg, nil
}

// Name implements [build.Pkg].
func (e *EroFSUtilsPkg) Name() string { return "erofs-utils" }

// Version implements [build.Pkg].
func (e *EroFSUtilsPkg) Version() string { return e.Source.Version() }

// Category implements [build.Pkg].
func (e *EroFSUtilsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (e *EroFSUtilsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(e.Bash)
	ctx.InstallBuild(e.BinUtils)
	ctx.InstallBuild(e.CoreUtils)
	ctx.InstallBuild(e.DiffUtils)
	ctx.InstallBuild(e.FindUtils)
	ctx.InstallBuild(e.UtilLinux)
	ctx.InstallBuild(e.CC)
	ctx.InstallBuild(e.Make)
	ctx.InstallSysroot(e.LibC)
	if e.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(e.LibC)
	}

	src, err := ctx.WritableInputPkg(e.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if err := ctx.Run("autogen", filepath.Join(src, "autogen.sh")); err != nil {
		return err
	}

	if err := ctx.Run(
		"configure",
		filepath.Join(src, "configure"),
		"--enable-lz4",
		"--enable-lzma",
		"--enable-fuse",
		"--with-libzstd",
	); err != nil {
		return err
	}

	if err := ctx.Run("make", "make"); err != nil {
		return err
	}

	return nil
}

var _ build.Pkg = (*EroFSUtilsPkg)(nil)
