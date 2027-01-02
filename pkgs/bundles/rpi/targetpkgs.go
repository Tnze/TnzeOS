package rpi

import (
	"fmt"
	"iter"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/build/linux"
	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
	"github.com/Tnze/TnzeOS/pkgs/bundles/s6init"
	"github.com/Tnze/TnzeOS/pkgs/images"
)

// TargetPkgs is the set of target-side packages for the Raspberry Pi Zero W.
// Packages that produce target code are built for ZeroWTarget; board content
// packages such as the initramfs and the boot file tree also belong here.
type TargetPkgs struct {
	Firmware      build.Pkg
	Kernel        *linux.KernelPkg
	KernelImage   build.Pkg
	KernelDTBs    build.Pkg
	KernelModules build.Pkg
	Initramfs     build.Pkg
	BootFiles     *BootFilesPkg

	LinuxHeaders build.Pkg
	LibC         build.Pkg
	LibGCC       build.Pkg
	LibStdCXX    build.Pkg
	S6Init       *s6init.S6InitBundle
}

// NewTargetPkgs resolves the Raspberry Pi Zero W target packages using hostPkgs
// as build tools.
func NewTargetPkgs(hostPkgs *HostPkgs, sourceManager *source.SourceManager) (*TargetPkgs, error) {
	kernelBase := hostPkgs.NewHostBase("rpi-kernel-base", hostPkgs.Clang, hostPkgs.Elfutils, hostPkgs.OpenSSL)
	linuxSrc, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch linux source: %w", err)
	}
	kernel := &linux.KernelPkg{
		Source:        linuxSrc,
		Base:          kernelBase,
		Flex:          hostPkgs.Flex,
		BC:            hostPkgs.BC,
		Arch:          ZeroWArch,
		Defconfig:     ZeroWDefconfig,
		ConfigOptions: ZeroWConfigOptions(),
		LLVM:          true,
	}
	targetPkgs := &TargetPkgs{
		Kernel:        kernel,
		KernelImage:   kernel.Image(),
		KernelDTBs:    kernel.DTBs(),
		KernelModules: kernel.Modules(),
	}

	raspiSrc, err := sourceManager.Fetch("raspi-firmware")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch raspi-firmware source: %w", err)
	}
	targetPkgs.Firmware = raspiSrc

	// TODO: replace the empty initramfs with a real /init package once the
	// initramfs init program is implemented.
	initramfs, err := images.NewInitramfs(hostPkgs, images.InitramfsGzip)
	if err != nil {
		return nil, fmt.Errorf("rpi: create initramfs: %w", err)
	}
	initramfs.PkgName = "rpi-zero-w-initramfs"
	targetPkgs.Initramfs = initramfs

	coreutils, err := build.Require[build.Pkg](hostPkgs, "coreutils")
	if err != nil {
		return nil, fmt.Errorf("rpi: find coreutils for boot files: %w", err)
	}
	targetPkgs.BootFiles = NewZeroWBootFiles(
		targetPkgs.Firmware,
		targetPkgs.KernelImage,
		targetPkgs.KernelDTBs,
		targetPkgs.Initramfs,
		coreutils,
	)

	headers, err := linux.FromSource(hostPkgs, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve linux headers: %w", err)
	}
	headers.Arch = ZeroWArch
	targetPkgs.LinuxHeaders = headers

	hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
	crossTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: hostTriplet, Target: ZeroWTarget}
	targetTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: ZeroWTarget, Target: ZeroWTarget}
	clangPkg, ok := hostPkgs.Clang.(*llvm.ClangPkg)
	if !ok {
		return nil, fmt.Errorf("rpi: clang toolchain is %T, want *llvm.ClangPkg", hostPkgs.Clang)
	}

	// Build the cross GCC toolchain. gcc-initial and glibc-initial bootstrap
	// the compiler; the final cross GCC supplies the target compiler runtime
	// (libgcc and libstdc++) needed by clang to build glibc and userland.
	crossBinutils, err := binutils.FromSource(hostPkgs, hostPkgs, sourceManager, crossTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve cross binutils: %w", err)
	}
	crossGCC, err := gcc.CrossFromSource(
		hostPkgs,
		hostPkgs,
		crossBinutils,
		headers,
		sourceManager,
		crossTriplets,
		targetTriplets,
		zeroWGCCConfigureArgs,
	)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve cross gcc: %w", err)
	}
	targetPkgs.LibGCC = crossGCC.TargetLibGCC()
	targetPkgs.LibStdCXX = crossGCC.TargetLibStdCXX()
	clangPkg.AddTargetRuntimeDep(ZeroWTarget, targetPkgs.LibGCC)
	clangPkg.AddTargetRuntimeDep(ZeroWTarget, targetPkgs.LibStdCXX)

	libc, err := glibc.FromSource(hostPkgs, build.SimpleProvider{headers}, sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve glibc: %w", err)
	}
	libc.ExtraConfigureArgs = append(libc.ExtraConfigureArgs, "--disable-werror")
	targetPkgs.LibC = libc
	clangPkg.SetTargetLibC(ZeroWTarget, libc)

	s6Init, err := s6init.NewS6Init(hostPkgs, targetPkgs, sourceManager, ZeroWTarget)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve s6 system: %w", err)
	}
	targetPkgs.S6Init = s6Init

	return targetPkgs, nil
}

// AllPkgs implements [build.PkgProvider].
func (t *TargetPkgs) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for _, pkg := range [...]build.Pkg{
			t.Firmware,
			t.Kernel,
			t.KernelImage,
			t.KernelDTBs,
			t.KernelModules,
			t.Initramfs,
			t.BootFiles,
			t.LinuxHeaders,
			t.LibC,
			t.LibGCC,
			t.LibStdCXX,
			t.S6Init,
		} {
			if pkg != nil && !yield(pkg) {
				return
			}
		}
	}
}

var _ build.PkgProvider = (*TargetPkgs)(nil)
