package images

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

type BtrFSImagePkg struct {
	BtrFSUtils build.Pkg

	PkgName    string
	PkgVersion string
	Pkgs       []build.Pkg
}

func NewBtrFSImage(hostPkgs build.PkgProvider, pkgs ...build.Pkg) (*BtrFSImagePkg, error) {
	btrfsUtilsPkg, err := build.Require[build.Pkg](hostPkgs, "btrfs-utils")
	if err != nil {
		return nil, err
	}
	return &BtrFSImagePkg{
		BtrFSUtils: btrfsUtilsPkg,
		PkgName:    "btrfs-image",
		PkgVersion: "1",
		Pkgs:       pkgs,
	}, nil
}

// Category implements [build.Pkg].
func (b *BtrFSImagePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg].
func (b *BtrFSImagePkg) Payloads() []build.Pkg { return b.Pkgs }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (b *BtrFSImagePkg) ArtifactKind() string { return "filesystem-image" }

// Evaluate implements [build.Pkg].
func (b *BtrFSImagePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(b.BtrFSUtils)
	for _, pkg := range b.Pkgs {
		ctx.InstallSysroot(pkg)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	image := filepath.Join(ctx.Output(), "output.btrfs.img")
	return ctx.Run("mkfs-btrfs", "mkfs.btrfs", "--rootdir", "/sysroot", image)
}

// Name implements [build.Pkg].
func (b *BtrFSImagePkg) Name() string { return b.PkgName }

// Version implements [build.Pkg].
func (b *BtrFSImagePkg) Version() string { return b.PkgVersion }

var _ build.Pkg = (*BtrFSImagePkg)(nil)
