package source

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

type SourcePkg struct {
	Name, Version string
	Path          string `hash:"-"`
	Hash          [32]byte

	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	XZ   build.Pkg `dep-type:"build" dep-name:"xz"`
	LZip build.Pkg `dep-type:"build" dep-name:"clzip|lzip"`
	ZSTD build.Pkg `dep-type:"build" dep-name:"zstd"`
}

// Descriptor implements [build.Pkg].
func (s *SourcePkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(s.Name, s.Version, build.CategorySourceCode, s)
}

// Evaluate implements [build.Pkg].
func (s *SourcePkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	path, err := ctx.Input(s.Path, filepath.Base(s.Path))
	if err != nil {
		return err
	}
	err = ctx.Run("tar", "xvf", path, "-C", ctx.Output(), "--strip-components=1")
	if err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*SourcePkg)(nil)
