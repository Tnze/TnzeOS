package prebuilt

import (
	"github.com/Tnze/TnzeOS/build"
)

type PrebuiltPkg struct {
	PkgName, PkgVersion string
	RuntimeDeps         []build.Pkg
}

// Name implements [build.Pkg].
func (p *PrebuiltPkg) Name() string { return p.PkgName }

// Version implements [build.Pkg].
func (p *PrebuiltPkg) Version() string { return p.PkgVersion }

// Category implements [build.Pkg].
func (p *PrebuiltPkg) Category() build.PkgCategory { return build.CategoryPrebuilt }

// Evaluate implements [build.Pkg].
//
// Prebuilt packages are external outputs: they have no build steps, but their
// runtime dependencies are declared with InstallSysroot. When the prebuilt is
// used as an InstallBuild tool, the executor mounts this runtime closure in the
// build root as well.
func (p *PrebuiltPkg) Evaluate(ctx build.BuildContext) error {
	for _, dep := range p.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}
	return nil
}

var _ build.Pkg = (*PrebuiltPkg)(nil)
