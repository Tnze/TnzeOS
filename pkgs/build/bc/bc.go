package bc

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://ftp.gnu.org/gnu/bc/bc-1.08.2.tar.gz

var (
	configureArgs = []string{"--prefix=/usr"}
	// The out-of-tree build wants to regenerate the pre-built .info files,
	// which needs makeinfo and writes to the read-only source tree. Leave the
	// shipped .info files alone.
	makeArgs = []string{"MAKEINFO=true"}
)

// BcPkg builds GNU bc for the host platform.
type BcPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// Name implements [build.Pkg].
func (p *BcPkg) Name() string { return "bc" }

// Version implements [build.Pkg].
func (p *BcPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *BcPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *BcPkg) Evaluate(ctx build.BuildContext) error {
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
	if err := ctx.Run("make", append([]string{"make"}, makeArgs...)...); err != nil {
		return err
	}
	return ctx.Run("make-install", append(append([]string{"make"}, makeArgs...), "install", "DESTDIR="+ctx.Output())...)
}

var _ build.Pkg = (*BcPkg)(nil)
