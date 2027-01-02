package rpi

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

func testSourceManager(t *testing.T) (*bootstrap.Bundle, *source.SourceManager) {
	t.Helper()
	prebuiltDir := filepath.Join("..", "..", "..", "target", "prebuilts")
	if _, err := os.Stat(prebuiltDir); err != nil {
		t.Skip("prebuilts not available")
	}
	prebuilts, err := bootstrap.FromPrebuilts(prebuiltDir)
	if err != nil {
		t.Skipf("prebuilts not available: %v", err)
	}

	pkgs := []struct {
		name    string
		version string
	}{
		{"binutils", "2.47"},
		{"gcc", "16.2.0"},
		{"cmake", "4.5.1"},
		{"ninja", "1.13.2"},
		{"llvm-project", "21.1.0"},
		{"pkgconf", "3.0.11"},
		{"perl", "5.44.0"},
		{"flex", "2.6.4"},
		{"bc", "1.08.2"},
		{"elfutils", "0.197"},
		{"linux", "7.4"},
		{"raspi-firmware", "1.20250814"},
		{"cpio", "2.15"},
		{"dosfstools", "4.2"},
		{"mtools", "4.0.50"},
		{"Python", "3.15.2"},
		{"zstd", "1.6.0"},
		{"zlib", "1.4"},
		{"ncurses", "6.6"},
		{"autoconf", "2.73"},
		{"automake", "1.20"},
		{"libtool", "2.5.4"},
		{"openssl", "4.1.1"},
		{"erofs-utils", "1.9.4"},
		{"rsync", "3.5.3"},
		{"glibc", "2.44"},
		{"skalibs", "2.16.0.0"},
		{"execline", "2.10.0.0"},
		{"s6", "2.15.1.1"},
		{"s6-linux-init", "1.2.0.2"},
		{"s6-rc", "0.8.0.0"},
	}
	idx := index.Index{SchemaVersion: index.SchemaVersion}
	for _, pkg := range pkgs {
		idx.Packages = append(idx.Packages, index.IndexPackage{
			Name: pkg.name,
			Versions: []index.IndexVersion{{
				Version: pkg.version,
				URL:     "https://example.invalid/" + pkg.name + "-" + pkg.version + ".tar.gz",
			}},
		})
	}
	indexDir := t.TempDir()
	if err := idx.Save(indexDir); err != nil {
		t.Fatalf("save index: %v", err)
	}

	sm, err := source.NewSourceManager(t.TempDir(), prebuilts, source.WithIndex(filepath.Join(indexDir, index.FileName)))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}
	return prebuilts, sm
}

func TestFromSourceVariants(t *testing.T) {
	tests := []struct {
		variant     string
		arch        string
		kernels     []string
		defconfigs  []string
		bootFiles   []string
		configLines []string
	}{
		{
			variant:     VariantARMHF,
			arch:        "arm",
			kernels:     []string{"linux-armv6", "linux-armv7"},
			defconfigs:  []string{"bcm2835_defconfig", "multi_v7_defconfig"},
			bootFiles:   []string{"kernel.img", "kernel7.img", "kernel7l.img", "bcm2835-rpi-zero-w.dtb", "bcm2837-rpi-3-b.dtb", "bcm2711-rpi-4-b.dtb"},
			configLines: []string{"arm_64bit=0"},
		},
		{
			variant:     VariantARM64,
			arch:        "arm64",
			kernels:     []string{"linux-arm64"},
			defconfigs:  []string{"defconfig"},
			bootFiles:   []string{"kernel8.img", "kernel_2712.img", "bcm2837-rpi-3-b.dtb", "bcm2711-rpi-4-b.dtb", "bcm2712-rpi-5-b.dtb"},
			configLines: []string{"arm_64bit=1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.variant, func(t *testing.T) {
			prebuilts, sm := testSourceManager(t)
			bundle, err := FromSource(prebuilts, sm, tt.variant)
			if err != nil {
				t.Fatalf("FromSource: %v", err)
			}
			if bundle.Variant != tt.variant {
				t.Errorf("Variant = %q, want %q", bundle.Variant, tt.variant)
			}

			if got := len(bundle.TargetPkgs.Kernels); got != len(tt.kernels) {
				t.Fatalf("got %d kernels, want %d", got, len(tt.kernels))
			}
			for i, k := range bundle.TargetPkgs.Kernels {
				if k.Kernel.Name() != tt.kernels[i] {
					t.Errorf("kernel[%d].Name() = %q, want %q", i, k.Kernel.Name(), tt.kernels[i])
				}
				if k.Kernel.Arch != tt.arch {
					t.Errorf("kernel[%d].Arch = %q, want %q", i, k.Kernel.Arch, tt.arch)
				}
				if k.Kernel.Defconfig != tt.defconfigs[i] {
					t.Errorf("kernel[%d].Defconfig = %q, want %q", i, k.Kernel.Defconfig, tt.defconfigs[i])
				}
				for _, opt := range []string{"CONFIG_MISC_FILESYSTEMS=y", "CONFIG_EROFS_FS=y"} {
					if !slices.Contains(k.Kernel.ConfigOptions, opt) {
						t.Errorf("kernel[%d].ConfigOptions = %v, missing %q", i, k.Kernel.ConfigOptions, opt)
					}
				}
			}

			bootFiles := bundle.TargetPkgs.BootFiles
			if got := bootFiles.PkgName; got != "rpi-"+tt.variant+"-boot-files" {
				t.Errorf("BootFilesPkg.Name = %q, want %q", got, "rpi-"+tt.variant+"-boot-files")
			}
			for _, want := range tt.bootFiles {
				if !slices.ContainsFunc(bootFiles.Files, func(f BootFile) bool { return f.Dst == want }) {
					t.Errorf("BootFilesPkg.Files missing %q", want)
				}
			}
			if strings.Contains(bootFiles.ConfigTxt, "device_tree=") {
				t.Errorf("ConfigTxt should let firmware choose the DTB, got %q", bootFiles.ConfigTxt)
			}
			for _, line := range tt.configLines {
				if !strings.Contains(bootFiles.ConfigTxt, line) {
					t.Errorf("ConfigTxt = %q, want %q", bootFiles.ConfigTxt, line)
				}
			}

			images := bundle.Images()
			if len(images) != 2 ||
				images[0].Name() != "rpi-"+tt.variant+"-boot" ||
				images[1].Name() != "rpi-"+tt.variant+"-rootfs" {
				t.Errorf("Images() = %v, want rpi-%s-boot and rpi-%s-rootfs", images, tt.variant, tt.variant)
			}

			if bundle.HostPkgs.Clang == nil || bundle.HostPkgs.CrossBinUtils == nil || bundle.HostPkgs.CrossGCC == nil {
				t.Errorf("HostPkgs toolchain is incomplete")
			}
			target, _ := variantTarget(tt.variant)
			var toolchain build.Toolchain
			if err := build.SelectToolchain(&toolchain, bundle.HostPkgs, target); err != nil {
				t.Fatalf("SelectToolchain(%s): %v", target, err)
			}
			if toolchain.ToolchainBundle != bundle.HostPkgs.Clang {
				t.Errorf("SelectToolchain(%s) = %s, want variant clang toolchain", target, toolchain.ToolchainBundle.Name())
			}
			hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
			var hostToolchain build.Toolchain
			if err := build.SelectToolchain(&hostToolchain, bundle.HostPkgs, hostTriplet); err != nil {
				t.Fatalf("SelectToolchain(host %s): %v", hostTriplet, err)
			}
			if hostToolchain.ToolchainBundle != bundle.HostPkgs.Clang {
				t.Errorf("SelectToolchain(host %s) = %s, want variant clang toolchain", hostTriplet, hostToolchain.ToolchainBundle.Name())
			}
			if len(hostToolchain.RuntimeDeps) == 0 {
				t.Errorf("host toolchain for %s has no runtime deps", hostTriplet)
			}
			if bundle.HostPkgs.LinuxHeaders == nil || bundle.TargetPkgs.LinuxHeaders != bundle.HostPkgs.LinuxHeaders {
				t.Errorf("TargetPkgs did not take LinuxHeaders from HostPkgs")
			}

			hostNames := make(map[string]bool)
			for pkg := range bundle.HostPkgs.AllPkgs() {
				hostNames[pkg.Name()] = true
			}
			for _, want := range []string{"clang", "gcc", "binutils", "cmake", "python", "erofs-utils"} {
				if !hostNames[want] {
					t.Errorf("HostPkgs missing %q", want)
				}
			}

			targetNames := make(map[string]bool)
			for pkg := range bundle.TargetPkgs.AllPkgs() {
				targetNames[pkg.Name()] = true
			}
			for _, want := range []string{
				"raspi-firmware-src",
				"rpi-" + tt.variant + "-initramfs",
				"rpi-" + tt.variant + "-boot-files",
				"linux-headers",
				"glibc",
				"libgcc",
				"libstdcxx",
				"s6init",
			} {
				if !targetNames[want] {
					t.Errorf("TargetPkgs missing %q", want)
				}
			}
			for _, kernel := range tt.kernels {
				for _, suffix := range []string{"", "-image", "-dtbs", "-modules"} {
					if !targetNames[kernel+suffix] {
						t.Errorf("TargetPkgs missing %q", kernel+suffix)
					}
				}
			}
			if targetNames["clang"] {
				t.Errorf("TargetPkgs must not contain host toolchain clang")
			}
			if hostNames["linux"] || hostNames["linux-arm64"] {
				t.Errorf("HostPkgs must not contain target kernel packages")
			}
		})
	}
}

func TestFromSourceInvalidVariant(t *testing.T) {
	if _, err := FromSource(nil, nil, "zero-w"); err == nil {
		t.Errorf("FromSource accepted an unknown variant")
	}
}
