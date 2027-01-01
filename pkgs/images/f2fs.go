package images

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

const f2fsImageSize = "1G"

type F2FSImagePkg struct {
	CoreUtils build.Pkg
	F2FSUtils build.Pkg

	PkgName    string
	PkgVersion string
	Pkgs       []build.Pkg
}

func NewF2FSImage(hostPkgs build.PkgProvider, pkgs ...build.Pkg) (*F2FSImagePkg, error) {
	coreutilsPkg, err := build.Require[build.Pkg](hostPkgs, "coreutils")
	if err != nil {
		return nil, err
	}
	f2fsToolsPkg, err := build.Require[build.Pkg](hostPkgs, "f2fs-tools")
	if err != nil {
		return nil, err
	}
	return &F2FSImagePkg{
		CoreUtils:  coreutilsPkg,
		F2FSUtils:  f2fsToolsPkg,
		PkgName:    "f2fs-image",
		PkgVersion: "1",
		Pkgs:       pkgs,
	}, nil
}

// Category implements [build.Pkg].
func (f *F2FSImagePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg].
func (f *F2FSImagePkg) Payloads() []build.Pkg { return f.Pkgs }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (f *F2FSImagePkg) ArtifactKind() string { return "filesystem-image" }

// Evaluate implements [build.Pkg].
func (f *F2FSImagePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(f.CoreUtils)
	ctx.InstallBuild(f.F2FSUtils)
	for _, pkg := range f.Pkgs {
		ctx.InstallSysroot(pkg)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	image := filepath.Join(ctx.Output(), "output.f2fs.img")
	if err := ctx.Run("truncate", "truncate", "-s", f2fsImageSize, image); err != nil {
		return err
	}
	if err := ctx.Run("mkfs-f2fs", "mkfs.f2fs", "-f", "-t", "0", image); err != nil {
		return err
	}
	return ctx.Run("sload-f2fs", "sload.f2fs", "-f", "/sysroot", image)
}

// Name implements [build.Pkg].
func (f *F2FSImagePkg) Name() string { return f.PkgName }

// Version implements [build.Pkg].
func (f *F2FSImagePkg) Version() string { return f.PkgVersion }

var _ build.Pkg = (*F2FSImagePkg)(nil)
