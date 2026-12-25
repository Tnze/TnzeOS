package zlib

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://www.zlib.net/zlib-1.4.tar.xz

// ZlibPkg builds zlib.
//
// zlib does not use autotools: its configure script is hand written and falls
// back to "cc" when CC is unset, so Evaluate exports CC explicitly from the
// selected [build.Toolchain].
type ZlibPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ZlibPkg, error) {
	source, err := sourceManager.Fetch("zlib")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for zlib: %w", err)
	}

	var pkg ZlibPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for zlib: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for zlib: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (z *ZlibPkg) Name() string { return "zlib" }

// Version implements [build.Pkg].
func (z *ZlibPkg) Version() string { return z.Source.Version() }

// Category implements [build.Pkg].
func (z *ZlibPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (z *ZlibPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(z.Bash)
	ctx.InstallBuild(z.CoreUtils)
	ctx.InstallBuild(z.DiffUtils)
	ctx.InstallBuild(z.FindUtils)
	ctx.InstallBuild(z.UtilLinux)
	ctx.InstallBuild(z.GAwk)
	ctx.InstallBuild(z.Grep)
	ctx.InstallBuild(z.Sed)
	if z.CC.ToolchainBundle != nil {
		ctx.InstallBuild(z.CC)
	}
	ctx.InstallBuild(z.Make)
	ctx.InstallSysroot(z.LibC)
	if z.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(z.LibC)
	}

	src, err := ctx.InputPkg(z.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CC", z.CC.CC)
	ctx.SetEnv("AR", z.CC.AR)
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(z.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(z.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(z.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		z.PlatformTriplets.HostArg(),
	}
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ZlibPkg)(nil)
