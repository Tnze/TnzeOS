package source

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

type SourcePkg struct {
	PkgName, PkgVersion string
	Path                string
	Hash                [32]byte

	Tar   build.Pkg
	GZip  build.Pkg
	XZ    build.Pkg
	LZip  build.Pkg
	BZip2 build.Pkg
	ZSTD  build.Pkg
}

// Name implements [build.Pkg].
func (s *SourcePkg) Name() string { return s.PkgName + "-src" }

// Version implements [build.Pkg].
func (s *SourcePkg) Version() string { return s.PkgVersion }

// Category implements [build.Pkg].
func (s *SourcePkg) Category() build.PkgCategory { return build.CategorySourceCode }

// Evaluate implements [build.Pkg].
func (s *SourcePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(s.Tar)
	ctx.InstallBuild(s.GZip)
	ctx.InstallBuild(s.XZ)
	ctx.InstallBuild(s.LZip)
	ctx.InstallBuild(s.BZip2)
	ctx.InstallBuild(s.ZSTD)

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	path, err := ctx.InputFile(s.Path, filepath.Base(s.Path))
	if err != nil {
		return err
	}
	return ctx.Run("extract", "tar", "xvf", path, "-C", ctx.Output(), "--strip-components=1")
}

var _ build.Pkg = (*SourcePkg)(nil)
