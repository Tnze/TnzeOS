package musl

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://musl.libc.org/releases/musl-1.2.6.tar.gz

// MuslPkg builds musl libc.
//
// musl's build writes into the source tree, so the source is mounted writable
// with WritableInputPkg.
type MuslPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg

	// CC and TargetBinUtils are the compiler and binutils used to build.
	// They are not filled by dependency resolution, so set them before
	// building, also for a native build.
	CC             build.Pkg
	TargetBinUtils build.Pkg

	// Target is the target triplet for cross builds, e.g.
	// "aarch64-linux-gnu". Empty means a native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string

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

// Name implements [build.Pkg].
func (p *MuslPkg) Name() string {
	if p.PkgName == "" {
		return "musl"
	}
	return p.PkgName
}

// Version implements [build.Pkg].
func (p *MuslPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *MuslPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *MuslPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	ctx.InstallBuild(p.CC)
	ctx.InstallBuild(p.TargetBinUtils)

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=" + p.prefix(),
		"--syslibdir=" + p.syslibdir(),
	}
	if p.Target != "" {
		args = append(args, "--target="+p.Target, "CC="+p.Target+"-gcc")
	}
	if err := ctx.Run("configure", args...); err != nil {
		return err
	}
	// musl's configure writes config.mak in the current directory and symlinks
	// the top-level Makefile, so the build must run from here, not from the
	// source directory.
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	if err := ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*MuslPkg)(nil)
