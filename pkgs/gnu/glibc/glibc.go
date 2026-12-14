package glibc

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

type GLibCPkg struct {
	Name   string
	Source build.Pkg `dep-type:"input"`

	// Bash provides /bin/sh for the configure script and its helpers.
	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`
	Bison     build.Pkg `dep-type:"build" dep-name:"bison"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	// GZip compresses the locale charmaps during install.
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`

	// Python is used by glibc's build scripts.
	Python build.Pkg `dep-type:"build" dep-name:"python"`

	// CC is the (cross) compiler that produces the target libc.
	CC build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	// TargetBinUtils provides the target assembler/linker.
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	// KernelHeaders provides the target kernel headers, mounted in sysroot.
	KernelHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GLibCPkg, error) {
	source, err := sourceManager.Fetch("glibc")
	if err != nil {
		return nil, err
	}

	var pkg GLibCPkg
	pkg.Source = source
	pkg.Name = "glibc"
	pkg.PlatformTriplets = triplets

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
//
// PlatformTriplets and ExtraConfigureArgs are untagged fields, so
// [build.Descriptor] hashes them into the package identity automatically.
func (g *GLibCPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(g.Name, g.Source.Descriptor().Version, build.CategoryDefault, g)
}

// Evaluate implements [build.Pkg].
func (g *GLibCPkg) Evaluate(ctx build.BuildContext) error {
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
		"--with-headers=/sysroot/usr/include",
		g.PlatformTriplets.BuildArg(),
		g.PlatformTriplets.HostArg(),
		g.PlatformTriplets.TargetArg(),
	}
	args = append(args, g.ExtraConfigureArgs...)
	if cc, ok := g.CC.(build.CCPkg); ok {
		args = append(args, "CC="+cc.CC())
	}

	if err := ctx.Run(args...); err != nil {
		return err
	}

	libDir := "/usr/lib"
	configparms := fmt.Sprintf(
		`printf 'slibdir=%s\nrtlddir=%s\nrootsbindir=/usr/bin\n' > configparms`,
		libDir, libDir,
	)
	if err := ctx.Run("bash", "-c", configparms); err != nil {
		return err
	}

	if err := ctx.Run("make"); err != nil {
		return err
	}

	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	// Provide the top-level layout symlinks expected by the system.
	out := ctx.Output()
	links := [][2]string{
		{"bin", "./usr/bin"},
		{"sbin", "./usr/sbin"},
		{"lib", "./usr/lib"},
		// {"lib64", "./usr/lib64"},
	}
	if err := ctx.Run("mkdir", "-p", filepath.Join(out, "usr", "lib")); err != nil {
		return err
	}
	for _, link := range links {
		if err := ctx.Run("ln", "-sfn", link[1], filepath.Join(out, link[0])); err != nil {
			return err
		}
	}
	return nil
}

var _ build.Pkg = (*GLibCPkg)(nil)
