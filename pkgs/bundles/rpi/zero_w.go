// Package rpi contains package definitions for Raspberry Pi boards.
package rpi

import (
	"embed"
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
)

// Raspberry Pi Zero W board constants.
const (
	// ZeroWArch is the kernel architecture name.
	ZeroWArch = "arm"
	// ZeroWTarget is the GNU triplet of the target toolchain.
	ZeroWTarget = "arm-linux-gnueabihf"
	// ZeroWDefconfig is the kernel defconfig for BCM2835 boards.
	ZeroWDefconfig = "bcm2835_defconfig"
	// ZeroWDTB is the device tree path relative to the KernelDTBsPkg dtbs/
	// directory. ARM selects CONFIG_ARCH_WANT_FLAT_DTB_INSTALL, so dtbs_install
	// installs the files without their vendor subdirectory.
	ZeroWDTB = "bcm2835-rpi-zero-w.dtb"
)

// zeroWGCCConfigureArgs configures GCC for a BCM2835 target: ARMv6 with VFPv2
// and the hard-float ABI. It applies to code generation and to the target
// runtime libraries built by GCC.
var zeroWGCCConfigureArgs = []string{
	"--with-arch=armv6",
	"--with-fpu=vfp",
	"--with-float=hard",
}

// ZeroWConfigOptions returns the extra Kconfig lines needed by the Zero W
// rootfs. bcm2835_defconfig disables MISC_FILESYSTEMS by default, so enabling
// EROFS alone has no effect.
func ZeroWConfigOptions() []string {
	return []string{
		"CONFIG_MISC_FILESYSTEMS=y",
		"CONFIG_EROFS_FS=y",
	}
}

//go:embed config.txt cmdline.txt
var zeroWBootConfigFS embed.FS

// BootFilesPkg assembles the contents of a Raspberry Pi FAT boot partition.
// Firmware, kernel image, device tree and initramfs are taken from their
// packages; config.txt and cmdline.txt come from embedded files.
type BootFilesPkg struct {
	Firmware    build.Pkg
	KernelImage build.Pkg
	DTBs        build.Pkg
	Initramfs   build.Pkg
	CoreUtils   build.Pkg

	PkgName    string
	PkgVersion string
	// DTB is the device tree path relative to the KernelDTBsPkg dtbs/
	// directory. Its base name is also the name in the boot partition.
	DTB           string
	InitramfsFile string
}

// NewZeroWBootFiles returns a BootFilesPkg configured for Raspberry Pi Zero W.
func NewZeroWBootFiles(firmware, kernelImage, dtbs, initramfs, coreutils build.Pkg) *BootFilesPkg {
	return &BootFilesPkg{
		Firmware:      firmware,
		KernelImage:   kernelImage,
		DTBs:          dtbs,
		Initramfs:     initramfs,
		CoreUtils:     coreutils,
		PkgName:       "rpi-zero-w-boot-files",
		PkgVersion:    "1",
		DTB:           ZeroWDTB,
		InitramfsFile: "initramfs.cpio.gz",
	}
}

// Name implements [build.Pkg].
func (p *BootFilesPkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "boot-files"
}

// Version implements [build.Pkg].
func (p *BootFilesPkg) Version() string {
	if p.PkgVersion != "" {
		return p.PkgVersion
	}
	return "1"
}

// Category implements [build.Pkg].
func (p *BootFilesPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Components implements [build.ComponentPkg].
func (p *BootFilesPkg) Components() []license.Component {
	return []license.Component{license.ProjectComponent()}
}

// Evaluate implements [build.Pkg].
func (p *BootFilesPkg) Evaluate(ctx build.BuildContext) error {
	if p.Firmware == nil || p.KernelImage == nil || p.DTBs == nil || p.Initramfs == nil || p.CoreUtils == nil {
		return fmt.Errorf("rpi: BootFilesPkg requires Firmware, KernelImage, DTBs, Initramfs and CoreUtils")
	}
	ctx.InstallBuild(p.CoreUtils)

	firmware, err := ctx.InputPkg(p.Firmware, "firmware")
	if err != nil {
		return err
	}
	kernelImage, err := ctx.InputPkg(p.KernelImage, "kernel-image")
	if err != nil {
		return err
	}
	dtbs, err := ctx.InputPkg(p.DTBs, "dtbs")
	if err != nil {
		return err
	}
	initramfs, err := ctx.InputPkg(p.Initramfs, "initramfs")
	if err != nil {
		return err
	}
	bootConfig, err := ctx.InputFS(zeroWBootConfigFS, "boot-config")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	out := ctx.Output()
	for _, name := range []string{"bootcode.bin", "start.elf", "fixup.dat", "LICENCE.broadcom"} {
		if err := ctx.Run("install-"+name, "cp", filepath.Join(firmware, "boot", name), out); err != nil {
			return err
		}
	}
	if err := ctx.Run("install-kernel", "cp",
		filepath.Join(kernelImage, "boot", "zImage"),
		filepath.Join(out, "kernel.img"),
	); err != nil {
		return err
	}
	dtb := p.DTB
	if dtb == "" {
		dtb = ZeroWDTB
	}
	if err := ctx.Run("install-dtb", "cp",
		filepath.Join(dtbs, "dtbs", dtb),
		filepath.Join(out, filepath.Base(dtb)),
	); err != nil {
		return err
	}
	initramfsFile := p.InitramfsFile
	if initramfsFile == "" {
		initramfsFile = "initramfs.cpio.gz"
	}
	if err := ctx.Run("install-initramfs", "cp",
		filepath.Join(initramfs, initramfsFile),
		filepath.Join(out, initramfsFile),
	); err != nil {
		return err
	}
	if err := ctx.Run("install-config", "cp",
		filepath.Join(bootConfig, "config.txt"),
		filepath.Join(out, "config.txt"),
	); err != nil {
		return err
	}
	return ctx.Run("install-cmdline", "cp",
		filepath.Join(bootConfig, "cmdline.txt"),
		filepath.Join(out, "cmdline.txt"),
	)
}

var _ build.Pkg = (*BootFilesPkg)(nil)
