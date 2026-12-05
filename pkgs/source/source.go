package source

import "github.com/Tnze/TnzeOS/build"

type SourcePkg struct {
	Name, Version string
	Path          string
	Hash          [32]byte

	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	XZ   build.Pkg `dep-type:"build" dep-name:"xz"`
	LZip build.Pkg // `dep-type:"build" dep-name:"clzip"`
	ZSTD build.Pkg `dep-type:"build" dep-name:"zstd"`
}

// Descriptor implements [build.Pkg].
func (s *SourcePkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(s.Name, s.Version, build.CategorySourceCode, s)
}

// Input exposes the extracted source tree in the build container and returns
// its path. Source trees are ordinary input dependencies, so packages decide
// how to access them through [build.BuildContext.Input].
func (s *SourcePkg) Input(ctx build.BuildContext) (string, error) {
	return ctx.Input(build.OutputPath(s))
}

// Evaluate implements [build.Pkg].
func (s *SourcePkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	path, err := ctx.Input(s.Path)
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
