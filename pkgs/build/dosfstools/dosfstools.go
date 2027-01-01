package dosfstools

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://github.com/dosfstools/dosfstools/releases/download/v4.2/dosfstools-4.2.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--enable-compat-symlinks",
}

// DosFSToolsPkg builds dosfstools, which provides mkfs.fat and fsck.fat.
type DosFSToolsPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *DosFSToolsPkg) Name() string { return "dosfstools" }

// Version implements [build.Pkg].
func (p *DosFSToolsPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *DosFSToolsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *DosFSToolsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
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

var _ build.Pkg = (*DosFSToolsPkg)(nil)
