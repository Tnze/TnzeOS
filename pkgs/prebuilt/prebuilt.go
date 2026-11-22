package prebuilt

import (
	"errors"

	"github.com/Tnze/TnzeOS/build"
)

var ErrNotBuilt = errors.New("Prebuilt package not built")

type PrebuiltPkg struct {
	Name, Version string
	RuntimeDeps   []build.Pkg
}

// Descriptor implements [build.Pkg].
func (p *PrebuiltPkg) Descriptor() *build.PkgDesc {
	return &build.PkgDesc{
		Name:        p.Name,
		Version:     p.Version,
		Category:    build.CategoryPrebuilt,
		RuntimeDeps: p.RuntimeDeps,
	}
}

// Evaluate implements [build.Pkg].
func (p *PrebuiltPkg) Evaluate(ctx build.BuildContext) error {
	return ErrNotBuilt
}

var _ build.Pkg = (*PrebuiltPkg)(nil)
