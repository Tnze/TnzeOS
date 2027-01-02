package rpi

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/linux"
	"github.com/Tnze/TnzeOS/pkgs/bundles/base"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/pkgs/images"
)

// Bundle is the Raspberry Pi package set for one image variant: the host
// package collection, the target package collection, and the two final
// filesystem image packages.
type Bundle struct {
	Variant     string
	HostPkgs    *HostPkgs
	TargetPkgs  *TargetPkgs
	BootImage   build.Pkg
	RootfsImage build.Pkg
}

// FromSource resolves all packages for the requested Raspberry Pi image
// variant (VariantARMHF or VariantARM64) using prebuilt packages for bootstrap
// tools and sourceManager for upstream sources.
func FromSource(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager, variant string) (*Bundle, error) {
	variant, err := normalizeVariant(variant)
	if err != nil {
		return nil, err
	}

	baseHostTools, err := base.FromSource(prebuilts, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host tools: %w", err)
	}

	linuxHeaders, err := linux.HeadersFromSource(build.MultiProvider{prebuilts, baseHostTools}, sourceManager)
	if err != nil {
		return nil, err
	}
	linuxHeaders.Arch = variantKernelArch(variant)

	hostPkgs, err := NewHostPkgs(prebuilts, baseHostTools, linuxHeaders, sourceManager, variant)
	if err != nil {
		return nil, err
	}

	targetPkgs, err := NewTargetPkgs(hostPkgs, linuxHeaders, sourceManager, variant)
	if err != nil {
		return nil, err
	}

	bootImage, err := images.NewFATImage(hostPkgs, targetPkgs.BootFiles)
	if err != nil {
		return nil, fmt.Errorf("rpi: create boot image: %w", err)
	}
	bootImage.PkgName = variantPkgName(variant, "boot")
	bootImage.Size = bootImageSize

	rootfsPkgs := make([]build.Pkg, 0, len(targetPkgs.Kernels)+4)
	for _, k := range targetPkgs.Kernels {
		rootfsPkgs = append(rootfsPkgs, k.Modules)
	}
	rootfsPkgs = append(rootfsPkgs,
		targetPkgs.LibC,
		targetPkgs.LibGCC,
		targetPkgs.LibStdCXX,
		targetPkgs.S6Init,
	)
	rootfsImage, err := images.NewEroFSImage(hostPkgs, rootfsPkgs...)
	if err != nil {
		return nil, fmt.Errorf("rpi: create rootfs image: %w", err)
	}
	rootfsImage.PkgName = variantPkgName(variant, "rootfs")

	return &Bundle{
		Variant:     variant,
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

func variantPkgName(variant, suffix string) string {
	return "rpi-" + variant + "-" + suffix
}
