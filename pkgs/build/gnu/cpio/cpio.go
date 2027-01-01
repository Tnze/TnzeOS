package cpio

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://ftp.gnu.org/gnu/cpio/cpio-2.15.tar.bz2

var configureArgs = []string{
	"--prefix=/usr",
	"--disable-nls",
}

// CpioPkg builds GNU cpio for the host platform.
type CpioPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *CpioPkg) Name() string { return "cpio" }

// Version implements [build.Pkg].
func (p *CpioPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *CpioPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *CpioPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	// cpio 2.15 still declares function pointers with empty parameter lists
	// such as `extern int (*xstat) ();`. GCC 16 defaults to C23 where `()`
	// means `(void)`, so build it as C17.
	ctx.SetEnv("CFLAGS", "-std=gnu17")
	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	if err := ctx.Run("configure", append([]string{filepath.Join(src, "configure")}, configureArgs...)...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*CpioPkg)(nil)
