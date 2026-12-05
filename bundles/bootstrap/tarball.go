package bootstrap

import (
	"fmt"
	"path/filepath"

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
	GZip build.Pkg
	XZ   build.Pkg
	LZip build.Pkg
	ZSTD build.Pkg
}

// Descriptor implements [build.Pkg].
func (t *TarballPkg) Descriptor() *build.PkgDesc {
	panic("unimplemented")
}

// Evaluate implements [build.Pkg].
func (t *TarballPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	cmd := []string{"tar", "-caf", filepath.Join(ctx.Output(), "bootstrap"+t.ext)}
	lastDir := "/build"
	for pkg := range t.bundle.All() {
		path, err := ctx.Input(build.OutputPath(pkg))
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
