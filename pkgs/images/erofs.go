package images

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

type EroFSImagePkg struct {
	EroFSUtils build.Pkg

	PkgName    string
	PkgVersion string
	Pkgs       []build.Pkg
}

func NewEroFSImage(hostPkgs build.PkgProvider, pkgs ...build.Pkg) (*EroFSImagePkg, error) {
	erofsUtilsPkg, err := build.Require[build.Pkg](hostPkgs, "erofs-utils")
	if err != nil {
		return nil, err
	}
	return &EroFSImagePkg{
		EroFSUtils: erofsUtilsPkg,
		PkgName:    "erofs-image",
		PkgVersion: "1",
		Pkgs:       pkgs,
	}, nil
}

// Category implements [build.Pkg].
func (e *EroFSImagePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg].
func (e *EroFSImagePkg) Payloads() []build.Pkg { return e.Pkgs }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (e *EroFSImagePkg) ArtifactKind() string { return "filesystem-image" }

// Evaluate implements [build.Pkg].
func (e *EroFSImagePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(e.EroFSUtils)
	for _, pkg := range e.Pkgs {
		ctx.InstallSysroot(pkg)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	image := filepath.Join(ctx.Output(), "output.erofs.img")
	return ctx.Run("mkfs-erofs", "mkfs.erofs", "--all-root", image, "/sysroot")
}

// Name implements [build.Pkg].
func (e *EroFSImagePkg) Name() string { return e.PkgName }

// Version implements [build.Pkg].
func (e *EroFSImagePkg) Version() string { return e.PkgVersion }

var _ build.Pkg = (*EroFSImagePkg)(nil)
