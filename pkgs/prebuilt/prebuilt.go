package prebuilt

import (
	"github.com/Tnze/TnzeOS/build"
)

type ErrNotBuilt struct {
	Pkg *PrebuiltPkg
}

func (e ErrNotBuilt) Error() string {
	return "Prebuilt package not prebuilt: " + build.OutputPath(e.Pkg)
}

type PrebuiltPkg struct {
	Name, Version, Hash string
	RuntimeDeps         []build.Pkg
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
	return ErrNotBuilt{p}
}

var _ build.Pkg = (*PrebuiltPkg)(nil)

type PrebuiltCCPkg struct {
	PrebuiltPkg
	CCName string
}

func (p *PrebuiltCCPkg) CC() string {
	return p.CCName
}
