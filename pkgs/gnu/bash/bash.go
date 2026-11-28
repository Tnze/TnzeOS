package bash

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "5.3"

// https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz

// BashPkg builds GNU bash for the target platform.
type BashPkg struct {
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
	Bison     build.Pkg `dep-type:"build" dep-name:"bison"`

	// HostCC compiles the build-time helpers (CC_FOR_BUILD) and is also the
	// fallback compiler when not cross compiling.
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

	// Target is the GNU triplet of the produced binary.
	Target string
	// Build is the GNU triplet of the build machine. Set it when cross
	// compiling so that configure selects the CC_FOR_BUILD path.
	Build string
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (b *BashPkg) Descriptor() *build.PkgDesc {
	name := b.Name
	if name == "" {
		name = "bash"
	}
	desc := build.Descriptor(name, b.Source.Version, build.CategoryDefault, b)
	desc.Config = b.Target + " " + b.Build
	return desc
}

// Evaluate implements [build.Pkg].
func (b *BashPkg) Evaluate(ctx build.BuildContext) error {
	src, err := b.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--disable-nls",
	}
	if b.Target != "" {
		args = append(args, "--host="+b.Target, "CC="+b.Target+"-gcc")
	}
	if b.Build != "" {
		args = append(args, "--build="+b.Build, "CC_FOR_BUILD=gcc")
	}

	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	// Provide the POSIX shell name alongside bash.
	return ctx.Run("ln", "-sfn", "bash", filepath.Join(ctx.Output(), "usr", "bin", "sh"))
}

var _ build.Pkg = (*BashPkg)(nil)
