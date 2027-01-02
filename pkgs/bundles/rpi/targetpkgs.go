package rpi

import (
	"fmt"
	"iter"
	"path"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/build/linux"
	"github.com/Tnze/TnzeOS/pkgs/bundles/s6init"
	"github.com/Tnze/TnzeOS/pkgs/images"
)

// KernelPkgs groups the packages produced for one kernel configuration.
type KernelPkgs struct {
	Kernel  *linux.KernelPkg
	Image   build.Pkg
	DTBs    build.Pkg
	Modules build.Pkg
}

// TargetPkgs is the set of target-side packages for a Raspberry Pi image.
// Packages that produce target code are built for the variant's target
// triplet; boot content packages such as the initramfs and the boot file
// tree also belong here.
type TargetPkgs struct {
	Firmware build.Pkg
	Kernels  []*KernelPkgs

	// Primary kernel aliases, set to the first entry of Kernels for variants
	// with a single kernel.
	Kernel        *linux.KernelPkg
	KernelImage   build.Pkg
	KernelDTBs    build.Pkg
	KernelModules build.Pkg

	Initramfs build.Pkg
	BootFiles *BootFilesPkg

	LinuxHeaders build.Pkg
	LibC         build.Pkg
	LibGCC       build.Pkg
	LibStdCXX    build.Pkg
	S6Init       *s6init.S6InitBundle
}

// NewTargetPkgs resolves the Raspberry Pi target packages for the given image
// variant using hostPkgs as build tools.
func NewTargetPkgs(hostPkgs *HostPkgs, sourceManager *source.SourceManager, variant string) (*TargetPkgs, error) {
	if hostPkgs == nil {
		return nil, fmt.Errorf("rpi: hostPkgs is nil")
	}
	if hostPkgs.Clang == nil || hostPkgs.CrossBinUtils == nil || hostPkgs.CrossGCC == nil || hostPkgs.LinuxHeaders == nil {
		return nil, fmt.Errorf("rpi: hostPkgs is not fully resolved")
	}
	variant, err := normalizeVariant(variant)
	if err != nil {
		return nil, err
	}
	target, _ := variantTarget(variant)

	// Python is needed by kernel module code generators (for example DRM_MSM
	// in multi_v7_defconfig/arm64 defconfig).
	kernelBase := hostPkgs.NewHostBase("rpi-kernel-base", hostPkgs.Clang, hostPkgs.Elfutils, hostPkgs.OpenSSL, hostPkgs.Python)
	linuxSrc, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("rpi: fetch linux source: %w", err)
	}

	targetPkgs := &TargetPkgs{}
	var bootFiles []BootFile
	addKernel := func(pkgName, arch, defconfig string, makeArgs, bootNames, dtbs []string) error {
		imageFile, err := kernelImageFile(arch)
		if err != nil {
			return err
		}
		kernel := &linux.KernelPkg{
			Source:        linuxSrc,
			Base:          kernelBase,
			Flex:          hostPkgs.Flex,
			BC:            hostPkgs.BC,
			Arch:          arch,
			Defconfig:     defconfig,
			ConfigOptions: rootfsKernelConfigOptions(),
			MakeArgs:      makeArgs,
			LLVM:          true,
			PkgName:       pkgName,
		}
		kernels := &KernelPkgs{
			Kernel:  kernel,
			Image:   kernel.Image(),
			DTBs:    kernel.DTBs(),
			Modules: kernel.Modules(),
		}
		targetPkgs.Kernels = append(targetPkgs.Kernels, kernels)
		if len(targetPkgs.Kernels) == 1 {
			targetPkgs.Kernel = kernels.Kernel
			targetPkgs.KernelImage = kernels.Image
			targetPkgs.KernelDTBs = kernels.DTBs
			targetPkgs.KernelModules = kernels.Modules
		}

		for _, dst := range bootNames {
			bootFiles = append(bootFiles, BootFile{
				Pkg: kernels.Image,
				Src: path.Join("boot", imageFile),
				Dst: dst,
			})
		}
		for _, dtb := range dtbs {
			dtb = path.Clean(dtb)
			bootFiles = append(bootFiles, BootFile{
				Pkg: kernels.DTBs,
				Src: path.Join("dtbs", dtb),
				Dst: path.Base(dtb),
			})
		}
		return nil
	}

	switch variant {
	case VariantARMHF:
		// The rootfs is ARMv6 hard-float so it runs on Pi 1/Zero as well as
		// on ARMv7/ARMv8 cores in 32-bit mode. Linux cannot build one kernel
		// for both the non-SMP ARMv6 BCM2835 and the SMP ARMv7 BCM283x/2711
		// SoCs, so the boot partition carries both kernels and the firmware
		// selects the matching one.
		if err := addKernel(
			"linux-armv6", "arm", "bcm2835_defconfig",
			[]string{"LOCALVERSION=-rpi-armv6"},
			[]string{"kernel.img"},
			armhfV6DTBs,
		); err != nil {
			return nil, fmt.Errorf("rpi: configure armv6 kernel: %w", err)
		}
		if err := addKernel(
			"linux-armv7", "arm", "multi_v7_defconfig",
			[]string{"LOCALVERSION=-rpi-armv7"},
			[]string{"kernel7.img", "kernel7l.img"},
			armhfV7DTBs,
		); err != nil {
			return nil, fmt.Errorf("rpi: configure armv7 kernel: %w", err)
		}
	case VariantARM64:
		// One arm64 kernel supports BCM2837, BCM2711 and BCM2712. Pi 3/4
		// firmware selects kernel8.img and Pi 5 selects kernel_2712.img.
		if err := addKernel(
			"linux-arm64", "arm64", "defconfig",
			nil,
			[]string{"kernel8.img", "kernel_2712.img"},
			arm64DTBs,
		); err != nil {
			return nil, fmt.Errorf("rpi: configure arm64 kernel: %w", err)
		}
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
	initramfs.PkgName = variantPkgName(variant, "initramfs")
	targetPkgs.Initramfs = initramfs

	coreutils, err := build.Require[build.Pkg](hostPkgs, "coreutils")
	if err != nil {
		return nil, fmt.Errorf("rpi: find coreutils for boot files: %w", err)
	}
	targetPkgs.BootFiles = &BootFilesPkg{
		Firmware:      targetPkgs.Firmware,
		FirmwareFiles: firmwareFiles,
		Files:         bootFiles,
		Initramfs:     initramfs,
		InitramfsFile: bootInitramfsFile,
		CoreUtils:     coreutils,
		ConfigTxt:     variantBootConfig(variant),
		Cmdline:       defaultCmdline,
		PkgName:       variantPkgName(variant, "boot-files"),
		PkgVersion:    "1",
	}

	headers := hostPkgs.LinuxHeaders
	targetPkgs.LinuxHeaders = headers
	targetPkgs.LibGCC = hostPkgs.CrossGCC.TargetLibGCC()
	targetPkgs.LibStdCXX = hostPkgs.CrossGCC.TargetLibStdCXX()

	hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: target, Target: target}

	libc, err := glibc.FromSource(hostPkgs, build.SimpleProvider{headers}, sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve glibc for %s: %w", target, err)
	}
	libc.ExtraConfigureArgs = append(libc.ExtraConfigureArgs, "--disable-werror")
	targetPkgs.LibC = libc
	if err := hostPkgs.SetTargetLibC(target, libc); err != nil {
		return nil, fmt.Errorf("rpi: attach target libc to clang: %w", err)
	}

	s6Init, err := s6init.NewS6Init(hostPkgs, targetPkgs, sourceManager, target)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve s6 system for %s: %w", target, err)
	}
	targetPkgs.S6Init = s6Init

	return targetPkgs, nil
}

// AllPkgs implements [build.PkgProvider].
func (t *TargetPkgs) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		if t.Firmware != nil && !yield(t.Firmware) {
			return
		}
		for _, k := range t.Kernels {
			if k == nil {
				continue
			}
			for _, pkg := range [...]build.Pkg{
				k.Kernel,
				k.Image,
				k.DTBs,
				k.Modules,
			} {
				if pkg != nil && !yield(pkg) {
					return
				}
			}
		}
		for _, pkg := range [...]build.Pkg{
			t.Initramfs,
			t.BootFiles,
			t.LinuxHeaders,
			t.LibC,
			t.LibGCC,
			t.LibStdCXX,
		} {
			if pkg != nil && !yield(pkg) {
				return
			}
		}
		if t.S6Init != nil && !yield(t.S6Init) {
			return
		}
	}
}

var _ build.PkgProvider = (*TargetPkgs)(nil)
