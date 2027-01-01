package flex

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://github.com/westes/flex/releases/download/v2.6.4/flex-2.6.4.tar.lz

var configureArgs = []string{"--prefix=/usr"}

// FlexPkg builds flex for the host platform.
type FlexPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *FlexPkg) Name() string { return "flex" }

// Version implements [build.Pkg].
func (p *FlexPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *FlexPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *FlexPkg) Evaluate(ctx build.BuildContext) error {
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

var _ build.Pkg = (*FlexPkg)(nil)
