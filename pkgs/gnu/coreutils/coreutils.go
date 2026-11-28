package coreutils

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "9.12"

// https://ftp.gnu.org/gnu/coreutils/coreutils-9.12.tar.xz

// CoreutilsPkg builds GNU coreutils for the target platform.
type CoreutilsPkg struct {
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

	// HostCC compiles the build-time helpers (BUILD_CC) when cross compiling.
	HostCC build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	// HostBinUtils provides the host assembler/linker for HostCC.
	HostBinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	// HostMPC provides the host GMP/MPFR/MPC libraries needed by the cross
	// compiler's cc1 at runtime.
	HostMPC build.Pkg `dep-type:"build" dep-name:"mpc"`
	Make    build.Pkg `dep-type:"build" dep-name:"make"`

	// CC is the (cross) compiler that produces the target binaries.
	CC build.Pkg `dep-type:"build"`
	// TargetBinUtils provides the target assembler and linker.
	TargetBinUtils build.Pkg `dep-type:"build"`
	// LibC is needed both for compiling and at runtime.
	LibC          build.Pkg `dep-type:"sysroot,runtime"`
	KernelHeaders build.Pkg `dep-type:"sysroot"`

	// Target is the GNU triplet of the produced binaries.
	Target string
	// Build is the GNU triplet of the build machine. Set it when cross
	// compiling so that configure enables the BUILD_CC path.
	Build string
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (c *CoreutilsPkg) Descriptor() *build.PkgDesc {
	name := c.Name
	if name == "" {
		name = "coreutils"
	}
	desc := build.Descriptor(name, c.Source.Version, build.CategoryDefault, c)
	desc.Config = c.Target + " " + c.Build
	return desc
}

// Evaluate implements [build.Pkg].
func (c *CoreutilsPkg) Evaluate(ctx build.BuildContext) error {
	src, err := c.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--host=" + c.Target,
		"CC=" + c.Target + "-gcc",
		"--disable-nls",
	}
	if c.Build != "" {
		args = append(args, "--build="+c.Build)
	}
	if c.Build != "" && c.Build != c.Target {
		args = append(args, "BUILD_CC=gcc")
	}

	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*CoreutilsPkg)(nil)
