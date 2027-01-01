package images

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

const ext4ImageSize = "1G"

type Ext4ImagePkg struct {
	CoreUtils build.Pkg
	E2FSUtils build.Pkg

	PkgName    string
	PkgVersion string
	Pkgs       []build.Pkg
}

func NewExt4Image(hostPkgs build.PkgProvider, pkgs ...build.Pkg) (*Ext4ImagePkg, error) {
	coreutilsPkg, err := build.Require[build.Pkg](hostPkgs, "coreutils")
	if err != nil {
		return nil, err
	}
	e2fsProgsPkg, err := build.Require[build.Pkg](hostPkgs, "e2fsprogs")
	if err != nil {
		return nil, err
	}
	return &Ext4ImagePkg{
		CoreUtils:  coreutilsPkg,
		E2FSUtils:  e2fsProgsPkg,
		PkgName:    "ext4-image",
		PkgVersion: "1",
		Pkgs:       pkgs,
	}, nil
}

// Category implements [build.Pkg].
func (e *Ext4ImagePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg].
func (e *Ext4ImagePkg) Payloads() []build.Pkg { return e.Pkgs }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (e *Ext4ImagePkg) ArtifactKind() string { return "filesystem-image" }

// Evaluate implements [build.Pkg].
func (e *Ext4ImagePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(e.CoreUtils)
	ctx.InstallBuild(e.E2FSUtils)
	for _, pkg := range e.Pkgs {
		ctx.InstallSysroot(pkg)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	image := filepath.Join(ctx.Output(), "output.ext4.img")
	if err := ctx.Run("truncate", "truncate", "-s", ext4ImageSize, image); err != nil {
		return err
	}
	return ctx.Run("mkfs-ext4", "mkfs.ext4", "-F", "-d", "/sysroot", "-E", "root_owner=0:0", image)
}

// Name implements [build.Pkg].
func (e *Ext4ImagePkg) Name() string { return e.PkgName }

// Version implements [build.Pkg].
func (e *Ext4ImagePkg) Version() string { return e.PkgVersion }

var _ build.Pkg = (*Ext4ImagePkg)(nil)
