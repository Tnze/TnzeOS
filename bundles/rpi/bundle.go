package rpi

import (
	"fmt"
	"iter"
	"runtime"
	"slices"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/fs"
	"github.com/Tnze/TnzeOS/pkgs/bc"
	"github.com/Tnze/TnzeOS/pkgs/cmake"
	"github.com/Tnze/TnzeOS/pkgs/dosfstools"
	"github.com/Tnze/TnzeOS/pkgs/elfutils"
	"github.com/Tnze/TnzeOS/pkgs/flex"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/cpio"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mtools"
	"github.com/Tnze/TnzeOS/pkgs/gnu/ncurses"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/llvm"
	"github.com/Tnze/TnzeOS/pkgs/ninja"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/pkgconf"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/zlib"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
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
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}

	// Host tools removed from the bootstrap bundle are built from source for
	// the build machine.
	hostPython, err := python.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host python: %w", err)
	}
	hostZstd, err := zstd.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host zstd: %w", err)
	}
	hostZlib, err := zlib.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host zlib: %w", err)
	}
	hostNcurses, err := ncurses.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host ncurses: %w", err)
	}

	var b Bundle

	if b.CMake, err = cmake.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("rpi: resolve cmake: %w", err)
	}
	if b.Ninja, err = ninja.FromSource(
		build.MultiProvider{build.SimpleProvider{b.CMake}, prebuilts},
		prebuilts, sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("rpi: resolve ninja: %w", err)
	}
	if b.Clang, err = llvm.FromSource(
		build.MultiProvider{build.SimpleProvider{b.CMake, b.Ninja, hostPython}, prebuilts},
		build.MultiProvider{build.SimpleProvider{hostZstd, hostNcurses}, prebuilts},
		sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("rpi: resolve clang: %w", err)
	}
	if b.Pkgconf, err = pkgconf.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("rpi: resolve pkgconf: %w", err)
	}
	if b.Perl, err = perl.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("rpi: resolve perl: %w", err)
	}

	b.HostBase = newHostBase("rpi-host-base", prebuilts, hostZlib, b.Pkgconf, b.Perl)

	flexSrc, err := sourceManager.Fetch("flex")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch flex source: %w", err)
	}
	b.Flex = &flex.FlexPkg{Source: flexSrc, Base: b.HostBase}

	bcSrc, err := sourceManager.Fetch("bc")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch bc source: %w", err)
	}
	b.BC = &bc.BcPkg{Source: bcSrc, Base: b.HostBase}

	elfutilsSrc, err := sourceManager.Fetch("elfutils")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch elfutils source: %w", err)
	}
	b.Elfutils = &elfutils.ElfutilsPkg{Source: elfutilsSrc, Base: b.HostBase}

	kernelBase := newHostBase("rpi-kernel-base", prebuilts, hostZlib, b.Clang, b.Elfutils)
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

	cpioSrc, err := sourceManager.Fetch("cpio")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch cpio source: %w", err)
	}
	b.Cpio = &cpio.CpioPkg{Source: cpioSrc, Base: b.HostBase}

	dosfstoolsSrc, err := sourceManager.Fetch("dosfstools")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch dosfstools source: %w", err)
	}
	b.DosFSTools = &dosfstools.DosFSToolsPkg{Source: dosfstoolsSrc, Base: b.HostBase}

	mtoolsSrc, err := sourceManager.Fetch("mtools")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch mtools source: %w", err)
	}
	b.MTools = &mtools.MToolsPkg{Source: mtoolsSrc, Base: b.HostBase}

	hostPkgs := build.MultiProvider{
		prebuilts,
		build.SimpleProvider{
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
		},
	}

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

type hostBasePkg struct {
	name    string
	version string
	pkgs    []build.Pkg
}

func (p *hostBasePkg) Name() string                { return p.name }
func (p *hostBasePkg) Version() string             { return p.version }
func (p *hostBasePkg) Category() build.PkgCategory { return build.CategoryDefault }

func (p *hostBasePkg) Evaluate(ctx build.BuildContext) error {
	// hostBase is a meta package describing a host tool environment. Its
	// members are declared as runtime dependencies so that consumers using
	// InstallBuild(hostBase) receive the whole environment in their build
	// root; InstallBuild dependencies are not propagated through tools.
	for _, pkg := range p.pkgs {
		if pkg != nil {
			ctx.InstallSysroot(pkg)
		}
	}
	return nil
}

var _ build.Pkg = (*hostBasePkg)(nil)

// newHostBase returns a package that installs the common prebuilt host tools
// together with extra build tools built from source.
func newHostBase(name string, prebuilts *bootstrap.Bundle, extra ...build.Pkg) build.Pkg {
	pkgs := []build.Pkg{
		prebuilts.LinuxHeaders,
		prebuilts.LibC,
		prebuilts.Bash,
		prebuilts.CoreUtils,
		prebuilts.DiffUtils,
		prebuilts.FindUtils,
		prebuilts.UtilLinux,
		prebuilts.GAwk,
		prebuilts.Grep,
		prebuilts.Sed,
		prebuilts.Bison,
		prebuilts.Tar,
		prebuilts.GZip,
		prebuilts.XZ,
		prebuilts.Make,
		prebuilts.M4,
		prebuilts.BinUtils,
		prebuilts.GCC,
		prebuilts.BZip2,
	}
	pkgs = append(pkgs, extra...)
	return &hostBasePkg{name: name, version: "1", pkgs: pkgs}
}
