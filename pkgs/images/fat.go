package images

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

const (
	defaultFATImageSize  = "64M"
	defaultFATVolumeName = "BOOT"
)

// FATImagePkg builds a FAT32 image containing the files of its Pkgs. The
// packages are installed into /sysroot and copied into the image root, so a
// boot partition can be assembled from ordinary packages and a boot-files
// package.
type FATImagePkg struct {
	Bash       build.Pkg
	CoreUtils  build.Pkg
	DosFSTools build.Pkg
	MTools     build.Pkg

	Size  string
	Label string

	PkgName    string
	PkgVersion string
	Pkgs       []build.Pkg
}

func NewFATImage(hostPkgs build.PkgProvider, pkgs ...build.Pkg) (*FATImagePkg, error) {
	bashPkg, err := build.Require[build.Pkg](hostPkgs, "bash")
	if err != nil {
		return nil, err
	}
	coreutilsPkg, err := build.Require[build.Pkg](hostPkgs, "coreutils")
	if err != nil {
		return nil, err
	}
	dosfstoolsPkg, err := build.Require[build.Pkg](hostPkgs, "dosfstools")
	if err != nil {
		return nil, err
	}
	mtoolsPkg, err := build.Require[build.Pkg](hostPkgs, "mtools")
	if err != nil {
		return nil, err
	}
	return &FATImagePkg{
		Bash:       bashPkg,
		CoreUtils:  coreutilsPkg,
		DosFSTools: dosfstoolsPkg,
		MTools:     mtoolsPkg,
		Size:       defaultFATImageSize,
		Label:      defaultFATVolumeName,
		PkgName:    "fat-image",
		PkgVersion: "1",
		Pkgs:       pkgs,
	}, nil
}

// Category implements [build.Pkg].
func (f *FATImagePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg].
func (f *FATImagePkg) Payloads() []build.Pkg { return f.Pkgs }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (f *FATImagePkg) ArtifactKind() string { return "filesystem-image" }

// Evaluate implements [build.Pkg].
func (f *FATImagePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(f.Bash)
	ctx.InstallBuild(f.CoreUtils)
	ctx.InstallBuild(f.DosFSTools)
	ctx.InstallBuild(f.MTools)
	for _, pkg := range f.Pkgs {
		ctx.InstallSysroot(pkg)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	size := f.Size
	if size == "" {
		size = defaultFATImageSize
	}
	label := f.Label
	if label == "" {
		label = defaultFATVolumeName
	}

	image := filepath.Join(ctx.Output(), "output.vfat.img")
	if err := ctx.Run("truncate", "truncate", "-s", size, image); err != nil {
		return err
	}
	if err := ctx.Run("mkfs-fat", "mkfs.fat", "-F", "32", "-n", label, image); err != nil {
		return err
	}

	// mcopy needs one source argument per entry, and the entries of /sysroot
	// are only known at execution time, so use a small script for the glob.
	script, err := ctx.InputString(`#!/bin/sh
set -eu
for entry in /sysroot/*; do
	[ -e "$entry" ] || continue
	mcopy -i "$1" -s "$entry" ::
done
`, "copy-boot-files.sh")
	if err != nil {
		return err
	}
	return ctx.Run("mcopy", "sh", script, image)
}

// Name implements [build.Pkg].
func (f *FATImagePkg) Name() string { return f.PkgName }

// Version implements [build.Pkg].
func (f *FATImagePkg) Version() string { return f.PkgVersion }

var _ build.Pkg = (*FATImagePkg)(nil)
