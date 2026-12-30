package rpi

import (
	"fmt"
	"iter"
	"runtime"
	"slices"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/fs"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/llvm"
)

// Bundle is the package set used by cmd/rpi to build the Raspberry Pi Zero W
// boot artifacts.
type Bundle struct {
	HostBase build.Pkg

	CMake    build.Pkg
	Ninja    build.Pkg
	Clang    build.Pkg
	Pkgconf  build.Pkg
	Perl     build.Pkg
	Flex     build.Pkg
	BC       build.Pkg
	Elfutils build.Pkg

	Cpio       build.Pkg
	DosFSTools build.Pkg
	MTools     build.Pkg

	Firmware    build.Pkg
	Kernel      *linux.KernelPkg
	KernelImage build.Pkg
	KernelDTBs  build.Pkg
	Initramfs   build.Pkg
	BootFiles   *BootFilesPkg
	BootImage   build.Pkg
}

// FromSource resolves all packages for the Raspberry Pi Zero W boot artifacts
// using prebuilt packages for bootstrap tools and sourceManager for upstream
// sources.
func FromSource(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager) (*Bundle, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: ZeroWTarget}

	hostTools, err := base.FromSource(prebuilts, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host tools: %w", err)
	}
	hostPkgs := hostTools.HostPkgs()

	var b Bundle
	b.HostBase = hostTools.Base
	b.CMake = hostTools.CMake
	b.Ninja = hostTools.Ninja
	b.Pkgconf = hostTools.Pkgconf
	b.Perl = hostTools.Perl
	b.Flex = hostTools.Flex
	b.BC = hostTools.BC
	b.Elfutils = hostTools.Elfutils
	b.Cpio = hostTools.Cpio
	b.DosFSTools = hostTools.DosFSTools
	b.MTools = hostTools.MTools

	if b.Clang, err = llvm.FromSource(hostPkgs, hostPkgs, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("rpi: resolve clang: %w", err)
	}

	kernelBase := hostTools.NewHostBase("rpi-kernel-base", b.Clang, b.Elfutils)
	linuxSrc, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch linux source: %w", err)
	}
	b.Kernel = &linux.KernelPkg{
		Source:        linuxSrc,
		Base:          kernelBase,
		Flex:          b.Flex,
		BC:            b.BC,
		Arch:          ZeroWArch,
		Defconfig:     ZeroWDefconfig,
		ConfigOptions: ZeroWConfigOptions(),
		LLVM:          true,
	}
	b.KernelImage = b.Kernel.Image()
	b.KernelDTBs = b.Kernel.DTBs()

	raspiSrc, err := sourceManager.Fetch("raspi-firmware")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch raspi-firmware source: %w", err)
	}
	b.Firmware = raspiSrc

	// TODO: replace the empty initramfs with a real /init package once the
	// initramfs init program is implemented.
	initramfs, err := fs.NewInitramfs(hostPkgs, fs.InitramfsGzip)
	if err != nil {
		return nil, fmt.Errorf("rpi: create initramfs: %w", err)
	}
	initramfs.PkgName = "rpi-zero-w-initramfs"
	b.Initramfs = initramfs

	b.BootFiles = NewZeroWBootFiles(b.Firmware, b.KernelImage, b.KernelDTBs, b.Initramfs, b.HostBase)

	bootImage, err := fs.NewFATImage(hostPkgs, b.BootFiles)
	if err != nil {
		return nil, fmt.Errorf("rpi: create boot FAT image: %w", err)
	}
	bootImage.PkgName = "rpi-zero-w-boot"
	b.BootImage = bootImage

	return &b, nil
}

// AllPkgs implements [build.PkgProvider].
func (b *Bundle) AllPkgs() iter.Seq[build.Pkg] {
	pkgs := make([]build.Pkg, 0, 19)
	for _, pkg := range []build.Pkg{
		b.HostBase,
		b.CMake,
		b.Ninja,
		b.Clang,
		b.Pkgconf,
		b.Perl,
		b.Flex,
		b.BC,
		b.Elfutils,
		b.Cpio,
		b.DosFSTools,
		b.MTools,
		b.Firmware,
		b.Kernel,
		b.KernelImage,
		b.KernelDTBs,
		b.Initramfs,
		b.BootFiles,
		b.BootImage,
	} {
		if pkg != nil {
			pkgs = append(pkgs, pkg)
		}
	}
	return slices.Values(pkgs)
}

var _ build.PkgProvider = (*Bundle)(nil)

// Images returns the filesystem image packages to build.
func (b *Bundle) Images() []build.Pkg {
	return []build.Pkg{b.BootImage}
}
