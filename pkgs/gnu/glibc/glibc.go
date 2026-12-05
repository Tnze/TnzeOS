package glibc

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	sm "github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

type GLibCPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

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

	// Target is the GNU triplet of the produced libc.
	Target string
	// Build is the GNU triplet of the build machine.
	Build string
	// KernelVersion is the oldest supported kernel, e.g. "7.3.1".
	KernelVersion string
	// LibDir overrides where shared libraries and the loader are installed.
	// It defaults to /usr/lib64 for a native x86_64 build and /usr/lib when
	// cross compiling.
	LibDir string
	// Name overrides the package name used in the output path.
	Name string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *sm.SourceManager) (*GLibCPkg, error) {
	var pkg GLibCPkg
	src, err := sourceManager.Fetch("glibc")
	if err != nil {
		return nil, err
	}
	pkg.Source = src
	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (g *GLibCPkg) Descriptor() *build.PkgDesc {
	name := g.Name
	if name == "" {
		name = "glibc"
	}
	desc := build.Descriptor(name, g.Source.Version, build.CategoryDefault, g)
	desc.Config = g.Target + " " + g.Build + " " + g.KernelVersion
	if g.LibDir != "" {
		desc.Config += " " + g.LibDir
	}
	return desc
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
	}
	if g.Target != "" {
		args = append(args, "--host="+g.Target, "CC="+g.Target+"-gcc")
	}
	if g.Build != "" {
		args = append(args, "--build="+g.Build)
	}
	if g.Build != "" && g.Build != g.Target {
		args = append(args, "BUILD_CC=gcc")
	}
	if g.KernelVersion != "" {
		args = append(args, "--enable-kernel="+g.KernelVersion)
	}

	if err := ctx.Run(args...); err != nil {
		return err
	}

	libDir := g.LibDir
	if libDir == "" {
		if g.Target == "" {
			libDir = "/usr/lib64"
		} else {
			libDir = "/usr/lib"
		}
	}
	configparms := fmt.Sprintf(
		"printf 'slibdir=%s\\nrtlddir=%s\\nrootsbindir=/usr/bin\\n' > configparms",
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
		{"lib64", "./usr/lib64"},
	}
	if err := ctx.Run("mkdir", "-p", filepath.Join(out, "usr", "lib"), filepath.Join(out, "usr", "lib64")); err != nil {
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
