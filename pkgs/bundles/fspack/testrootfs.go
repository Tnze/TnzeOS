package fspack

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
)

// TestRootfsPkg is a minimal rootfs used to verify that filesystem image
// packages copy regular files and symlinks into the image.
type TestRootfsPkg struct {
	Shell     build.Pkg
	CoreUtils build.Pkg
}

// Name implements [build.Pkg].
func (p *TestRootfsPkg) Name() string { return "test-rootfs" }

// Version implements [build.Pkg].
func (p *TestRootfsPkg) Version() string { return "1" }

// Category implements [build.Pkg].
func (p *TestRootfsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Components implements [build.ComponentPkg].
func (p *TestRootfsPkg) Components() []license.Component {
	return []license.Component{license.ProjectComponent()}
}

// Evaluate implements [build.Pkg].
func (p *TestRootfsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Shell)
	ctx.InstallBuild(p.CoreUtils)

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	if err := ctx.Run("mkdir", "mkdir", "-p",
		filepath.Join(ctx.Output(), "etc"),
		filepath.Join(ctx.Output(), "usr", "bin"),
	); err != nil {
		return err
	}
	if err := ctx.Run("write-motd", "bash", "-c", "printf 'TnzeOS test rootfs\\n' > /output/etc/motd"); err != nil {
		return err
	}
	return ctx.Run("symlink", "ln", "-s", "../../etc/motd", filepath.Join(ctx.Output(), "usr", "bin", "motd"))
}

var _ build.Pkg = (*TestRootfsPkg)(nil)
