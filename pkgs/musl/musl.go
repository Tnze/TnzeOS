package musl

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://musl.libc.org/releases/musl-1.2.6.tar.gz

// MuslPkg builds musl libc.
//
// musl builds in the source tree, so the read-only source is copied to a
// writable directory before running configure and make.
type MuslPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// CC and TargetBinUtils are the compiler and binutils used to build. They
	// have no dep-name tag, so [build.FillDeps] cannot fill them and rejects
	// nil fields: set them before calling it, also for a native build.
	CC             build.Pkg `dep-type:"build"`
	TargetBinUtils build.Pkg `dep-type:"build"`

	// Target is the target triplet for cross builds, e.g.
	// "aarch64-linux-gnu". Empty means a native build.
	Target string
	// Name overrides the package name used in the output path.
	Name string

	// Prefix is the installation prefix. It defaults to /usr.
	Prefix string
	// Syslibdir is where the dynamic linker is installed. It defaults to
	// /lib.
	Syslibdir string
}

func (p *MuslPkg) prefix() string {
	if p.Prefix == "" {
		return "/usr"
	}
	return p.Prefix
}

func (p *MuslPkg) syslibdir() string {
	if p.Syslibdir == "" {
		return "/lib"
	}
	return p.Syslibdir
}

// Descriptor implements [build.Pkg].
func (p *MuslPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "musl"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	// Target and Name are struct fields and are hashed automatically; the
	// configure flags are built from the resolved prefix/syslibdir, whose
	// defaults are not visible to the reflection, so they are hashed by hand.
	autoconf.Config(desc.ExtraConfig, []string{
		"--prefix=" + p.prefix(),
		"--syslibdir=" + p.syslibdir(),
	}, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *MuslPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source), "source")
	if err != nil {
		return err
	}

	// The source mount at /build/source is read-only; musl builds in the
	// source tree, so work on a writable copy. The copy name must not be
	// "source", which the mount already occupies.
	const workSrc = "src"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	autoconf.Setup(ctx)
	args := []string{
		filepath.Join(workSrc, "configure"),
		"--prefix=" + p.prefix(),
		"--syslibdir=" + p.syslibdir(),
	}
	if p.Target != "" {
		args = append(args, "--target="+p.Target, "CC="+p.Target+"-gcc")
	}
	if err := ctx.Run(args...); err != nil {
		return err
	}
	// musl's configure writes config.mak in the current directory and symlinks
	// the top-level Makefile, so the build must run from here, not from workSrc.
	if err := ctx.Run("make"); err != nil {
		return err
	}
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*MuslPkg)(nil)
