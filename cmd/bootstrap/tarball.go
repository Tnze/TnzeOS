package main

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/compliance"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

type TarballPkg struct {
	filename string // *.tar.gz
	bundle   *bootstrap.Bundle

	Tar  build.Pkg
	Bash build.Pkg

	GZip build.Pkg
}

// Name implements [build.Pkg].
func (t *TarballPkg) Name() string { return "bootstrap" }

// Version implements [build.Pkg].
func (t *TarballPkg) Version() string { return "1.0.0" }

// Category implements [build.Pkg].
func (t *TarballPkg) Category() build.PkgCategory { return build.CategoryDefault }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (t *TarballPkg) ArtifactKind() string { return "bootstrap" }

// LegalSidecar implements [compliance.LegalSidecarPkg]. The SBOM and license
// files are placed next to bootstrap.tar.gz rather than packed into it.
func (t *TarballPkg) LegalSidecar() bool { return true }

// Evaluate implements [build.Pkg].
func (t *TarballPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(t.Tar)
	ctx.InstallBuild(t.Bash)
	ctx.InstallBuild(t.GZip)

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	cmd := []string{"tar", "-caf", filepath.Join(ctx.Output(), t.filename)}
	lastDir := "/build"
	pkgSet := make(map[string]struct{})
	for pkg := range t.bundle.AllPkgs() {
		// Mount each package under a hash-free <name>-<version> so the
		// archive members match the prebuilts directory naming; the bundle
		// must not contain two packages that would collide there.
		name := pkg.Name() + "-" + pkg.Version()
		if _, ok := pkgSet[name]; ok {
			return fmt.Errorf("duplicate packages in bootstrap bundle: %s", pkg.Name())
		}
		pkgSet[name] = struct{}{}

		path, err := ctx.InputPkg(pkg, name)
		if err != nil {
			return fmt.Errorf("cannot input package %s: %w", pkg.Name(), err)
		}

		if dir := filepath.Dir(path); lastDir != dir {
			cmd = append(cmd, "-C", dir)
			lastDir = dir
		}
		cmd = append(cmd, filepath.Base(path))
	}

	return ctx.Run("pack-bundle", cmd...)
}

var (
	_ build.Pkg                  = (*TarballPkg)(nil)
	_ compliance.ArtifactKindPkg = (*TarballPkg)(nil)
	_ compliance.LegalSidecarPkg = (*TarballPkg)(nil)
)
