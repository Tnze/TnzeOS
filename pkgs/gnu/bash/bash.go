package bash

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "5.3"

// https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--disable-nls",
	// Use the libc allocator. Bash's bundled malloc fails to initialize under
	// musl, because its configure does not detect malloc there.
	"--without-bash-malloc",
}

// BashPkg builds GNU bash for the target platform.
type BashPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// CC is the (cross) compiler that produces the target binaries.
	CC build.Pkg `dep-type:"build"`
	// TargetBinUtils provides the target assembler and linker.
	TargetBinUtils build.Pkg `dep-type:"build"`
	// BuildCC is the host compiler used for build-time helper programs such as
	// mksignames. It is required when Build is set, because the base bundle only
	// provides the cross compiler. Leave it nil for a native build.
	BuildCC build.Pkg `dep-type:"build"`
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
	desc.Config = b.Target + " " + b.Build + "\x00" + autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (b *BashPkg) Evaluate(ctx build.BuildContext) error {
	if b.Build != "" && b.BuildCC == nil {
		return fmt.Errorf("bash: Build is %q but BuildCC is not set", b.Build)
	}
	src, err := b.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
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
