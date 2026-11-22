package source

import "github.com/Tnze/TnzeOS/build"

type SourcePkg struct {
	Name, Version, Path string

	// Required
	Tar build.Pkg `dep-type:"build" dep-name:"tar"`

	// Optional
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	LZip build.Pkg `dep-type:"build" dep-name:"lzip"`
	XZ   build.Pkg `dep-type:"build" dep-name:"xz"`
}

// Descriptor implements [build.Pkg].
func (s *SourcePkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(s.Name, s.Version, build.CategorySourceCode, s)
}

// Evaluate implements [build.Pkg].
func (s *SourcePkg) Evaluate(ctx build.BuildContext) error {
	path, err := ctx.Input(s.Path)
	if err != nil {
		return err
	}
	err = ctx.Run("tar", "xvf", path, "-C", ctx.Output())
	if err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*SourcePkg)(nil)
