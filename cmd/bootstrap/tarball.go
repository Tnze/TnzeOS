package main

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
)

type TarballPkg struct {
	filename string // *.tar .tar.gz .tar.xz .tar.lz .tar.zst
	bundle   *bootstrap.Bundle

	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`
	Bash build.Pkg `dep-type:"build" dep-name:"bash"`

	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	XZ   build.Pkg `dep-type:"build" dep-name:"xz"`
	LZip build.Pkg `dep-type:"build" dep-name:"clzip|lzip"`
	ZSTD build.Pkg `dep-type:"build" dep-name:"zstd"`
}

// Name implements [build.Pkg].
func (t *TarballPkg) Name() string { return "bootstrap" }

// Version implements [build.Pkg].
func (t *TarballPkg) Version() string { return "1.0.0" }

// Category implements [build.Pkg].
func (t *TarballPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (t *TarballPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(t.Tar)
	ctx.InstallBuild(t.Bash)
	ctx.InstallBuild(t.GZip)
	ctx.InstallBuild(t.XZ)
	ctx.InstallBuild(t.LZip)
	ctx.InstallBuild(t.ZSTD)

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

var _ build.Pkg = (*TarballPkg)(nil)
