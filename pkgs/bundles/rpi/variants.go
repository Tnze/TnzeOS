package rpi

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
)

// Supported image variants.
const (
	VariantARMHF = "armhf"
	VariantARM64 = "arm64"
)

const (
	// armhfTarget is the GNU triplet of the 32-bit ARM hard-float target.
	armhfTarget = "arm-linux-gnueabihf"
	// arm64Target is the GNU triplet of the 64-bit ARM target.
	arm64Target = "aarch64-linux-gnu"

	// bootInitramfsFile is the file name of the initramfs on the boot
	// partition.
	bootInitramfsFile = "initramfs.cpio.gz"
	// bootImageSize holds all firmware, kernel images and DTBs of the unified
	// image.
	bootImageSize = "128M"
)

//go:embed cmdline.txt
var defaultCmdline string

var armv6GCCConfigureArgs = []string{
	"--with-arch=armv6",
	"--with-fpu=vfp",
	"--with-float=hard",
}

var firmwareFiles = []string{
	"bootcode.bin",
	"start.elf",
	"fixup.dat",
	"start4.elf",
	"fixup4.dat",
	"LICENCE.broadcom",
}

// Device tree paths relative to the dtbs/ directory produced by the
// corresponding kernel build. ARM installs DTBs flat while arm64 keeps the
// vendor subdirectory.
var (
	armhfV6DTBs = []string{
		"bcm2835-rpi-a.dtb",
		"bcm2835-rpi-a-plus.dtb",
		"bcm2835-rpi-b.dtb",
		"bcm2835-rpi-b-rev2.dtb",
		"bcm2835-rpi-b-plus.dtb",
		"bcm2835-rpi-cm1-io1.dtb",
		"bcm2835-rpi-zero.dtb",
		"bcm2835-rpi-zero-w.dtb",
	}
	armhfV7DTBs = []string{
		"bcm2836-rpi-2-b.dtb",
		"bcm2837-rpi-2-b.dtb",
		"bcm2837-rpi-3-a-plus.dtb",
		"bcm2837-rpi-3-b.dtb",
		"bcm2837-rpi-3-b-plus.dtb",
		"bcm2837-rpi-cm3-io3.dtb",
		"bcm2837-rpi-zero-2-w.dtb",
		"bcm2711-rpi-4-b.dtb",
		"bcm2711-rpi-400.dtb",
		"bcm2711-rpi-cm4-io.dtb",
	}
	arm64DTBs = []string{
		"broadcom/bcm2837-rpi-2-b.dtb",
		"broadcom/bcm2837-rpi-3-a-plus.dtb",
		"broadcom/bcm2837-rpi-3-b.dtb",
		"broadcom/bcm2837-rpi-3-b-plus.dtb",
		"broadcom/bcm2837-rpi-cm3-io3.dtb",
		"broadcom/bcm2837-rpi-zero-2-w.dtb",
		"broadcom/bcm2711-rpi-4-b.dtb",
		"broadcom/bcm2711-rpi-400.dtb",
		"broadcom/bcm2711-rpi-cm4-io.dtb",
		"broadcom/bcm2712-rpi-5-b.dtb",
		"broadcom/bcm2712-d-rpi-5-b.dtb",
	}
)

// normalizeVariant validates the requested image variant.
func normalizeVariant(variant string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(variant)) {
	case VariantARMHF:
		return VariantARMHF, nil
	case VariantARM64:
		return VariantARM64, nil
	default:
		return "", fmt.Errorf("rpi: unknown variant %q (supported: %s, %s)", variant, VariantARMHF, VariantARM64)
	}
}

func variantKernelArch(variant string) string {
	if variant == VariantARM64 {
		return "arm64"
	}
	return "arm"
}

func variantTarget(variant string) (target string, gccArgs []string) {
	if variant == VariantARM64 {
		return arm64Target, nil
	}
	return armhfTarget, armv6GCCConfigureArgs
}

// variantLLVMTargets returns the explicit LLVM backends required for variant
// on the given build host. The arm64 defconfig also builds the 32-bit compat
// vDSO with an ARMv8 Thumb target, so it needs the ARM backend alongside
// AArch64.
func variantLLVMTargets(variant, hostTriplet string) []string {
	var targets []string
	if backend := llvm.BackendForTriplet(hostTriplet); backend != "" {
		targets = append(targets, backend)
	}
	if variant == VariantARM64 {
		targets = appendUnique(targets, "AArch64", "ARM")
	} else {
		targets = appendUnique(targets, "ARM")
	}
	return targets
}

func appendUnique(dst []string, values ...string) []string {
	for _, v := range values {
		if !slices.Contains(dst, v) {
			dst = append(dst, v)
		}
	}
	return dst
}

func variantBootConfig(variant string) string {
	arm64Bit := "0"
	if variant == VariantARM64 {
		arm64Bit = "1"
	}
	return bootConfigTxt("arm_64bit=" + arm64Bit)
}

// bootConfigTxt builds config.txt with the shared boot settings. device_tree
// is omitted so the Raspberry Pi firmware selects the DTB matching the board.
func bootConfigTxt(extra ...string) string {
	lines := []string{
		"initramfs " + bootInitramfsFile + " followkernel",
		"enable_uart=1",
	}
	lines = append(lines, extra...)
	return strings.Join(lines, "\n") + "\n"
}

// rootfsKernelConfigOptions returns the Kconfig lines required by the EROFS
// rootfs. Minimal defconfigs disable MISC_FILESYSTEMS by default, so enabling
// EROFS alone has no effect.
func rootfsKernelConfigOptions() []string {
	return []string{
		"CONFIG_MISC_FILESYSTEMS=y",
		"CONFIG_EROFS_FS=y",
	}
}

func kernelImageFile(arch string) (string, error) {
	switch arch {
	case "arm":
		return "zImage", nil
	case "arm64":
		return "Image", nil
	default:
		return "", fmt.Errorf("rpi: unsupported kernel arch %q", arch)
	}
}
