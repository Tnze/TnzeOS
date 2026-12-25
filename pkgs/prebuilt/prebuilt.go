package prebuilt

import (
	"github.com/Tnze/TnzeOS/build"
)

type ErrNotBuilt struct {
	Pkg *PrebuiltPkg
}

func (e ErrNotBuilt) Error() string {
	return "prebuilt package not prebuilt: " + e.Pkg.PkgName + "-" + e.Pkg.PkgVersion
}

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
// runtime dependencies still form part of the build/sysroot dependency sets of
// packages that use them.
func (p *PrebuiltPkg) Evaluate(ctx build.BuildContext) error {
	for _, dep := range p.RuntimeDeps {
		ctx.InstallBuild(dep)
		ctx.InstallSysroot(dep)
	}
	return nil
}

var _ build.Pkg = (*PrebuiltPkg)(nil)
