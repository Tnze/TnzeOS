package bootstrap

import (
	"crypto/sha3"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/Tnze/TnzeOS/build"
)

// Tarball return a [build.Pkg] that build all packages in this bootstrap bundle
// as a tarball.
//
// The compress method is detected from the ext name
func (b *Bundle) Tarball(ext string) build.Pkg {
	return &TarballPkg{
		ext:    ext,
		bundle: b,
	}
}

type TarballPkg struct {
	ext    string // .tar .tar.gz .tar.xz .tar.lz .tar.zst
	bundle *Bundle

	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`
	Bash build.Pkg `dep-type:"build" dep-name:"bash"`

	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	XZ   build.Pkg `dep-type:"build" dep-name:"xz"`
	LZip build.Pkg `dep-type:"build" dep-name:"clzip|lzip"`
	ZSTD build.Pkg `dep-type:"build" dep-name:"zstd"`
}

// Descriptor implements [build.Pkg].
func (t *TarballPkg) Descriptor() *build.PkgDesc {
	desc := &build.PkgDesc{
		Name:      "bootstrap",
		Version:   "1.0.0",
		Category:  build.CategoryDefault,
		BuildDeps: []build.Pkg{t.Tar, t.GZip, t.XZ, t.ZSTD, t.Bash},
		InputDeps: slices.Collect(t.bundle.AllPkgs()),
	}
	// The descriptor is built by hand, so the compression extension is not
	// picked up by reflection; hash it into ExtraConfig manually.
	desc.ExtraConfig = sha3.New256()
	build.HashString(desc.ExtraConfig, t.ext)
	return desc
}

// Evaluate implements [build.Pkg].
func (t *TarballPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	cmd := []string{"tar", "-caf", filepath.Join(ctx.Output(), "bootstrap"+t.ext)}
	lastDir := "/build"
	pkgSet := make(map[string]struct{})
	for pkg := range t.bundle.AllPkgs() {
		path := build.OutputPath(pkg)
		if _, ok := pkgSet[path]; ok {
			return fmt.Errorf("duplicate packages in bootstrap bundle: %s", pkg.Descriptor().Name)
		} else {
			pkgSet[path] = struct{}{}
		}
		path, err := ctx.Input(path)
		if err != nil {
			return fmt.Errorf("cannot input package %s: %w", pkg.Descriptor().Name, err)
		}

		if dir := filepath.Dir(path); lastDir != dir {
			cmd = append(cmd, "-C", dir)
			lastDir = dir
		}
		cmd = append(cmd, filepath.Base(path))
	}

	return ctx.Run(cmd...)
}
