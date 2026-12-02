package coreutils

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "9.12"

// https://ftp.gnu.org/gnu/coreutils/coreutils-9.12.tar.xz

// HostPkg builds GNU coreutils for the host platform.
type HostPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

var hostConfigureArgs = []string{"--prefix=/usr", "--disable-nls"}

// Descriptor implements [build.Pkg].
func (c *HostPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("coreutils", c.Source.Version, build.CategoryDefault, c)
	desc.Config = autoconf.Config(hostConfigureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (c *HostPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, c.Source, hostConfigureArgs, nil)
}

var _ build.Pkg = (*HostPkg)(nil)

// CoreutilsPkg builds GNU coreutils for the target platform.
type CoreutilsPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// CC is the (cross) compiler that produces the target binaries.
	CC build.Pkg `dep-type:"build"`
	// TargetBinUtils provides the target assembler and linker.
	TargetBinUtils build.Pkg `dep-type:"build"`
	// BuildCC is the host compiler used for build-time helper programs. It is
	// required when Build differs from Target, because the base bundle only
	// provides the cross compiler. Leave it nil for a native build.
	BuildCC build.Pkg `dep-type:"build"`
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
	if c.Build != "" && c.Build != c.Target && c.BuildCC == nil {
		return fmt.Errorf("coreutils: Build is %q and Target is %q but BuildCC is not set", c.Build, c.Target)
	}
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
