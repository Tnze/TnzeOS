package base

import (
	"reflect"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

type Bundle struct {
	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	Bash build.Pkg `dep-type:"runtime" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"runtime" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"runtime" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"runtime" dep-name:"sed"`

	BinUtils  build.Pkg `dep-type:"runtime" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"runtime" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"runtime" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"runtime" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"runtime" dep-name:"util-linux"`

	CC     build.Pkg `dep-type:"runtime" dep-name:"gcc|clang"`
	Make   build.Pkg `dep-type:"runtime" dep-name:"make"`
	M4     build.Pkg `dep-type:"runtime" dep-name:"m4"`
	Bison  build.Pkg `dep-type:"runtime" dep-name:"bison"`
	Python build.Pkg `dep-type:"runtime" dep-name:"python"`
}

// Descriptor implements [build.Pkg].
func (b *Bundle) Descriptor() *build.PkgDesc {
	return build.Descriptor("base", "1.0.0", build.CategoryDefault, b)
}

// Evaluate implements [build.Pkg].
func (b *Bundle) Evaluate(ctx build.BuildContext) error {
	return nil
}

// Provide implements [build.PkgProvider].
func (b *Bundle) Provide(name string) (build.Pkg, error) {
	for _, pkg := range reflect.ValueOf(b).Elem().Fields() {
		v, ok := reflect.TypeAssert[build.Pkg](pkg)
		if !ok {
			continue
		}

		if v.Descriptor().Name == name {
			return v, nil
		}
	}
	return nil, build.ErrPkgNotFound()
}

var _ build.PkgProvider = (*Bundle)(nil)
var _ build.Pkg = (*Bundle)(nil)

func FromSource(hostPkgs build.PkgProvider, source *source.SourceManager) (*Bundle, error) {
	var bundle Bundle
	if err := build.FillDeps(hostPkgs, nil, source); err != nil {
		return nil, err
	}
	return &bundle, nil
}
