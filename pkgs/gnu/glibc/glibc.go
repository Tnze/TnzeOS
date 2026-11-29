package glibc

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "2.44"

type GLibCPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Tar       build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip      build.Pkg `dep-type:"build" dep-name:"gzip"`
	Bison     build.Pkg `dep-type:"build" dep-name:"bison"`
	Python    build.Pkg `dep-type:"build" dep-name:"python"`

	// HostCC and HostBinUtils are the host tools needed to run the build.
	HostCC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	HostBinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make         build.Pkg `dep-type:"build" dep-name:"make"`

	// CC is the (cross) compiler that produces the target libc.
	CC build.Pkg `dep-type:"build"`
	// TargetBinUtils provides the target assembler/linker.
	TargetBinUtils build.Pkg `dep-type:"build"`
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
	src, err := g.Source.Input(ctx)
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

	if err := ctx.Run("make", "CXX="); err != nil {
		return err
	}
	if err := ctx.Run("make", "install", "CXX=", "DESTDIR="+ctx.Output()); err != nil {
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
