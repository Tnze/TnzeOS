package rpi

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/pkgs/images"
)

// Bundle is the Raspberry Pi Zero W package set: the host package collection,
// the target package collection, and the two final filesystem image packages.
type Bundle struct {
	HostPkgs   *HostPkgs
	TargetPkgs *TargetPkgs

	BootImage   build.Pkg
	RootfsImage build.Pkg
}

// FromSource resolves all packages for the Raspberry Pi Zero W images using
// prebuilt packages for bootstrap tools and sourceManager for upstream
// sources.
func FromSource(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager) (*Bundle, error) {
	hostPkgs, err := NewHostPkgs(prebuilts, sourceManager)
	if err != nil {
		return nil, err
	}

	targetPkgs, err := NewTargetPkgs(hostPkgs, sourceManager)
	if err != nil {
		return nil, err
	}

	bootImage, err := images.NewFATImage(hostPkgs, targetPkgs.BootFiles)
	if err != nil {
		return nil, fmt.Errorf("rpi: create boot image: %w", err)
	}
	bootImage.PkgName = "rpi-zero-w-boot"

	rootfsImage, err := images.NewEroFSImage(
		hostPkgs,
		targetPkgs.KernelModules,
		targetPkgs.LibC,
		targetPkgs.LibGCC,
		targetPkgs.LibStdCXX,
		targetPkgs.S6Init,
	)
	if err != nil {
		return nil, fmt.Errorf("rpi: create rootfs image: %w", err)
	}
	rootfsImage.PkgName = "rpi-zero-w-rootfs"

	return &Bundle{
		HostPkgs:    hostPkgs,
		TargetPkgs:  targetPkgs,
		BootImage:   bootImage,
		RootfsImage: rootfsImage,
	}, nil
}

// Images returns the final filesystem image packages submitted to the executor.
func (b *Bundle) Images() []build.Pkg {
	return []build.Pkg{b.BootImage, b.RootfsImage}
}
