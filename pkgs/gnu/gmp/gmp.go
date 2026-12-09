package gmp

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

const Version = "6.3.0"

// GMPPkg builds GNU MP.
type GMPPkg struct {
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

	M4 build.Pkg `dep-type:"build" dep-name:"m4"`

	CC     build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	HostCC build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	Make   build.Pkg   `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GMPPkg, error) {
	source, err := sourceManager.Fetch("gmp")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gmp: %w", err)
	}

	var pkg GMPPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gmp: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (g *GMPPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("gmp", g.Source.Descriptor().Version, build.CategoryDefault, g)
}

// Evaluate implements [build.Pkg].
func (g *GMPPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(g.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		g.PlatformTriplets.BuildArg(),
		g.PlatformTriplets.HostArg(),
		"CFLAGS=-std=c17",
	}
	args = append(args, g.ExtraConfigureArgs...)
	args = append(args, "CC="+g.CC.CC())
	args = append(args, "CC_FOR_BUILD="+g.HostCC.CC())
	if err := ctx.Run(args...); err != nil {
		return err
	}

	if err := ctx.Run("make"); err != nil {
		return err
	}

	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*GMPPkg)(nil)
